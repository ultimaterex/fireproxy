package agenthub

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/eventread"
	"github.com/gorilla/websocket"
	"net/http"
	"strings"
	"testing"
	"time"
)

type eventFixtureReader struct{}

func (eventFixtureReader) Read(context.Context, eventread.Query) (eventread.RawFeed, error) {
	score := float64(time.Now().UnixMilli() - 1000)
	return eventread.RawFeed{Key: "event:log", Exists: true, Retained: 1, WindowCount: 1, Oldest: &score, Newest: &score, Rows: []eventread.Member{{Score: score, Value: `{"event_type":"state","state_type":"wan_conn","state_value":0,"private":"SECRET"}`}}}, nil
}
func connectEventAgent(t *testing.T, h *Hub, url string, capable bool) *websocket.Conn {
	t.Helper()
	generation := h.ConnectionGeneration()
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": []string{"Bearer synthetic-agent-token"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "synthetic-event", EventSnapshotV1: capable}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if h.ConnectionGeneration() > generation && h.Info().Host == "synthetic-event" && h.Info().EventSnapshotV1 == capable {
			return conn
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("event hello not applied")
	return nil
}

type eventQueryResult struct {
	snapshot   eventread.Snapshot
	generation uint64
	err        error
}

func startEventQuery(h *Hub, ctx context.Context) <-chan eventQueryResult {
	out := make(chan eventQueryResult, 1)
	go func() {
		snapshot, generation, err := h.QueryEvents(ctx, eventread.Query{Source: "system", Scope: "retained"})
		out <- eventQueryResult{snapshot, generation, err}
	}()
	return out
}
func readEventRequest(t *testing.T, conn *websocket.Conn) *agentws.EventRead {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var frame agentws.Envelope
	if err := conn.ReadJSON(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != agentws.TypeEventRead || frame.EventRead == nil || len(frame.EventRead.ID) != 32 {
		t.Fatal("wrong typed event request")
	}
	return frame.EventRead
}
func eventResult(t *testing.T, request *agentws.EventRead) *agentws.EventResult {
	t.Helper()
	snapshot, err := eventread.Capture(context.Background(), eventFixtureReader{}, request.Query, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return &agentws.EventResult{ID: request.ID, Snapshot: &snapshot}
}
func TestHubRetainedEventCapabilityCorrelationAndGeneration(t *testing.T) {
	h, url := newFlowHub(t)
	if _, _, err := h.QueryEvents(context.Background(), eventread.Query{Source: "system", Scope: "retained"}); !errors.Is(err, ErrEventOffline) {
		t.Fatal("offline capture accepted")
	}
	conn := connectEventAgent(t, h, url, true)
	out := startEventQuery(h, context.Background())
	request := readEventRequest(t, conn)
	wrong := eventResult(t, request)
	wrong.ID = strings.Repeat("b", 32)
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeEventResult, EventResult: wrong}); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-out:
		t.Fatalf("unrelated reply accepted %+v", result)
	case <-time.After(20 * time.Millisecond):
	}
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeEventResult, EventResult: eventResult(t, request)}); err != nil {
		t.Fatal(err)
	}
	result := <-out
	if result.err != nil || result.generation != h.ConnectionGeneration() || len(result.snapshot.Records) != 1 {
		t.Fatalf("correlated result %+v", result)
	}
	replacement := connectEventAgent(t, h, url, false)
	_ = replacement
	if _, _, err := h.QueryEvents(context.Background(), request.Query); !errors.Is(err, ErrEventUnsupported) {
		t.Fatalf("old capability carried to replacement %v", err)
	}
}
func TestHubRetainedEventRejectsMalformedCoverageAndSourceErrors(t *testing.T) {
	for _, kind := range []string{"malformed", "limit", "unavailable", "busy", "unsupported"} {
		t.Run(kind, func(t *testing.T) {
			h, url := newFlowHub(t)
			conn := connectEventAgent(t, h, url, true)
			out := startEventQuery(h, context.Background())
			request := readEventRequest(t, conn)
			reply := eventResult(t, request)
			if kind == "malformed" {
				reply.Snapshot.WindowCount++
			} else {
				reply.Error = kind
				reply.Snapshot = nil
			}
			if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeEventResult, EventResult: reply}); err != nil {
				t.Fatal(err)
			}
			result := <-out
			want := eventread.ErrMalformed
			switch kind {
			case "limit":
				want = eventread.ErrLimit
			case "unavailable":
				want = eventread.ErrUnavailable
			case "busy":
				want = ErrEventBusy
			case "unsupported":
				want = ErrEventUnsupported
			}
			if !errors.Is(result.err, want) || len(result.snapshot.Records) != 0 || result.generation != 0 {
				t.Fatalf("source error became capture %+v", result)
			}
		})
	}
}
func TestHubRetainedEventPendingReadFailsOnReplacementOrTimeout(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(strings.ToLower(string(rune('a'+map[bool]int{false: 0, true: 1}[replace]))), func(t *testing.T) {
			h, url := newFlowHub(t)
			conn := connectEventAgent(t, h, url, true)
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			out := startEventQuery(h, ctx)
			_ = readEventRequest(t, conn)
			if replace {
				_ = connectEventAgent(t, h, url, true)
			}
			result := <-out
			want := ErrEventTimeout
			if replace {
				want = ErrEventOffline
			}
			if !errors.Is(result.err, want) {
				t.Fatalf("stale pending read %+v", result)
			}
			h.eventMu.Lock()
			pending := h.eventPending
			h.eventMu.Unlock()
			if pending != nil {
				t.Fatal("pending event request leaked")
			}
		})
	}
}
