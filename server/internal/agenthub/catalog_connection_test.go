package agenthub

import (
	"context"
	"fireproxy/pkg/agentws"
	"testing"
	"time"
)

func TestCatalogReplacedConnectionCannotFailOrCompleteNewRequest(t *testing.T) {
	h, url := newFlowHub(t)
	oldPeer := connectEventAgent(t, h, url, true)
	h.mu.Lock()
	old := h.conn
	h.mu.Unlock()
	_ = oldPeer.Close()
	peer := connectEventAgent(t, h, url, true)
	done := make(chan string, 1)
	go func() { done <- h.RequestCatalogPush(context.Background()) }()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var request agentws.Envelope
	if err := peer.ReadJSON(&request); err != nil || request.Type != agentws.TypeCatalogPush {
		t.Fatalf("catalog request %v %+v", err, request)
	}
	// Simulate delayed cleanup and queued status from the replaced session after
	// the replacement has already registered a new catalog waiter.
	h.failCatalog(old, "agent_offline")
	h.completeCatalog(old, "", "old-error")
	select {
	case status := <-done:
		t.Fatalf("old session resolved replacement request: %s", status)
	case <-time.After(20 * time.Millisecond):
	}
	if err := peer.WriteJSON(agentws.Envelope{Type: agentws.TypeCatalogStatus, CatalogStatus: &agentws.CatalogStatus{}}); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-done:
		if status != "uncertain" {
			t.Fatal(status)
		}
	case <-time.After(time.Second):
		t.Fatal("replacement status ignored")
	}
	h.catalogMu.Lock()
	cleared := h.catalogWait == nil && h.catalogConn == nil
	h.catalogMu.Unlock()
	if !cleared {
		t.Fatal("catalog waiter leaked")
	}
}

func TestCatalogNonceRejectsLateStatusAfterCanceledRequest(t *testing.T) {
	h, url := newFlowHub(t)
	peer := connectEventAgent(t, h, url, true)
	if err := peer.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "catalog-nonce", CatalogCorrelationV1: true}}); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Second)
	for !h.Info().CatalogCorrelationV1 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if !h.Info().CatalogCorrelationV1 {
		t.Fatal("capability missing")
	}
	read := func() string {
		t.Helper()
		_ = peer.SetReadDeadline(time.Now().Add(time.Second))
		var req agentws.Envelope
		if err := peer.ReadJSON(&req); err != nil || req.CatalogPush == nil || len(req.CatalogPush.RequestID) != 32 {
			t.Fatalf("uncorrelated request %v %+v", err, req)
		}
		return req.CatalogPush.RequestID
	}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan string, 1)
	go func() { first <- h.RequestCatalogPush(ctx) }()
	oldID := read()
	cancel()
	if <-first != "timeout" {
		t.Fatal("canceled request not timed out")
	}
	next := make(chan string, 1)
	go func() { next <- h.RequestCatalogPush(context.Background()) }()
	id := read()
	if id == oldID {
		t.Fatal("nonce reused")
	}
	for _, late := range []string{oldID, ""} {
		if err := peer.WriteJSON(agentws.Envelope{Type: agentws.TypeCatalogStatus, CatalogStatus: &agentws.CatalogStatus{RequestID: late}}); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case status := <-next:
		t.Fatalf("late status completed new request: %s", status)
	case <-time.After(20 * time.Millisecond):
	}
	if err := peer.WriteJSON(agentws.Envelope{Type: agentws.TypeCatalogStatus, CatalogStatus: &agentws.CatalogStatus{RequestID: id, Error: "SECRET internals"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-next:
		if status != "catalog_error" {
			t.Fatalf("raw source error %q", status)
		}
	case <-time.After(time.Second):
		t.Fatal("matching request not completed")
	}
}
