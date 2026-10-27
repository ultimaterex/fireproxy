package wsclient

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/scantasks"
	"github.com/gorilla/websocket"
	"strings"
	"testing"
	"time"
)

func clientScanFixture(t *testing.T) scantasks.Snapshot {
	t.Helper()
	s, err := scantasks.Normalize(scantasks.Raw{Exists: true, TasksPresent: true, SourceBytes: 2, TasksJSON: `{}`}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func clientScanReply(t *testing.T, peer *websocket.Conn) *agentws.ScanTasksResult {
	t.Helper()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if peer.ReadJSON(&env) != nil || env.Type != agentws.TypeScanTasksResult || env.ScanTasksResult == nil {
		t.Fatal("missing typed reply")
	}
	return env.ScanTasksResult
}
func TestScanTasksClientTypedDeadlineErrorsAndBusy(t *testing.T) {
	for _, kind := range []string{"valid", "busy", "unsupported", "malformed", "source-error", "canceled"} {
		t.Run(kind, func(t *testing.T) {
			client, conn, peer := clientFlowPair(t)
			calls := 0
			client.ReadScanTasks = func(ctx context.Context) (scantasks.Snapshot, error) {
				calls++
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 8*time.Second {
					t.Error("missing deadline")
				}
				s := clientScanFixture(t)
				if kind == "source-error" {
					return s, errors.New("SECRET error")
				}
				if kind == "malformed" {
					s.TasksComplete = false
				}
				return s, nil
			}
			if kind == "unsupported" {
				client.ReadScanTasks = nil
			}
			if kind == "busy" {
				client.scanTasksBusy = true
			}
			ctx := context.Background()
			if kind == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			id := strings.Repeat("a", 32)
			client.readScanTasks(ctx, conn, agentws.ScanTasksRead{ID: id})
			reply := clientScanReply(t, peer)
			if reply.ID != id {
				t.Fatal("correlation lost")
			}
			if kind == "valid" {
				if calls != 1 || reply.Error != "" || reply.Snapshot == nil || reply.Snapshot.Validate() != nil {
					t.Fatal("valid reply rejected")
				}
			} else {
				want := map[string]string{"busy": "busy", "unsupported": "unsupported", "malformed": "malformed", "source-error": "unavailable", "canceled": "unavailable"}[kind]
				if reply.Error != want || reply.Snapshot != nil {
					t.Fatalf("error not bounded: %+v", reply)
				}
			}
		})
	}
}
func TestScanTasksClientInvalidIdentityAndReplacementCannotReply(t *testing.T) {
	client, conn, _ := clientFlowPair(t)
	calls := 0
	client.ReadScanTasks = func(context.Context) (scantasks.Snapshot, error) { calls++; return clientScanFixture(t), nil }
	client.readScanTasks(context.Background(), conn, agentws.ScanTasksRead{ID: "invalid"})
	if calls != 0 {
		t.Fatal("invalid correlation read source")
	}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	client.ReadScanTasks = func(context.Context) (scantasks.Snapshot, error) {
		close(started)
		<-release
		return clientScanFixture(t), nil
	}
	go func() {
		client.readScanTasks(context.Background(), conn, agentws.ScanTasksRead{ID: strings.Repeat("a", 32)})
		close(finished)
	}()
	<-started
	client.mu.Lock()
	client.conn = nil
	client.mu.Unlock()
	close(release)
	<-finished
	if client.scanTasksBusy {
		t.Fatal("busy state leaked across connection replacement")
	}
}
