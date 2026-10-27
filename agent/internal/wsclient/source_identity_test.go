package wsclient

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/sourceidentity"
	"github.com/gorilla/websocket"
	"strings"
	"testing"
	"time"
)

func clientIdentityFixture(t *testing.T) sourceidentity.Snapshot {
	t.Helper()
	digest, err := sourceidentity.Digest("synthetic-opaque-id")
	s := sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: time.Now().UnixMilli(), State: "reported", SourceBytes: int64(len("synthetic-opaque-id")), Digest: digest}
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func clientIdentityReply(t *testing.T, peer *websocket.Conn) *agentws.SourceIdentityResult {
	t.Helper()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if peer.ReadJSON(&env) != nil || env.Type != agentws.TypeSourceIdentityResult || env.SourceIdentityResult == nil {
		t.Fatal("missing typed reply")
	}
	return env.SourceIdentityResult
}
func TestSourceIdentityClientTypedDeadlineErrorsAndBusy(t *testing.T) {
	for _, kind := range []string{"valid", "busy", "unsupported", "malformed", "source-error", "canceled"} {
		t.Run(kind, func(t *testing.T) {
			client, conn, peer := clientFlowPair(t)
			calls := 0
			client.ReadSourceIdentity = func(ctx context.Context) (sourceidentity.Snapshot, error) {
				calls++
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 8*time.Second {
					t.Error("missing deadline")
				}
				s := clientIdentityFixture(t)
				if kind == "source-error" {
					return s, errors.New("SECRET error")
				}
				if kind == "malformed" {
					s.Digest = "invalid"
				}
				return s, nil
			}
			if kind == "unsupported" {
				client.ReadSourceIdentity = nil
			}
			if kind == "busy" {
				client.sourceIdentityBusy = true
			}
			ctx := context.Background()
			if kind == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			id := strings.Repeat("a", 32)
			client.readSourceIdentity(ctx, conn, agentws.SourceIdentityRead{ID: id})
			reply := clientIdentityReply(t, peer)
			if reply.ID != id {
				t.Fatal("correlation lost")
			}
			if kind == "valid" {
				if calls != 1 || reply.Error != "" || reply.Snapshot == nil || reply.Snapshot.Validate() != nil {
					t.Fatal("valid reply rejected")
				}
			} else {
				want := map[string]string{"busy": "busy", "unsupported": "unsupported", "malformed": "malformed", "source-error": "malformed", "canceled": "unavailable"}[kind]
				if reply.Error != want || reply.Snapshot != nil {
					t.Fatalf("error not bounded: %+v", reply)
				}
			}
		})
	}
}
func TestSourceIdentityClientInvalidIdentityAndReplacementCannotReply(t *testing.T) {
	client, conn, _ := clientFlowPair(t)
	calls := 0
	client.ReadSourceIdentity = func(context.Context) (sourceidentity.Snapshot, error) { calls++; return clientIdentityFixture(t), nil }
	client.readSourceIdentity(context.Background(), conn, agentws.SourceIdentityRead{ID: "invalid"})
	if calls != 0 {
		t.Fatal("invalid correlation read source")
	}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	client.ReadSourceIdentity = func(context.Context) (sourceidentity.Snapshot, error) {
		close(started)
		<-release
		return clientIdentityFixture(t), nil
	}
	go func() {
		client.readSourceIdentity(context.Background(), conn, agentws.SourceIdentityRead{ID: strings.Repeat("a", 32)})
		close(finished)
	}()
	<-started
	client.mu.Lock()
	client.conn = nil
	client.mu.Unlock()
	close(release)
	<-finished
	if client.sourceIdentityBusy {
		t.Fatal("busy state leaked across connection replacement")
	}
}
