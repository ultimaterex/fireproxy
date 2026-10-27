package agenthub

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/scantasks"
	"github.com/gorilla/websocket"
	"net/http"
	"strings"
	"testing"
	"time"
)

func connectScanAgent(t *testing.T, h *Hub, url string, capable bool) *websocket.Conn {
	t.Helper()
	generation := h.ConnectionGeneration()
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": []string{"Bearer synthetic-agent-token"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "scan-fixture", ScanTasksV1: capable}}) != nil {
		t.Fatal("hello")
	}
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		if h.ConnectionGeneration() > generation && h.Info().Host == "scan-fixture" && h.Info().ScanTasksV1 == capable {
			return conn
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("hello not applied")
	return nil
}
func hubScanFixture(t *testing.T) scantasks.Snapshot {
	t.Helper()
	s, err := scantasks.Normalize(scantasks.Raw{Exists: true, TasksPresent: true, SourceBytes: 2, TasksJSON: `{}`}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type scanAnswer struct {
	s          scantasks.Snapshot
	generation uint64
	err        error
}

func beginScan(h *Hub, ctx context.Context) <-chan scanAnswer {
	done := make(chan scanAnswer, 1)
	go func() { s, g, err := h.QueryScanTasks(ctx); done <- scanAnswer{s, g, err} }()
	return done
}
func scanRequest(t *testing.T, conn *websocket.Conn) *agentws.ScanTasksRead {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if conn.ReadJSON(&env) != nil || env.Type != agentws.TypeScanTasksRead || env.ScanTasksRead == nil {
		t.Fatal("missing typed request")
	}
	return env.ScanTasksRead
}
func TestHubScanCapabilityCorrelationAndMalformedReadback(t *testing.T) {
	h, url := newFlowHub(t)
	if _, _, err := h.QueryScanTasks(context.Background()); err != ErrScanTasksOffline {
		t.Fatal("offline read")
	}
	old := connectScanAgent(t, h, url, false)
	if _, _, err := h.QueryScanTasks(context.Background()); err != ErrScanTasksUnsupported {
		t.Fatal("old agent capability assumed")
	}
	_ = old.Close()
	conn := connectScanAgent(t, h, url, true)
	done := beginScan(h, context.Background())
	request := scanRequest(t, conn)
	snapshot := hubScanFixture(t)
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &agentws.ScanTasksResult{ID: strings.Repeat("f", 32), Snapshot: &snapshot}})
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &agentws.ScanTasksResult{ID: request.ID, Snapshot: &snapshot}})
	answer := <-done
	if answer.err != nil || answer.generation == 0 || !answer.s.TasksComplete {
		t.Fatal("correlated reply failed")
	}
	done = beginScan(h, context.Background())
	request = scanRequest(t, conn)
	snapshot.TasksComplete = false
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &agentws.ScanTasksResult{ID: request.ID, Snapshot: &snapshot}})
	if answer = <-done; answer.err != scantasks.ErrMalformed {
		t.Fatal("malformed completeness accepted")
	}
}
func TestHubScanBusyCancellationLateReplyAndReplacement(t *testing.T) {
	h, url := newFlowHub(t)
	conn := connectScanAgent(t, h, url, true)
	ctx, cancel := context.WithCancel(context.Background())
	first := beginScan(h, ctx)
	oldRequest := scanRequest(t, conn)
	if _, _, err := h.QueryScanTasks(context.Background()); err != ErrScanTasksBusy {
		t.Fatal("concurrent read allowed")
	}
	cancel()
	if (<-first).err != ErrScanTasksTimeout {
		t.Fatal("cancel not resolved")
	}
	next := beginScan(h, context.Background())
	request := scanRequest(t, conn)
	snapshot := hubScanFixture(t)
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &agentws.ScanTasksResult{ID: oldRequest.ID, Snapshot: &snapshot}})
	select {
	case <-next:
		t.Fatal("late result satisfied next query")
	case <-time.After(10 * time.Millisecond):
	}
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &agentws.ScanTasksResult{ID: request.ID, Snapshot: &snapshot}})
	if (<-next).err != nil {
		t.Fatal("next read failed")
	}
	pending := beginScan(h, context.Background())
	_ = scanRequest(t, conn)
	_ = connectScanAgent(t, h, url, true)
	if !errors.Is((<-pending).err, ErrScanTasksOffline) {
		t.Fatal("replacement accepted prior source")
	}
}
