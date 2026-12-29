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

func TestLiveACLOrdinaryPrefixWaitsForAcknowledgement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	prefix := strings.Repeat("ordinary line\n", maxACLReadBytes/len("ordinary line\n")+2)
	if err := os.WriteFile(path, []byte(prefix+"[ACL][Blocked] later\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &CursorStore{Journal: map[string]string{}}
	follow := &Follow{ACL: &ACLFileReader{Path: path}, Store: store}
	state := &liveState{rate: 50}
	follow.pollACL(state)
	if !state.hasACL || len(state.buf) != 0 || state.aclOff <= 0 || state.aclOff > maxACLReadBytes {
		t.Fatalf("prefix not staged: %+v", state)
	}
	follow.Sink = func(agentws.LogsBatch) error { return errors.New("unacknowledged") }
	if follow.emit(state) == nil || store.ACLOffset != 0 {
		t.Fatal("failed empty batch advanced offset")
	}
	follow.pollACL(state)
	follow.Sink = func(batch agentws.LogsBatch) error {
		if len(batch.Lines) != 0 {
			t.Fatal("expected empty batch")
		}
		return nil
	}
	if err := follow.emit(state); err != nil || store.ACLOffset <= 0 {
		t.Fatal("acknowledged prefix not committed", err)
	}
	follow.pollACL(state)
	if len(state.buf) != 1 || state.buf[0].Line != "[ACL][Blocked] later" {
		t.Fatalf("later event lost: %+v", state)
	}
}

func TestLiveACLCallbackAdvancesReaderOnlyAfterSuccessfulCommit(t *testing.T) {
	reader := &ACLFileReader{Offset: 10}
	follow := &Follow{ACL: reader, Sink: func(agentws.LogsBatch) error { return nil }}
	state := &liveState{hasACL: true, aclOff: 20}
	follow.CommitACL = func(int64, string) error { return errors.New("save failed") }
	if follow.emit(state) == nil || reader.Offset != 10 {
		t.Fatal("failed commit changed reader")
	}
	state.hasACL = true
	follow.CommitACL = func(offset int64, _ string) error {
		if offset != 20 {
			t.Fatal(offset)
		}
		return nil
	}
	if err := follow.emit(state); err != nil || reader.Offset != 20 {
		t.Fatal("successful commit did not advance reader", err)
	}
}

func TestLiveACLTruncatedFileResetsOffsetThroughAcknowledgedPrefix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	prefix := strings.Repeat("ordinary line\n", maxACLReadBytes/len("ordinary line\n")+2)
	if err := os.WriteFile(path, []byte(prefix+"[ACL][Blocked] after truncation\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &CursorStore{Journal: map[string]string{}, ACLOffset: 3 * maxACLReadBytes}
	follow := &Follow{ACL: &ACLFileReader{Path: path}, Store: store, Sink: func(agentws.LogsBatch) error { return errors.New("unacknowledged") }}
	state := &liveState{rate: 50}
	follow.pollACL(state)
	if !state.hasACL || len(state.buf) != 0 || state.aclOff <= 0 || state.aclOff >= store.ACLOffset {
		t.Fatalf("truncated prefix did not stage reset: %+v", state)
	}
	if err := follow.emit(state); err == nil || store.ACLOffset != 3*maxACLReadBytes {
		t.Fatal("failed ACK committed truncated offset", err)
	}
	follow.pollACL(state)
	follow.Sink = func(agentws.LogsBatch) error { return nil }
	if err := follow.emit(state); err != nil {
		t.Fatal(err)
	}
	follow.pollACL(state)
	if len(state.buf) != 1 || state.buf[0].Line != "[ACL][Blocked] after truncation" {
		t.Fatalf("event after truncated prefix unavailable: %+v", state)
	}
}

func TestLiveACLReplacementIdentityWaitsForAcknowledgement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	old := "[ACL][Blocked] old\n"
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	reader := &ACLFileReader{Path: path}
	_, offset, err := reader.ReadNotable(1)
	if err != nil || reader.ReadIdentity == "" {
		t.Fatal(err)
	}
	store := &CursorStore{ACLOffset: offset, ACLIdentity: reader.ReadIdentity}
	if err := os.Rename(path, filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[ACL][Blocked] replacement first\n"+strings.Repeat("ordinary\n", 5)), 0600); err != nil {
		t.Fatal(err)
	}
	oldID := store.ACLIdentity
	follow := &Follow{ACL: reader, Store: store, Sink: func(agentws.LogsBatch) error { return errors.New("no ack") }}
	state := &liveState{rate: 50}
	follow.pollACL(state)
	if len(state.buf) != 1 || state.buf[0].Line != "[ACL][Blocked] replacement first" || state.aclIdentity == oldID {
		t.Fatalf("replacement not read: %+v", state)
	}
	if err := follow.emit(state); err == nil || store.ACLIdentity != oldID || store.ACLOffset != offset {
		t.Fatal("failed ack changed cursor", err)
	}
	follow.pollACL(state)
	follow.Sink = func(agentws.LogsBatch) error { return nil }
	if err := follow.emit(state); err != nil || store.ACLIdentity == oldID || store.ACLIdentity != reader.SavedIdentity {
		t.Fatal("ack did not commit new identity", err)
	}
}

func TestLiveACLEmptyReplacementStagesIdentityEvenAtSameOffset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	reader := &ACLFileReader{Path: path}
	_, _, err := reader.ReadNotable(1)
	if err != nil || reader.ReadIdentity == "" {
		t.Fatal(err)
	}
	store := &CursorStore{ACLIdentity: reader.ReadIdentity}
	old := store.ACLIdentity
	if err := os.Rename(path, filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	follow := &Follow{ACL: reader, Store: store, Sink: func(agentws.LogsBatch) error { return errors.New("no ack") }}
	state := &liveState{rate: 50}
	follow.pollACL(state)
	if !state.hasACL || state.aclOff != 0 || state.aclIdentity == old {
		t.Fatalf("identity-only reset not staged: %+v", state)
	}
	if err := follow.emit(state); err == nil || store.ACLIdentity != old {
		t.Fatal("failed ACK committed identity", err)
	}
	follow.pollACL(state)
	follow.Sink = func(agentws.LogsBatch) error { return nil }
	if err := follow.emit(state); err != nil || store.ACLIdentity == old {
		t.Fatal("new identity not committed", err)
	}
}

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

func TestLiveJournalRateLimitBackpressuresWithoutDropping(t *testing.T) {
	var delivered []string
	follow := &Follow{Sink: func(batch agentws.LogsBatch) error {
		for _, line := range batch.Lines {
			delivered = append(delivered, line.EventID)
		}
		return nil
	}}
	state := &liveState{rate: 1}
	first := agentws.LogLine{EventID: "journal:first", Line: "first"}
	second := agentws.LogLine{EventID: "journal:second", Line: "second"}
	if err := follow.acceptJournal(context.Background(), state, first); err != nil {
		t.Fatal(err)
	}
	state.window = time.Now().Add(-time.Second + 20*time.Millisecond)
	if err := follow.acceptJournal(context.Background(), state, second); err != nil {
		t.Fatal(err)
	}
	if err := follow.emit(state); err != nil {
		t.Fatal(err)
	}
	if strings.Join(delivered, ",") != "journal:first,journal:second" || state.dropped != 0 {
		t.Fatal("rate limit lost or reordered events", delivered, state.dropped)
	}
}

func TestLiveJournalBackpressureHonorsCancellation(t *testing.T) {
	follow := &Follow{Sink: func(agentws.LogsBatch) error { return nil }}
	state := &liveState{rate: 1, count: 1, window: time.Now(), buf: []agentws.LogLine{{Line: "first"}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := follow.acceptJournal(ctx, state, agentws.LogLine{Line: "second"}); !errors.Is(err, context.Canceled) {
		t.Fatal("backpressure did not stop", err)
	}
	if len(state.buf) != 0 {
		t.Fatal("undelivered row entered buffer after cancellation")
	}
}

func TestJournalFollowOverlapsCatchupAndKeepsStableIdentity(t *testing.T) {
	anchor := "s=synthetic;i=123"
	units := map[string]string{"synthetic.service": "unbound"}
	args := journalFollowArgs(units, anchor)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--no-tail") || !strings.Contains(joined, "--cursor "+anchor) || strings.Contains(joined, "--after-cursor") || strings.Contains(joined, "-n 0") {
		t.Fatal("follow can skip transition events", args)
	}
	follow := &Follow{Units: units}
	_, worker, finish, ok := follow.begin(context.Background(), anchor, nil, nil)
	if !ok || worker.AfterCursor != anchor {
		t.Fatal("overlap was not bound to worker")
	}
	finish()
	emptyArgs := strings.Join(journalFollowArgs(units, ""), " ")
	if !strings.Contains(emptyArgs, "--no-tail") || strings.Contains(emptyArgs, "--cursor") || strings.Contains(emptyArgs, "-n 0") {
		t.Fatal("empty journal fallback skips retained entries", emptyArgs)
	}
	seedRow := `{"__CURSOR":"seed-cursor","MESSAGE":"error seed","PRIORITY":"3","_SYSTEMD_UNIT":"synthetic.service"}`
	gapRow := `{"__CURSOR":"gap-cursor","MESSAGE":"error transition","PRIORITY":"3","_SYSTEMD_UNIT":"synthetic.service"}`
	reader := &JournalReader{Units: units, Run: func(string, string, int, int) (string, string, error) { return seedRow + "\n", "seed-cursor", nil }}
	seed, _, err := reader.ReadUnit("synthetic.service", "", 7)
	replayed := parseFollowJSON(seedRow, units)
	gap := parseFollowJSON(gapRow, units)
	if err != nil || len(seed) != 1 || replayed == nil || gap == nil || seed[0].EventID == "" || seed[0].EventID != replayed.EventID || gap.EventID == replayed.EventID {
		t.Fatal("overlap identity cannot deduplicate seed or retain transition", seed, replayed, gap, err)
	}
}

func TestLiveJournalBackpressurePropagatesDeliveryFailure(t *testing.T) {
	follow := &Follow{Sink: func(agentws.LogsBatch) error { return errors.New("delivery failed") }}
	state := &liveState{rate: 1, count: 1, window: time.Now(), buf: []agentws.LogLine{{Line: "first"}}}
	if err := follow.acceptJournal(context.Background(), state, agentws.LogLine{Line: "second"}); err == nil {
		t.Fatal("failed flush was ignored")
	}
	if len(state.buf) != 0 || state.dropped != 0 {
		t.Fatal("later row was incorrectly accepted or counted as delivered")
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
	f := &Follow{Store: store, Sink: func(agentws.LogsBatch) error { return nil }, CommitACL: func(int64, string) error { calls++; return errors.New("connection replaced") }}
	st := &liveState{buf: []agentws.LogLine{{Line: "ACL"}}, hasACL: true, aclOff: 99}
	if f.emit(st) == nil || calls != 1 || store.ACLOffset != 0 {
		t.Fatal("connection guard bypassed")
	}
}

func TestFollowStopCancelsPendingDeliveryAndSerializesRuns(t *testing.T) {
	f := &Follow{}
	entered := make(chan struct{})
	done := make(chan struct{})
	_, worker, finish, ok := f.begin(context.Background(), "", func(ctx context.Context, _ agentws.LogsBatch) error { close(entered); <-ctx.Done(); return ctx.Err() }, nil)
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
	if _, _, _, ok := f.begin(context.Background(), "", nil, nil); ok {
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
	_, _, finishNext, ok := f.begin(context.Background(), "", nil, nil)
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
