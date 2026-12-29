package loghub

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fireproxy/pkg/agentws"

	"github.com/gorilla/websocket"
)

func readDataEnvelope(t *testing.T, c *websocket.Conn) agentws.Envelope {
	t.Helper()
	for {
		var env agentws.Envelope
		if err := c.ReadJSON(&env); err != nil {
			t.Fatal(err)
		}
		if env.Type != "logs.clock" {
			return env
		}
	}
}

func TestHubRefcountAndBroadcast(t *testing.T) {
	var starts, stops atomic.Int32
	h := &Hub{
		OnFirst: func() { starts.Add(1) },
		OnEmpty: func() { stops.Add(1) },
	}
	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	defer srv.Close()

	wsURL := "ws" + srv.URL[len("http"):]
	c1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	time.Sleep(20 * time.Millisecond)
	if starts.Load() != 1 {
		t.Fatalf("starts %d", starts.Load())
	}
	c2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if starts.Load() != 1 {
		t.Fatalf("starts should stay 1 got %d", starts.Load())
	}

	h.Broadcast(&agentws.LogsBatch{
		ID:    "b1",
		Lines: []agentws.LogLine{{TS: 1, Source: "dnsmasq", Line: "x"}},
	})

	_ = c1.SetReadDeadline(time.Now().Add(2 * time.Second))
	env := readDataEnvelope(t, c1)
	if env.LogsBatch == nil || env.LogsBatch.ID != "b1" {
		t.Fatalf("unexpected message %+v", env)
	}
	_ = c2.Close()
	_ = c1.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && stops.Load() < 1 {
		time.Sleep(10 * time.Millisecond)
	}
	if stops.Load() < 1 {
		t.Fatalf("stops %d", stops.Load())
	}
}

