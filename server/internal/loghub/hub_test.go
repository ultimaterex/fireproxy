package loghub

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"fireproxy/pkg/agentws"

	"github.com/gorilla/websocket"
)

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
	_, msg, err := c1.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if len(msg) < 10 {
		t.Fatalf("msg %s", msg)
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
	var env agentws.Envelope
	if err := second.ReadJSON(&env); err != nil || env.LogsStatus == nil || !env.LogsStatus.Live {
		t.Fatalf("joining viewer did not receive live status: %+v %v", env, err)
	}
}
