package agenthub

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/alarmarchive"
	"fireproxy/pkg/sourceidentity"
	"github.com/gorilla/websocket"
	"net/http"
	"strings"
	"testing"
	"time"
)

func connectArchiveAgent(t *testing.T, h *Hub, url string, capable bool) *websocket.Conn {
	t.Helper()
	generation := h.ConnectionGeneration()
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": []string{"Bearer synthetic-agent-token"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "archive-fixture", AlarmArchiveV1: capable}}) != nil {
		t.Fatal("hello")
	}
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		if h.ConnectionGeneration() > generation && h.Info().Host == "archive-fixture" && h.Info().AlarmArchiveV1 == capable {
			return conn
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("hello not applied")
	return nil
}
func hubArchiveFixture(t *testing.T) alarmarchive.Snapshot {
	t.Helper()
	s, err := alarmarchive.Normalize(alarmarchive.Raw{Exists: true, Count: 1, Records: []alarmarchive.RawRecord{{ID: "1", Score: 1700000000}}, SourceIdentity: &sourceidentity.Raw{}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type archiveAnswer struct {
	s          alarmarchive.Snapshot
	generation uint64
	err        error
}

func beginArchive(h *Hub, ctx context.Context) <-chan archiveAnswer {
	done := make(chan archiveAnswer, 1)
	go func() { s, g, err := h.QueryAlarmArchive(ctx); done <- archiveAnswer{s, g, err} }()
	return done
}
func archiveRequest(t *testing.T, conn *websocket.Conn) *agentws.AlarmArchiveRead {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if conn.ReadJSON(&env) != nil || env.Type != agentws.TypeAlarmArchiveRead || env.AlarmArchiveRead == nil {
		t.Fatal("missing typed request")
	}
	return env.AlarmArchiveRead
}
func TestHubArchiveCapabilityCorrelationAndMalformedReadback(t *testing.T) {
	h, url := newFlowHub(t)
	if _, _, err := h.QueryAlarmArchive(context.Background()); err != ErrAlarmArchiveOffline {
		t.Fatal("offline read")
	}
	old := connectArchiveAgent(t, h, url, false)
	if _, _, err := h.QueryAlarmArchive(context.Background()); err != ErrAlarmArchiveUnsupported {
		t.Fatal("old agent capability assumed")
	}
	_ = old.Close()
	conn := connectArchiveAgent(t, h, url, true)
	done := beginArchive(h, context.Background())
	request := archiveRequest(t, conn)
	snapshot := hubArchiveFixture(t)
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeAlarmArchiveResult, AlarmArchiveResult: &agentws.AlarmArchiveResult{ID: strings.Repeat("f", 32), Snapshot: &snapshot}})
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeAlarmArchiveResult, AlarmArchiveResult: &agentws.AlarmArchiveResult{ID: request.ID, Snapshot: &snapshot}})
	answer := <-done
	if answer.err != nil || answer.generation == 0 || len(answer.s.Records) != 1 {
		t.Fatal("correlated reply failed")
	}
	done = beginArchive(h, context.Background())
	request = archiveRequest(t, conn)
	snapshot.Count = 2
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeAlarmArchiveResult, AlarmArchiveResult: &agentws.AlarmArchiveResult{ID: request.ID, Snapshot: &snapshot}})
	if answer = <-done; answer.err != alarmarchive.ErrMalformed {
		t.Fatal("malformed completeness accepted")
	}
}
func TestHubArchiveBusyCancellationLateReplyAndReplacement(t *testing.T) {
	h, url := newFlowHub(t)
	conn := connectArchiveAgent(t, h, url, true)
	ctx, cancel := context.WithCancel(context.Background())
	first := beginArchive(h, ctx)
	oldRequest := archiveRequest(t, conn)
	if _, _, err := h.QueryAlarmArchive(context.Background()); err != ErrAlarmArchiveBusy {
		t.Fatal("concurrent read allowed")
	}
	cancel()
	if (<-first).err != ErrAlarmArchiveTimeout {
		t.Fatal("cancel not resolved")
	}
	next := beginArchive(h, context.Background())
	request := archiveRequest(t, conn)
	snapshot := hubArchiveFixture(t)
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeAlarmArchiveResult, AlarmArchiveResult: &agentws.AlarmArchiveResult{ID: oldRequest.ID, Snapshot: &snapshot}})
	select {
	case <-next:
		t.Fatal("late result satisfied next query")
	case <-time.After(10 * time.Millisecond):
	}
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeAlarmArchiveResult, AlarmArchiveResult: &agentws.AlarmArchiveResult{ID: request.ID, Snapshot: &snapshot}})
	if (<-next).err != nil {
		t.Fatal("next read failed")
	}
	pending := beginArchive(h, context.Background())
	_ = archiveRequest(t, conn)
	_ = connectArchiveAgent(t, h, url, true)
	if !errors.Is((<-pending).err, ErrAlarmArchiveOffline) {
		t.Fatal("replacement accepted prior source")
	}
}