func TestSlowViewerDoesNotBlockBroadcast(t *testing.T) {
	var stops atomic.Int32
	h := &Hub{OnEmpty: func() { stops.Add(1) }}
	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	defer srv.Close()
	url := "ws" + srv.URL[len("http"):]
	peer, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if tcp, ok := peer.UnderlyingConn().(*net.TCPConn); ok {
		_ = tcp.SetReadBuffer(1024)
	}
	until := time.Now().Add(time.Second)
	for h.viewers() != 1 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if h.viewers() != 1 {
		t.Fatal("viewer was not registered")
	}
	h.mu.Lock()
	for conn := range h.conns {
		if tcp, ok := conn.UnderlyingConn().(*net.TCPConn); ok {
			_ = tcp.SetWriteBuffer(1024)
		}
	}
	h.mu.Unlock()
	done := make(chan struct{})
	go func() {
		batch := &agentws.LogsBatch{Lines: []agentws.LogLine{{Line: strings.Repeat("x", 512*1024)}}}
		for i := 0; i < 64; i++ {
			h.Broadcast(batch)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(1500 * time.Millisecond):
		_ = peer.Close()
		<-done
		t.Fatal("slow viewer blocked fan-out and agent message processing")
	}
	until = time.Now().Add(3 * time.Second)
	for (h.viewers() != 0 || stops.Load() != 1) && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if h.viewers() != 0 || stops.Load() != 1 {
		t.Fatalf("slow viewer not removed exactly once: viewers=%d stops=%d", h.viewers(), stops.Load())
	}
	_ = peer.Close()
	time.Sleep(20 * time.Millisecond)
	if stops.Load() != 1 {
		t.Fatalf("duplicate empty callback: %d", stops.Load())
	}
}

func TestSlowViewerDoesNotInterruptFastViewer(t *testing.T) {
	var stops atomic.Int32
	h := &Hub{OnEmpty: func() { stops.Add(1) }}
	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	defer srv.Close()
	url := "ws" + srv.URL[len("http"):]
	slow, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	if tcp, ok := slow.UnderlyingConn().(*net.TCPConn); ok {
		_ = tcp.SetReadBuffer(1024)
	}
	deadline := time.Now().Add(time.Second)
	for h.viewers() != 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if h.viewers() != 1 {
		t.Fatal("slow viewer was not registered")
	}
	h.mu.Lock()
	for conn := range h.conns {
		if tcp, ok := conn.UnderlyingConn().(*net.TCPConn); ok {
			_ = tcp.SetWriteBuffer(1024)
		}
	}
	h.mu.Unlock()
	fast, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fast.Close()
	deadline = time.Now().Add(time.Second)
	for h.viewers() != 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if h.viewers() != 2 {
		t.Fatal("fast viewer was not registered")
	}
	line := strings.Repeat("x", 512*1024)
	for i := 0; i < 128 && h.viewers() == 2; i++ {
		id := fmt.Sprintf("batch-%d", i)
		h.Broadcast(&agentws.LogsBatch{ID: id, Lines: []agentws.LogLine{{Line: line}}})
		_ = fast.SetReadDeadline(time.Now().Add(3 * time.Second))
		env := readDataEnvelope(t, fast)
		if env.LogsBatch == nil || env.LogsBatch.ID != id {
			t.Fatalf("fast viewer received out of order: want %s, got %+v", id, env.LogsBatch)
		}
	}
	if h.viewers() != 1 || stops.Load() != 0 {
		t.Fatalf("expected only fast viewer to remain: viewers=%d stops=%d", h.viewers(), stops.Load())
	}
	h.Broadcast(&agentws.LogsBatch{ID: "after-removal", Lines: []agentws.LogLine{{Line: "still live"}}})
	_ = fast.SetReadDeadline(time.Now().Add(3 * time.Second))
	env := readDataEnvelope(t, fast)
	if env.LogsBatch == nil || env.LogsBatch.ID != "after-removal" {
		t.Fatalf("fast viewer could not receive after removal: %+v", env.LogsBatch)
	}
}

func TestJoiningViewerReceivesCurrentLiveStatus(t *testing.T) {
	h := &Hub{}
	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	defer srv.Close()
	url := "ws" + srv.URL[len("http"):]
	first, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	deadline := time.Now().Add(time.Second)
	for h.viewers() != 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if h.viewers() != 1 {
		t.Fatal("first viewer not registered")
	}
	h.BroadcastStatus(&agentws.LogsStatus{Live: true})
	second, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	_ = second.SetReadDeadline(time.Now().Add(time.Second))
	env := readDataEnvelope(t, second)
	if env.LogsStatus == nil || !env.LogsStatus.Live {
		t.Fatalf("joining viewer did not receive live status: %+v", env)
	}
}

func TestViewerClockPrecedesDataAndRefreshesWhileIdle(t *testing.T) {
	h := &Hub{}
	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	defer srv.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+srv.URL[len("http"):], nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	deadline := time.Now().Add(time.Second)
	for h.viewers() != 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if h.viewers() != 1 {
		t.Fatal("viewer not registered")
	}
	before := time.Now().Unix()
	h.Broadcast(&agentws.LogsBatch{ID: "clocked", Lines: []agentws.LogLine{{Line: "synthetic"}}})
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var clock struct {
		Type       string `json:"type"`
		ServerTime int64  `json:"server_time"`
	}
	if err := c.ReadJSON(&clock); err != nil || clock.Type != "logs.clock" || clock.ServerTime < before || clock.ServerTime > time.Now().Unix() {
		t.Fatalf("first frame must be server clock: %+v %v", clock, err)
	}
	var batch agentws.Envelope
	if err := c.ReadJSON(&batch); err != nil || batch.LogsBatch == nil || batch.LogsBatch.ID != "clocked" {
		t.Fatalf("batch after clock: %+v %v", batch, err)
	}
	_ = c.SetReadDeadline(time.Now().Add(viewerClockInterval + 2*time.Second))
	var raw json.RawMessage
	if err := c.ReadJSON(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &clock); err != nil || clock.Type != "logs.clock" || clock.ServerTime < before+4 {
		t.Fatalf("idle clock missing or invalid: %+v %v", clock, err)
	}
}
