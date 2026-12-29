package svclogs

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sync"
	"time"

	"fireproxy/pkg/agentws"
)

const (
	LiveRatePerSec   = 20
	LiveFlushEvery   = 500 * time.Millisecond
	LiveACLPollEvery = time.Second
)

// BatchSink receives live log batches (Done=false for stream chunks).
type BatchSink func(batch agentws.LogsBatch) error

// Follow runs journalctl -f + ACL polling until Stop or ctx cancel.
type Follow struct {
	Units       map[string]string
	ACL         *ACLFileReader
	Store       *CursorStore
	Sink        BatchSink
	CommitACL   func(int64, string) error
	RatePerSec  int
	AfterCursor string // global journal position observed before catchup; empty means retained beginning

	mu     sync.Mutex
	cancel context.CancelFunc
	active bool
	done   chan struct{}
}

// Start begins follow using a snapshot of the configured callbacks.
func (f *Follow) Start(parent context.Context) {
	sink := f.Sink
	f.StartDelivery(parent, func(_ context.Context, b agentws.LogsBatch) error {
		if sink != nil {
			return sink(b)
		}
		return fmt.Errorf("log sink unavailable")
	}, f.CommitACL, nil)
}

// StartDelivery binds callbacks to this run; reconnect cannot overwrite an old
// worker's sink or cursor guard while it is finishing an outstanding delivery.
func (f *Follow) StartDelivery(parent context.Context, sink func(context.Context, agentws.LogsBatch) error, commit func(int64, string) error, onFailure func(error)) {
	f.StartDeliveryAfter(parent, f.AfterCursor, sink, commit, onFailure)
}

// StartDeliveryAfter follows from a journal position captured before catchup.
// An empty cursor follows from the beginning of the retained journal.
func (f *Follow) StartDeliveryAfter(parent context.Context, afterCursor string, sink func(context.Context, agentws.LogsBatch) error, commit func(int64, string) error, onFailure func(error)) {
	ctx, worker, finish, ok := f.begin(parent, afterCursor, sink, commit)
	if !ok {
		return
	}
	go func() {
		defer finish()
		if err := worker.run(ctx); err != nil && ctx.Err() == nil && onFailure != nil {
			onFailure(err)
		}
	}()
}
func (f *Follow) begin(parent context.Context, afterCursor string, sink func(context.Context, agentws.LogsBatch) error, commit func(int64, string) error) (context.Context, *Follow, func(), bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active {
		return nil, nil, nil, false
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	f.cancel = cancel
	f.done = done
	f.active = true
	worker := &Follow{Units: f.Units, ACL: f.ACL, Store: f.Store, AfterCursor: afterCursor, Sink: func(b agentws.LogsBatch) error {
		if sink != nil {
			return sink(ctx, b)
		}
		return fmt.Errorf("log sink unavailable")
	}, CommitACL: commit, RatePerSec: f.RatePerSec}
	finish := func() {
		f.mu.Lock()
		if f.done == done {
			f.active = false
			f.cancel = nil
		}
		close(done)
		f.mu.Unlock()
	}
	return ctx, worker, finish, true
}

// Stop waits for the old worker, including any delivery/cursor commit, before
// permitting a new run to share its readers and cursor store.
func (f *Follow) Stop() {
	f.mu.Lock()
	cancel, done := f.cancel, f.done
	f.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// Active reports whether follow is running.
func (f *Follow) Active() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}

func (f *Follow) run(ctx context.Context) error {
	units := f.Units
	if units == nil {
		units = DefaultUnits
	}
	rate := f.RatePerSec
	if rate <= 0 {
		rate = LiveRatePerSec
	}

	args := journalFollowArgs(units, f.AfterCursor)
	cmd := exec.CommandContext(ctx, "journalctl", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	st := &liveState{rate: rate}
	lineCh := make(chan agentws.LogLine, 256)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		sc := bufio.NewScanner(stdout)
		buf := make([]byte, 0, 64*1024)
		sc.Buffer(buf, 1024*1024)
		for sc.Scan() {
			if ln := parseFollowJSON(sc.Text(), units); ln != nil {
				select {
				case lineCh <- *ln:
				case <-ctx.Done():
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			default:
			}
		}
	}()

	ticker := time.NewTicker(LiveFlushEvery)
	defer ticker.Stop()
	aclTick := time.NewTicker(LiveACLPollEvery)
	defer aclTick.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = f.emit(st)
			return ctx.Err()
		case <-readDone:
			if err := f.emit(st); err != nil {
				return err
			}
			return fmt.Errorf("journal follow ended")
		case ln := <-lineCh:
			if err := f.acceptJournal(ctx, st, ln); err != nil {
				return err
			}
			if len(st.buf) >= 50 {
				if err := f.emit(st); err != nil {
					return err
				}
			}
		case <-ticker.C:
			if err := f.emit(st); err != nil {
				return err
			}
		case <-aclTick.C:
			f.pollACL(st)
		}
	}
}

