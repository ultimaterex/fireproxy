package wsclient

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/alarmarchive"
	"fireproxy/pkg/sourceidentity"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func clientArchiveFixture(t *testing.T) alarmarchive.Snapshot {
	t.Helper()
	s, err := alarmarchive.Normalize(alarmarchive.Raw{Exists: true, Count: 1, Records: []alarmarchive.RawRecord{{ID: "1", Score: 1700000000}}, SourceIdentity: &sourceidentity.Raw{}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func clientArchiveReply(t *testing.T, peer *websocket.Conn) *agentws.AlarmArchiveResult {
	t.Helper()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if peer.ReadJSON(&env) != nil || env.Type != agentws.TypeAlarmArchiveResult || env.AlarmArchiveResult == nil {
		t.Fatal("missing typed reply")
	}
	return env.AlarmArchiveResult
}
func TestAlarmArchiveClientTypedDeadlineErrorsAndBusy(t *testing.T) {
	for _, kind := range []string{"valid", "busy", "unsupported", "malformed", "source-error", "canceled"} {
		t.Run(kind, func(t *testing.T) {
			client, conn, peer := clientFlowPair(t)
			calls := 0
			client.ReadAlarmArchive = func(ctx context.Context) (alarmarchive.Snapshot, error) {
				calls++
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 8*time.Second {
					t.Error("missing deadline")
				}
				s := clientArchiveFixture(t)
				if kind == "source-error" {
					return s, errors.New("SECRET error")
				}
				if kind == "malformed" {
					s.Count = 2
				}
				return s, nil
			}
			if kind == "unsupported" {
				client.ReadAlarmArchive = nil
			}
			if kind == "busy" {
				client.alarmArchiveBusy = true
			}
			ctx := context.Background()
			if kind == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			id := strings.Repeat("a", 32)
			client.readAlarmArchive(ctx, conn, agentws.AlarmArchiveRead{ID: id})
			reply := clientArchiveReply(t, peer)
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
func TestAlarmArchiveClientInvalidIdentityAndReplacementCannotReply(t *testing.T) {
	client, conn, _ := clientFlowPair(t)
	calls := 0
	client.ReadAlarmArchive = func(context.Context) (alarmarchive.Snapshot, error) { calls++; return clientArchiveFixture(t), nil }
	client.readAlarmArchive(context.Background(), conn, agentws.AlarmArchiveRead{ID: "invalid"})
	if calls != 0 {
		t.Fatal("invalid correlation read source")
	}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	client.ReadAlarmArchive = func(context.Context) (alarmarchive.Snapshot, error) {
		close(started)
		<-release
		return clientArchiveFixture(t), nil
	}
	go func() {
		client.readAlarmArchive(context.Background(), conn, agentws.AlarmArchiveRead{ID: strings.Repeat("a", 32)})
		close(finished)
	}()
	<-started
	client.mu.Lock()
	client.conn = nil
	client.mu.Unlock()
	close(release)
	<-finished
	if client.alarmArchiveBusy {
		t.Fatal("busy state leaked across connection replacement")
	}
}

// Exercise the actual session hello and dispatcher over a loopback-only synthetic peer.
func TestAlarmArchiveSessionAnnouncesAndDispatches(t *testing.T) {
	observed := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			observed <- err
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var hello agentws.Envelope
		if err = conn.ReadJSON(&hello); err != nil {
			observed <- err
			return
		}
		if hello.Type != agentws.TypeHello || hello.Hello == nil || !hello.Hello.AlarmArchiveV1 {
			observed <- errors.New("archive capability missing")
			return
		}
		id := strings.Repeat("a", 32)
		if err = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeAlarmArchiveRead, AlarmArchiveRead: &agentws.AlarmArchiveRead{ID: id}}); err != nil {
			observed <- err
			return
		}
		var result agentws.Envelope
		if err = conn.ReadJSON(&result); err != nil {
			observed <- err
			return
		}
		if result.Type != agentws.TypeAlarmArchiveResult || result.AlarmArchiveResult == nil || result.AlarmArchiveResult.ID != id || result.AlarmArchiveResult.Snapshot == nil || result.AlarmArchiveResult.Snapshot.SourceIdentity == nil || result.AlarmArchiveResult.Snapshot.Validate() != nil {
			observed <- errors.New("invalid dispatched response")
			return
		}
		observed <- nil
	}))
	defer server.Close()
	client := &Client{URL: "ws" + strings.TrimPrefix(server.URL, "http"), ReadAlarmArchive: func(context.Context) (alarmarchive.Snapshot, error) { return clientArchiveFixture(t), nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { _ = client.session(ctx); close(done) }()
	if err := <-observed; err != nil {
		t.Fatal(err)
	}
	<-done
}
