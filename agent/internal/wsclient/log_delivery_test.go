package wsclient

import (
	"context"
	"errors"
	"fireproxy/agent/internal/svclogs"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/flowread"
	"fmt"
	"github.com/gorilla/websocket"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func delivery(t *testing.T, peer *websocket.Conn) *agentws.LogsBatch {
	t.Helper()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if err := peer.ReadJSON(&env); err != nil || env.LogsBatch == nil {
		t.Fatalf("missing delivery %v", err)
	}
	return env.LogsBatch
}
func TestLogDeliveryFreshIdentityRejectsLateAndWrongConnectionACK(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	b := agentws.LogsBatch{ID: "b0", Lines: []agentws.LogLine{{EventID: "acl:stable", Line: "test"}}}
	first := make(chan error, 1)
	go func() { first <- c.sendLogBatch(conn, b, 20*time.Millisecond) }()
	old := delivery(t, peer)
	if err := <-first; err == nil {
		t.Fatal("unacknowledged delivery succeeded")
	}
	_, next, nextPeer := clientFlowPair(t)
	c.mu.Lock()
	c.conn = next
	c.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- c.sendLogBatch(next, b, time.Second) }()
	current := delivery(t, nextPeer)
	if old.ID == current.ID || current.ID == "b0" || current.Lines[0].EventID != b.Lines[0].EventID {
		t.Fatal("delivery identity reused or source identity changed")
	}
	c.acceptLogsAck(next, old.ID)
	c.acceptLogsAck(conn, current.ID)
	select {
	case err := <-done:
		t.Fatalf("stale ACK completed replacement: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	c.acceptLogsAck(next, current.ID)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	remaining := len(c.acks)
	c.mu.Unlock()
	if remaining != 0 {
		t.Fatal("pending ACK leaked")
	}
}
func TestLogCursorCommitRefusesReplacementAndPreservesRetryOffset(t *testing.T) {
	c, conn, _ := clientFlowPair(t)
	store := &svclogs.CursorStore{}
	c.Collector = &svclogs.Collector{Store: store}
	c.Follow = &svclogs.Follow{Store: store}
	c.mu.Lock()
	c.conn = nil
	c.mu.Unlock()
	if c.applyLogCursors(conn, &svclogs.PendingCursors{ACLOffset: 99}) == nil || store.ACLOffset != 0 {
		t.Fatal("old invocation committed cursors")
	}
	if c.applyLiveACLCursor(conn, 99, "identity") == nil || store.ACLOffset != 0 {
		t.Fatal("old live delivery committed cursor")
	}
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	if err := c.applyLogCursors(conn, &svclogs.PendingCursors{ACLOffset: 42}); err != nil || store.ACLOffset != 42 {
		t.Fatalf("acknowledged cursor %v", err)
	}
}

func TestLogDeliveryCancellationAndBusySyncDoNotCommit(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.sendBatchContext(ctx, conn, agentws.LogsBatch{ID: "b0"}) }()
	old := delivery(t, peer)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled delivery awaits ACK")
	}
	c.acceptLogsAck(conn, old.ID)
	c.mu.Lock()
	remaining := len(c.acks)
	c.inflight = true
	c.mu.Unlock()
	if remaining != 0 {
		t.Fatal("canceled ACK retained")
	}
	if c.syncOnce(conn, 0, "") == nil {
		t.Fatal("busy seed reported success")
	}
	c.mu.Lock()
	c.inflight = false
	c.conn = nil
	c.mu.Unlock()
	if c.syncOnce(conn, 0, "") == nil {
		t.Fatal("stale seed reported success")
	}
}

