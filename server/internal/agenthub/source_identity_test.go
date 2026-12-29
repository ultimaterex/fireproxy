package agenthub

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/sourceidentity"
	"github.com/gorilla/websocket"
	"net/http"
	"strings"
	"testing"
	"time"
)

func connectIdentityAgent(t *testing.T, h *Hub, url string, capable bool) *websocket.Conn {
	t.Helper()
	generation := h.ConnectionGeneration()
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": []string{"Bearer synthetic-agent-token"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "identity-fixture", SourceIdentityV1: capable}}) != nil {
		t.Fatal("hello")
	}
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		if h.ConnectionGeneration() > generation && h.Info().Host == "identity-fixture" && h.Info().SourceIdentityV1 == capable {
			return conn
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("hello not applied")
	return nil
}
func hubIdentityFixture(t *testing.T) sourceidentity.Snapshot {
	t.Helper()
	digest, err := sourceidentity.Digest("synthetic-opaque-id")
	s := sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: time.Now().UnixMilli(), State: "reported", SourceBytes: 19, Digest: digest}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type identityAnswer struct {
	s          sourceidentity.Snapshot
	generation uint64
	err        error
}

func beginIdentity(h *Hub, ctx context.Context) <-chan identityAnswer {
	done := make(chan identityAnswer, 1)
	go func() { s, g, err := h.QuerySourceIdentity(ctx); done <- identityAnswer{s, g, err} }()
	return done
}
func identityRequest(t *testing.T, conn *websocket.Conn) *agentws.SourceIdentityRead {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if conn.ReadJSON(&env) != nil || env.Type != agentws.TypeSourceIdentityRead || env.SourceIdentityRead == nil {
		t.Fatal("missing typed request")
	}
	return env.SourceIdentityRead
}
func TestHubIdentityCapabilityCorrelationAndMalformedReadback(t *testing.T) {
	h, url := newFlowHub(t)
	if _, _, err := h.QuerySourceIdentity(context.Background()); err != ErrSourceIdentityOffline {
		t.Fatal("offline read")
	}
	old := connectIdentityAgent(t, h, url, false)
	if _, _, err := h.QuerySourceIdentity(context.Background()); err != ErrSourceIdentityUnsupported {
		t.Fatal("old agent capability assumed")
	}
	_ = old.Close()
	conn := connectIdentityAgent(t, h, url, true)
	done := beginIdentity(h, context.Background())
	request := identityRequest(t, conn)
	snapshot := hubIdentityFixture(t)
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeSourceIdentityResult, SourceIdentityResult: &agentws.SourceIdentityResult{ID: strings.Repeat("f", 32), Snapshot: &snapshot}})
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeSourceIdentityResult, SourceIdentityResult: &agentws.SourceIdentityResult{ID: request.ID, Snapshot: &snapshot}})
	answer := <-done
	if answer.err != nil || answer.generation == 0 || answer.s.State != "reported" {
		t.Fatal("correlated reply failed")
	}
	done = beginIdentity(h, context.Background())
	request = identityRequest(t, conn)
	snapshot.Digest = "invalid"
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeSourceIdentityResult, SourceIdentityResult: &agentws.SourceIdentityResult{ID: request.ID, Snapshot: &snapshot}})
	if answer = <-done; answer.err != sourceidentity.ErrMalformed {
		t.Fatal("malformed completeness accepted")
	}
}
func TestHubIdentityBusyCancellationLateReplyAndReplacement(t *testing.T) {
	h, url := newFlowHub(t)
	conn := connectIdentityAgent(t, h, url, true)
	ctx, cancel := context.WithCancel(context.Background())
	first := beginIdentity(h, ctx)
	oldRequest := identityRequest(t, conn)
	if _, _, err := h.QuerySourceIdentity(context.Background()); err != ErrSourceIdentityBusy {
		t.Fatal("concurrent read allowed")
	}
	cancel()
	if (<-first).err != ErrSourceIdentityTimeout {
		t.Fatal("cancel not resolved")
	}
	next := beginIdentity(h, context.Background())
	request := identityRequest(t, conn)
	snapshot := hubIdentityFixture(t)
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeSourceIdentityResult, SourceIdentityResult: &agentws.SourceIdentityResult{ID: oldRequest.ID, Snapshot: &snapshot}})
	select {
	case <-next:
		t.Fatal("late result satisfied next query")
	case <-time.After(10 * time.Millisecond):
	}
	_ = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeSourceIdentityResult, SourceIdentityResult: &agentws.SourceIdentityResult{ID: request.ID, Snapshot: &snapshot}})
	if (<-next).err != nil {
		t.Fatal("next read failed")
	}
	pending := beginIdentity(h, context.Background())
	_ = identityRequest(t, conn)
	_ = connectIdentityAgent(t, h, url, true)
	if !errors.Is((<-pending).err, ErrSourceIdentityOffline) {
		t.Fatal("replacement accepted prior source")
	}
}