func journalFollowArgs(units map[string]string, afterCursor string) []string {
	args := []string{"-f", "--no-pager", "--no-tail", "-o", "json"}
	// The global anchor may not match a unit filter. Inclusive --cursor avoids
	// skipping the first matching entry after that anchor; event IDs deduplicate
	// any overlap with the preceding catchup.
	if afterCursor != "" {
		args = append(args, "--cursor", afterCursor)
	}
	for u := range units {
		args = append(args, "-u", u)
	}
	return args
}

type liveState struct {
	buf         []agentws.LogLine
	dropped     int
	seq         int
	rate        int
	window      time.Time
	count       int
	aclOff      int64
	aclIdentity string
	hasACL      bool
}

func (s *liveState) accept(ln agentws.LogLine) bool {
	now := time.Now()
	if s.window.IsZero() || now.Sub(s.window) >= time.Second {
		s.window = now
		s.count = 0
	}
	if s.count >= s.rate {
		return false
	}
	s.count++
	s.buf = append(s.buf, ln)
	return true
}

// Keep the journal pipe backpressured when the live window is full instead of
// discarding rows. Flush the prior window first and honor cancellation while
// waiting; reconnect catchup remains the fallback if the worker exits.
func (f *Follow) acceptJournal(ctx context.Context, st *liveState, ln agentws.LogLine) error {
	for !st.accept(ln) {
		if err := f.emit(st); err != nil {
			return err
		}
		delay := time.Until(st.window.Add(time.Second))
		if delay <= 0 {
			continue
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

func (f *Follow) emit(st *liveState) error {
	if len(st.buf) == 0 && !st.hasACL {
		return nil
	}
	st.seq++
	b := agentws.LogsBatch{
		ID:      fmt.Sprintf("live-%d", st.seq),
		Lines:   st.buf,
		Dropped: st.dropped,
		Done:    false,
	}
	st.buf = nil
	st.dropped = 0
	aclOff := st.aclOff
	aclIdentity := st.aclIdentity
	hasACL := st.hasACL
	st.hasACL = false
	if f.Sink == nil {
		return fmt.Errorf("log sink unavailable")
	}
	if f.Sink != nil {
		if err := f.Sink(b); err != nil {
			return err
		}
	}
	if hasACL {
		if f.CommitACL != nil {
			if err := f.CommitACL(aclOff, aclIdentity); err != nil {
				return err
			}
		} else if f.Store != nil {
			if err := f.Store.CommitACL(aclOff, aclIdentity); err != nil {
				return err
			}
		}
		if f.ACL != nil {
			f.ACL.Offset = aclOff
			if aclIdentity != "" {
				f.ACL.SavedIdentity = aclIdentity
			}
		}
	}
	return nil
}

func (f *Follow) pollACL(st *liveState) {
	if f.ACL == nil || st.hasACL {
		return
	}
	now := time.Now()
	if st.window.IsZero() || now.Sub(st.window) >= time.Second {
		st.window = now
		st.count = 0
	}
	remaining := st.rate - st.count
	if remaining <= 0 {
		return
	}
	if remaining > 50 {
		remaining = 50
	}
	if f.Store != nil {
		f.ACL.Offset = f.Store.ACLOffset
		f.ACL.SavedIdentity = f.Store.ACLIdentity
	}
	// Read only records that can enter this rate window. The rest stay behind
	// the persisted offset for a later poll rather than being dropped.
	lines, off, err := f.ACL.ReadNotable(remaining)
	identityChanged := f.ACL.ReadIdentity != "" && f.ACL.ReadIdentity != f.ACL.SavedIdentity
	if err != nil || (len(lines) == 0 && off == f.ACL.Offset && !identityChanged) {
		return
	}
	for _, ln := range lines {
		if !st.accept(ln) {
			return
		}
	}
	st.aclOff = off
	st.aclIdentity = f.ACL.ReadIdentity
	st.hasACL = true
}

func parseFollowJSON(raw string, units map[string]string) *agentws.LogLine {
	var row struct {
		Cursor   string `json:"__CURSOR"`
		Message  string `json:"MESSAGE"`
		Priority string `json:"PRIORITY"`
		Realtime string `json:"__REALTIME_TIMESTAMP"`
		Unit     string `json:"_SYSTEMD_UNIT"`
	}
	if json.Unmarshal([]byte(raw), &row) != nil || row.Message == "" {
		return nil
	}
	sev := priorityToSev(row.Priority)
	if !QuietKeep(sev, row.Message) {
		return nil
	}
	source, ok := units[row.Unit]
	if !ok || source == "" {
		return nil
	}
	ts := time.Now().Unix()
	if row.Realtime != "" {
		var us int64
		if _, err := fmt.Sscan(row.Realtime, &us); err == nil && us > 0 {
			ts = us / 1_000_000
		}
	}
	return &agentws.LogLine{EventID: journalEventID(row.Cursor), TS: ts, Source: source, Severity: sev, Line: row.Message}
}
