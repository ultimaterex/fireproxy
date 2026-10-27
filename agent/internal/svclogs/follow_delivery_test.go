package svclogs

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveACLRateLimitDefersUnreadRowsUntilAcknowledged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	var lines []string
	for i := 0; i < 7; i++ {
		lines = append(lines, fmt.Sprintf("[ACL][Blocked] event-%d", i))
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &CursorStore{}
	var delivered []string
	f := &Follow{ACL: &ACLFileReader{Path: path}, Store: store, Sink: func(batch agentws.LogsBatch) error {
		for _, line := range batch.Lines {
			delivered = append(delivered, line.EventID)
		}
		return nil
	}}
	state := &liveState{rate: 2}
	for len(delivered) < len(lines) {
		state.window = time.Now().Add(-2 * time.Second)
		f.pollACL(state)
		if len(state.buf) > 2 || !state.hasACL {
			t.Fatalf("unexpected rate-limited state %+v", state)
		}
		before := len(state.buf)
		f.pollACL(state)
		if len(state.buf) != before {
			t.Fatal("unacknowledged ACL rows reread")
		}
		if err := f.emit(state); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for _, id := range delivered {
		if id == "" || seen[id] {
			t.Fatal("missing or duplicate source identity")
		}
		seen[id] = true
	}
	if len(delivered) != len(lines) {
		t.Fatalf("lost rows %d", len(delivered))
	}
}

func TestFailedLiveACLDeliveryCannotAdvanceOnLaterJournalACK(t *testing.T) {
	store := &CursorStore{}
	fail := true
	f := &Follow{Store: store, Sink: func(agentws.LogsBatch) error {
		if fail {
			return errors.New("persistence failed")
		}
		return nil
	}}
	st := &liveState{buf: []agentws.LogLine{{EventID: "acl:pending", Line: "ACL"}}, hasACL: true, aclOff: 99}
	if f.emit(st) == nil || store.ACLOffset != 0 {
		t.Fatal("failed delivery advanced cursor")
	}
	fail = false
	st.buf = []agentws.LogLine{{EventID: "journal:next", Line: "journal"}}
	if f.emit(st) != nil || store.ACLOffset != 0 {
		t.Fatal("journal ACK committed failed ACL offset")
	}
	// A subsequent ACL poll can replay from persisted offset, preserving event ID.
	st.buf = []agentws.LogLine{{EventID: "acl:pending", Line: "ACL"}}
	st.hasACL = true
	st.aclOff = 99
	if f.emit(st) != nil || store.ACLOffset != 99 {
		t.Fatal("successful replay did not commit cursor")
	}
}
func TestLiveACLCommitGuardErrorKeepsPersistedCursor(t *testing.T) {
	store := &CursorStore{}
	calls := 0
	f := &Follow{Store: store, Sink: func(agentws.LogsBatch) error { return nil }, CommitACL: func(int64) error { calls++; return errors.New("connection replaced") }}
	st := &liveState{buf: []agentws.LogLine{{Line: "ACL"}}, hasACL: true, aclOff: 99}
	if f.emit(st) == nil || calls != 1 || store.ACLOffset != 0 {
		t.Fatal("connection guard bypassed")
	}
}

func TestFollowStopCancelsPendingDeliveryAndSerializesRuns(t *testing.T) {
	f := &Follow{}
	entered := make(chan struct{})
	done := make(chan struct{})
	_, worker, finish, ok := f.begin(context.Background(), func(ctx context.Context, _ agentws.LogsBatch) error { close(entered); <-ctx.Done(); return ctx.Err() }, nil)
	if !ok {
		t.Fatal("initial run refused")
	}
	go func() {
		defer close(done)
		defer finish()
		st := &liveState{buf: []agentws.LogLine{{Line: "pending"}}}
		if worker.emit(st) != context.Canceled {
			t.Error("delivery cancellation lost")
		}
	}()
	<-entered
	if _, _, _, ok := f.begin(context.Background(), nil, nil); ok {
		t.Fatal("overlapping follow run")
	}
	stopped := make(chan struct{})
	go func() { f.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stop waited for reader ACK")
	}
	<-done
	if f.Active() {
		t.Fatal("completed old run still active")
	}
	_, _, finishNext, ok := f.begin(context.Background(), nil, nil)
	if !ok || !f.Active() {
		t.Fatal("replacement run refused")
	}
	finishNext()
	f.Stop()
}

func TestLiveMissingSinkCannotCommitCursor(t *testing.T) {
	store := &CursorStore{}
	f := &Follow{Store: store}
	st := &liveState{buf: []agentws.LogLine{{Line: "ACL"}}, hasACL: true, aclOff: 99}
	if f.emit(st) == nil || store.ACLOffset != 0 {
		t.Fatal("missing sink acknowledged data")
	}
}

func TestFollowReportsStartFailureAndSuppressesCanceledRun(t *testing.T) {
	// An empty PATH guarantees this test never executes a journalctl process.
	t.Setenv("PATH", t.TempDir())
	f := &Follow{}
	failures := make(chan error, 1)
	f.StartDelivery(context.Background(), nil, nil, func(err error) { failures <- err })
	select {
	case err := <-failures:
		if err == nil {
			t.Fatal("missing failure")
		}
	case <-time.After(time.Second):
		t.Fatal("start failure not reported")
	}
	f.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.StartDelivery(ctx, nil, nil, func(err error) { failures <- err })
	f.Stop()
	select {
	case err := <-failures:
		t.Fatalf("canceled run reported failure: %v", err)
	default:
	}
}