func TestLogCatchupDrainsCappedJournalBeforeCompletion(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	store := &svclogs.CursorStore{Journal: map[string]string{"a": "start"}}
	units := map[string]string{"a": "unbound"}
	c.Collector = &svclogs.Collector{Store: store, Units: units, Journal: &svclogs.JournalReader{Units: units, Limit: 1, Run: func(_ string, after string, _ int, _ int) (string, string, error) {
		n := 0
		if after != "start" {
			if _, err := fmt.Sscanf(after, "c%d", &n); err != nil {
				return "", "", err
			}
		}
		if n >= 3 {
			return "", after, nil
		}
		n++
		return fmt.Sprintf(`{"__CURSOR":"c%d","MESSAGE":"error %d","PRIORITY":"3"}`+"\n", n, n), fmt.Sprintf("c%d", n), nil
	}}}
	done := make(chan error, 1)
	go func() { done <- c.syncOnce(conn, 0, "") }()
	var seen []string
	for i := 0; i < 5; i++ {
		batch := delivery(t, peer)
		for _, line := range batch.Lines {
			seen = append(seen, line.Line)
		}
		c.acceptLogsAck(conn, batch.ID)
		if batch.Done {
			break
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "error 1,error 2,error 3" || store.Journal["a"] != "c3" {
		t.Fatal("capped backlog not delivered", seen, store.Journal)
	}
}

func TestLogCatchupRoundLimitReportsIncompleteAfterAcknowledgedProgress(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	store := &svclogs.CursorStore{Journal: map[string]string{"a": "start"}}
	units := map[string]string{"a": "unbound"}
	c.Collector = &svclogs.Collector{Store: store, Units: units, Journal: &svclogs.JournalReader{Units: units, Limit: 1, Run: func(_ string, after string, _ int, _ int) (string, string, error) {
		n := 0
		if after != "start" {
			if _, err := fmt.Sscanf(after, "c%d", &n); err != nil {
				return "", "", err
			}
		}
		n++
		return fmt.Sprintf(`{"__CURSOR":"c%d","MESSAGE":"error %d","PRIORITY":"3"}`+"\n", n, n), fmt.Sprintf("c%d", n), nil
	}}}
	done := make(chan error, 1)
	go func() { done <- c.syncOnce(conn, 0, "") }()
	for i := 0; i < maxLogCatchupRounds; i++ {
		batch := delivery(t, peer)
		if batch.Done {
			t.Fatal("incomplete catchup reported completion")
		}
		c.acceptLogsAck(conn, batch.ID)
	}
	if err := <-done; err == nil || store.Journal["a"] != fmt.Sprintf("c%d", maxLogCatchupRounds) {
		t.Fatal("bounded catchup lost progress or reported success", err, store.Journal)
	}
}

func TestLogCatchupStopKeepsAcknowledgedCursorAndDoesNotReportDone(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	store := &svclogs.CursorStore{Journal: map[string]string{"a": "start"}}
	units := map[string]string{"a": "unbound"}
	c.Collector = &svclogs.Collector{Store: store, Units: units, Journal: &svclogs.JournalReader{Units: units, Limit: 1, Run: func(_ string, after string, _ int, _ int) (string, string, error) {
		return `{"__CURSOR":"c1","MESSAGE":"error one","PRIORITY":"3"}` + "\n", "c1", nil
	}}}
	checks := 0
	done := make(chan error, 1)
	go func() { done <- c.syncOnceWhile(conn, 0, "", func() bool { checks++; return checks == 1 }) }()
	batch := delivery(t, peer)
	if batch.Done {
		t.Fatal("unread source reported complete")
	}
	c.acceptLogsAck(conn, batch.ID)
	if err := <-done; !errors.Is(err, context.Canceled) || store.Journal["a"] != "c1" {
		t.Fatal("stop lost acknowledged progress", err, store.Journal)
	}
}

func TestLogCatchupDoesNotReportDoneBeforeCursorSave(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] synthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(blocker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	store := &svclogs.CursorStore{Path: filepath.Join(blocker, "cursor.json"), Journal: map[string]string{}}
	c.Collector = &svclogs.Collector{Store: store, Units: map[string]string{}, ACL: &svclogs.ACLFileReader{Path: path}}
	done := make(chan error, 1)
	go func() { done <- c.syncOnce(conn, 0, "") }()
	batch := delivery(t, peer)
	if batch.Done {
		t.Error("completion announced before cursor save")
	}
	c.acceptLogsAck(conn, batch.ID)
	if err := <-done; err == nil {
		t.Fatal("cursor-save failure reported success")
	}
	if store.ACLOffset != 0 || store.ACLIdentity != "" {
		t.Fatal("failed save advanced in-memory cursor")
	}
}

func TestACKKindsCannotReleaseOtherDeliveryAndCanceledSendDoesNotWrite(t *testing.T) {
	c, conn, _ := clientFlowPair(t)
	logID := "log:" + strings.Repeat("a", 32)
	eventID := "ae-123"
	logAck, eventAck := make(chan struct{}, 1), make(chan struct{}, 1)
	c.acks = map[string]chan struct{}{logID: logAck, eventID: eventAck}
	c.acceptAgentEventsAck(conn, logID)
	c.acceptLogsAck(conn, eventID)
	if len(logAck) != 0 || len(eventAck) != 0 {
		t.Fatal("cross-kind acknowledgement accepted")
	}
	c.acceptAgentEventsAck(conn, eventID)
	c.acceptLogsAck(conn, logID)
	if len(logAck) != 1 || len(eventAck) != 1 {
		t.Fatal("correct kind rejected")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.sendBatchContext(ctx, conn, agentws.LogsBatch{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation before send %v", err)
	}
	if len(c.acks) != 2 {
		t.Fatal("canceled send registered waiter")
	}
	if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeLogsBatch, LogsBatch: &agentws.LogsBatch{Lines: []agentws.LogLine{{Line: strings.Repeat("x", flowread.MaxTransportBytes)}}}}); err == nil {
		t.Fatal("oversized unbounded log frame sent")
	}
}

func TestJournalReadRequestsOldestBoundedRowsAfterCursor(t *testing.T) {
	args := journalCtlArgs("synthetic.service", "cursor", 7, 200)
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "-n ") || !strings.Contains(joined, "--after-cursor cursor") {
		t.Fatalf("journal read can skip older rows: %v", args)
	}
}

func TestJournalStreamStopsAtConsumedCursor(t *testing.T) {
	var rows []string
	for i := 0; i < 300; i++ {
		rows = append(rows, fmt.Sprintf(`{"__CURSOR":"c%d","MESSAGE":"entry %d"}`, i, i))
	}
	stdout, cursor, limited, err := readJournalLines(strings.NewReader(strings.Join(rows, "\n")+"\n"), 200)
	if err != nil || !limited || cursor != "c199" || strings.Count(stdout, "\n") != 200 || strings.Contains(stdout, `"c200"`) {
		t.Fatalf("bounded journal stream cursor=%q limited=%v err=%v", cursor, limited, err)
	}
}

func TestRequestedLogFetchCarriesCorrelationThroughDurableAck(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	path := filepath.Join(t.TempDir(), "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] synthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &svclogs.CursorStore{}
	c.Collector = &svclogs.Collector{Store: store, ACL: &svclogs.ACLFileReader{Path: path}}
	requestID := strings.Repeat("a", 32)
	done := make(chan error, 1)
	go func() { done <- c.syncOnce(conn, 0, requestID) }()
	batch := delivery(t, peer)
	if batch.RequestID != requestID || batch.Done || store.ACLOffset != 0 {
		t.Fatal("fetch lost its correlation or advanced before ACK")
	}
	c.acceptLogsAck(conn, batch.ID)
	completion := delivery(t, peer)
	if !completion.Done || completion.RequestID != requestID || store.ACLOffset == 0 {
		t.Fatal("completion preceded cursor save or lost correlation")
	}
	c.acceptLogsAck(conn, completion.ID)
	if err := <-done; err != nil || store.ACLOffset == 0 {
		t.Fatalf("acknowledged fetch did not advance cursor: %v", err)
	}
}

func TestLiveStopDuringUnacknowledgedSeedCannotRestartFollow(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	c.ReadJournalAnchor = func(context.Context) (string, error) { return "synthetic-anchor", nil }
	path := filepath.Join(t.TempDir(), "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] seed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &svclogs.CursorStore{}
	c.Collector = &svclogs.Collector{Store: store, ACL: &svclogs.ACLFileReader{Path: path}}
	c.Follow = &svclogs.Follow{Store: store}
	c.liveGeneration = 1
	done := make(chan struct{})
	go func() { c.startLive(conn, 0, 1); close(done) }()
	batch := delivery(t, peer)
	c.mu.Lock()
	c.liveGeneration++
	c.mu.Unlock()
	c.Follow.Stop()
	if store.ACLOffset != 0 {
		t.Fatal("seed advanced before ACK")
	}
	c.acceptLogsAck(conn, batch.ID)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stale live seed stuck")
	}
	if c.Follow.Active() {
		t.Fatal("old start restarted follow after Stop")
	}
	// No worker was started, so the test never executes journalctl.
	if store.ACLOffset == 0 {
		t.Fatal("durable seed ACK was lost")
	}
}

func TestLiveAnchorIsReadBeforeSeedAndFailureDoesNotStartSeed(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("failure-%v", fail), func(t *testing.T) {
			c, conn, peer := clientFlowPair(t)
			units := map[string]string{"a": "unbound"}
			var order []string
			c.ReadJournalAnchor = func(context.Context) (string, error) {
				order = append(order, "anchor")
				if fail {
					return "", errors.New("secret")
				}
				return "synthetic-anchor", nil
			}
			c.Collector = &svclogs.Collector{Store: &svclogs.CursorStore{Journal: map[string]string{}}, Units: units, Journal: &svclogs.JournalReader{Units: units, Run: func(string, string, int, int) (string, string, error) {
				order = append(order, "seed")
				return "", "", nil
			}}}
			c.liveGeneration = 1
			done := make(chan struct{})
			go func() { c.startLive(conn, 0, 1); close(done) }()
			if !fail {
				for i := 0; i < 2; i++ {
					batch := delivery(t, peer)
					c.acceptLogsAck(conn, batch.ID)
				}
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("seed stuck")
			}
			want := "anchor,seed"
			if fail {
				want = "anchor"
			}
			if strings.Join(order, ",") != want {
				t.Fatal("anchor ordering", order)
			}
		})
	}
}

func TestLiveStopWhileReadingAnchorPreventsSeed(t *testing.T) {
	c, conn, _ := clientFlowPair(t)
	started, release := make(chan struct{}), make(chan struct{})
	c.ReadJournalAnchor = func(context.Context) (string, error) { close(started); <-release; return "synthetic-anchor", nil }
	units := map[string]string{"a": "unbound"}
	c.Collector = &svclogs.Collector{Store: &svclogs.CursorStore{Journal: map[string]string{}}, Units: units, Journal: &svclogs.JournalReader{Units: units, Run: func(string, string, int, int) (string, string, error) {
		t.Error("stopped seed read source")
		return "", "", nil
	}}}
	c.liveGeneration = 1
	done := make(chan struct{})
	go func() { c.startLive(conn, 0, 1); close(done) }()
	<-started
	c.mu.Lock()
	c.liveGeneration++
	c.mu.Unlock()
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stale anchor did not stop")
	}
}
