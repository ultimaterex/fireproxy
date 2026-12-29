package agenthub

import (
	"context"
	"strings"
	"testing"
	"time"

	"fireproxy/pkg/agentws"
	"github.com/gorilla/websocket"
)

func TestFetchCompletionRequiresMatchingRequestAndConnection(t *testing.T) {
	h, url := newFlowHub(t)
	conn := connectEventAgent(t, h, url, true)
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "correlated-fetch", LogFetchCorrelationV1: true}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for !h.Info().LogFetchCorrelationV1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !h.Info().LogFetchCorrelationV1 {
		t.Fatal("capability not advertised")
	}
	done := make(chan string, 1)
	go func() { status, _ := h.RequestFetch(context.Background()); done <- status }()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var request agentws.Envelope
	if err := conn.ReadJSON(&request); err != nil || request.LogsFetch == nil || len(request.LogsFetch.RequestID) != 32 {
		t.Fatalf("request %+v %v", request, err)
	}
	send := func(id string) {
		t.Helper()
		if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeLogsBatch, LogsBatch: &agentws.LogsBatch{ID: "delivery", RequestID: id, Done: true}}); err != nil {
			t.Fatal(err)
		}
		var ack agentws.Envelope
		if err := conn.ReadJSON(&ack); err != nil || ack.LogsAck == nil {
			t.Fatalf("delivery not acknowledged: %v", err)
		}
	}
	send(strings.Repeat("f", 32))
	select {
	case status := <-done:
		t.Fatalf("unrelated batch completed request: %s", status)
	case <-time.After(30 * time.Millisecond):
	}
	send(request.LogsFetch.RequestID)
	select {
	case status := <-done:
		if status != "ok" {
			t.Fatal(status)
		}
	case <-time.After(time.Second):
		t.Fatal("matching request did not complete")
	}
	go func() { status, _ := h.RequestFetch(context.Background()); done <- status }()
	if err := conn.ReadJSON(&request); err != nil || request.LogsFetch == nil {
		t.Fatalf("second request: %v", err)
	}
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeLogsStatus, LogsStatus: &agentws.LogsStatus{Error: "fetch_failed", RequestID: strings.Repeat("e", 32)}}); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-done:
		t.Fatalf("unrelated failure completed request: %s", status)
	case <-time.After(30 * time.Millisecond):
	}
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeLogsStatus, LogsStatus: &agentws.LogsStatus{Error: "fetch_failed", RequestID: request.LogsFetch.RequestID}}); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-done:
		if status != "fetch_failed" {
			t.Fatal(status)
		}
	case <-time.After(time.Second):
		t.Fatal("matching failure not reported")
	}
}

func TestOldConnectionCannotFailReplacementFetch(t *testing.T) {
	h := &Hub{}
	old, current := &websocket.Conn{}, &websocket.Conn{}
	waiter := make(chan fetchResult, 1)
	h.fetchWait = &fetchPending{conn: current, reply: waiter}
	h.failFetch(old, "agent_offline")
	select {
	case result := <-waiter:
		t.Fatalf("old connection failed replacement: %+v", result)
	default:
	}
	h.failFetch(current, "agent_offline")
	select {
	case result := <-waiter:
		if result.status != "agent_offline" {
			t.Fatal(result)
		}
	default:
		t.Fatal("current failure not reported")
	}
}
