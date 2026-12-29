package svclogs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestACLFileReaderNotable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	content := "noise query ok\n" +
		"foo [ACL][Blocked] bad.example\n" +
		"another info line\n" +
		"bar [ACL][Blocked] worse.example\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &ACLFileReader{Path: path}
	lines, off, err := r.ReadNotable(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("lines=%d %+v", len(lines), lines)
	}
	if lines[0].Source != "dnsmasq" {
		t.Fatalf("source %q", lines[0].Source)
	}
	if off != int64(len(content)) {
		t.Fatalf("offset %d want %d", off, len(content))
	}
	// Second read: no new lines
	r.Offset = off
	lines2, off2, err := r.ReadNotable(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines2) != 0 || off2 != off {
		t.Fatalf("second read %+v off=%d", lines2, off2)
	}
}

func TestACLFileReaderRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	if err := os.WriteFile(path, []byte("old [ACL][Blocked] a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &ACLFileReader{Path: path, Offset: 1000} // past EOF → treat as rotate
	lines, _, err := r.ReadNotable(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 {
		t.Fatalf("after rotate got %d", len(lines))
	}
}

func TestACLFileReaderCapRetryAndByteOffsets(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("newline-%q", newline), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "acl.log")
			first := "noise café" + newline + "same [ACL][Blocked] event" + newline
			second := "noise" + newline + "same [ACL][Blocked] event" + newline
			if err := os.WriteFile(path, []byte(first+second), 0600); err != nil {
				t.Fatal(err)
			}
			r := &ACLFileReader{Path: path}
			rows, off, err := r.ReadNotable(1)
			if err != nil || len(rows) != 1 || off != int64(len(first)) {
				t.Fatalf("first rows=%+v offset=%d err=%v", rows, off, err)
			}
			retry, retryOff, err := r.ReadNotable(1)
			if err != nil || len(retry) != 1 || retryOff != off || retry[0].EventID == "" || retry[0].EventID != rows[0].EventID {
				t.Fatalf("unacked retry %+v %d %v", retry, retryOff, err)
			}
			r.Offset = off // acknowledged first batch
			next, end, err := r.ReadNotable(1)
			if err != nil || len(next) != 1 || end != int64(len(first+second)) || next[0].EventID == rows[0].EventID {
				t.Fatalf("next %+v %d %v", next, end, err)
			}
			r.Offset = end
			empty, _, err := r.ReadNotable(1)
			if err != nil || len(empty) != 0 {
				t.Fatalf("drained %+v %v", empty, err)
			}
			// Appending does not change identities on replay.
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.WriteString("new [ACL][Blocked] event" + newline)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			r.Offset = 0
			replay, _, err := r.ReadNotable(1)
			if err != nil || replay[0].EventID != rows[0].EventID {
				t.Fatalf("append changed replay identity %+v %v", replay, err)
			}
		})
	}
}

func TestACLCollectorDoesNotAdvanceBeforeAcknowledgement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	content := strings.Repeat("[ACL][Blocked] event\n", MaxLinesPerBatch+3)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	c := &Collector{ACL: &ACLFileReader{Path: path}, Store: &CursorStore{}}
	batches, pending, err := c.Collect(5)
	if err != nil || len(batches) != 1 || len(batches[0].Lines) != MaxLinesPerBatch {
		t.Fatalf("collect %+v %v", batches, err)
	}
	if c.Store.ACLOffset != 0 || pending.ACLOffset >= int64(len(content)) {
		t.Fatal("cursor skipped unread records")
	}
	retry, _, err := c.Collect(5)
	if err != nil || retry[0].Lines[0].EventID != batches[0].Lines[0].EventID {
		t.Fatal("retry identity changed")
	}
	if err := c.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	last, pending, err := c.Collect(5)
	if err != nil || len(last[0].Lines) != 3 || pending.ACLOffset != int64(len(content)) {
		t.Fatalf("remaining %+v %+v %v", last, pending, err)
	}
}

func TestACLPartialTailWaitsForCompleteLineAndPreservesRetryIdentity(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("ending-%q", ending), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "acl.log")
			complete := "[ACL][Blocked] first" + ending
			partial := "[ACL][Blocked] sec"
			if err := os.WriteFile(path, []byte(complete+partial), 0600); err != nil {
				t.Fatal(err)
			}
			r := &ACLFileReader{Path: path}
			rows, off, err := r.ReadNotable(50)
			if err != nil || len(rows) != 1 || off != int64(len(complete)) {
				t.Fatalf("partial emitted or skipped %+v %d %v", rows, off, err)
			}
			r.Offset = off
			rows, pending, err := r.ReadNotable(50)
			if err != nil || len(rows) != 0 || pending != off {
				t.Fatal("partial tail advanced")
			}
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.WriteString("ond" + ending)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			rows, end, err := r.ReadNotable(50)
			if err != nil || len(rows) != 1 || rows[0].Line != "[ACL][Blocked] second" || end != int64(len(complete+partial+"ond"+ending)) {
				t.Fatalf("continued event lost %+v %d %v", rows, end, err)
			}
			retry, retryEnd, err := r.ReadNotable(50)
			if err != nil || len(retry) != 1 || retryEnd != end || retry[0].EventID != rows[0].EventID {
				t.Fatal("completed tail retry identity changed")
			}
		})
	}
}

func TestACLZeroOffsetRetryDoesNotSkipEarlierEventsAfterGrowth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	first := "[ACL][Blocked] earliest\n"
	if err := os.WriteFile(path, []byte(first), 0600); err != nil {
		t.Fatal(err)
	}
	reader := &ACLFileReader{Path: path}
	rows, _, err := reader.ReadNotable(1)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	id := rows[0].EventID
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(strings.Repeat("ordinary line\n", 21000) + "[ACL][Blocked] later\n")
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	// Simulate a lost acknowledgement: the persisted offset is still zero.
	retry, offset, err := reader.ReadNotable(1)
	if err != nil || len(retry) != 1 || retry[0].Line != "[ACL][Blocked] earliest" || retry[0].EventID != id || offset != int64(len(first)) {
		t.Fatalf("unacknowledged event skipped after growth: %+v offset %d err %v", retry, offset, err)
	}
}

func TestACLBoundedOrdinaryPrefixKeepsLaterEventUntilAcknowledged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	prefix := strings.Repeat("ordinary line\n", maxACLReadBytes/len("ordinary line\n")+2)
	if err := os.WriteFile(path, []byte(prefix+"[ACL][Blocked] later\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &CursorStore{Journal: map[string]string{}}
	collector := &Collector{ACL: &ACLFileReader{Path: path}, Store: store}
	first, pending, err := collector.Collect(1)
	if err != nil || len(first) != 1 || len(first[0].Lines) != 0 || pending.ACLOffset <= 0 || pending.ACLOffset > maxACLReadBytes || store.ACLOffset != 0 || !pending.More {
		t.Fatalf("first %+v %+v %v", first, pending, err)
	}
	retry, again, err := collector.Collect(1)
	if err != nil || len(retry[0].Lines) != 0 || again.ACLOffset != pending.ACLOffset {
		t.Fatalf("unacknowledged prefix changed %+v %+v %v", retry, again, err)
	}
	if err := collector.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	next, final, err := collector.Collect(1)
	if err != nil || len(next) != 1 || len(next[0].Lines) != 1 || next[0].Lines[0].Line != "[ACL][Blocked] later" || final.ACLOffset != int64(len(prefix+"[ACL][Blocked] later\n")) || final.More {
		t.Fatalf("later event %+v %+v %v", next, final, err)
	}
}

func TestACLReadBoundaryDoesNotConsumePartialEvent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acl.log")
	line := "ordinary line\n"
	prefix := strings.Repeat(line, (maxACLReadBytes-5)/len(line))
	event := "[ACL][Blocked] " + strings.Repeat("x", 80) + "\n"
	if err := os.WriteFile(path, []byte(prefix+event), 0600); err != nil {
		t.Fatal(err)
	}
	reader := &ACLFileReader{Path: path}
	rows, offset, err := reader.ReadNotable(1)
	if err != nil || len(rows) != 0 || offset != int64(len(prefix)) {
		t.Fatalf("partial event consumed: %+v %d %v", rows, offset, err)
	}
	reader.Offset = offset
	rows, offset, err = reader.ReadNotable(1)
	if err != nil || len(rows) != 1 || rows[0].Line != strings.TrimSuffix(event, "\n") || offset != int64(len(prefix+event)) {
		t.Fatalf("boundary event lost: %+v %d %v", rows, offset, err)
	}
}

func TestACLReplacementLargerThanSavedOffsetStartsAtNewFileBeginning(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	reader := &ACLFileReader{Path: path}
	rows, offset, err := reader.ReadNotable(1)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	reader.Offset = offset
	reader.SavedIdentity = reader.ReadIdentity
	if err := os.Rename(path, filepath.Join(dir, "acl.log.1")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[ACL][Blocked] new-first\n"+strings.Repeat("ordinary line\n", 20)), 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, err = reader.ReadNotable(1)
	if err != nil || len(rows) != 1 || rows[0].Line != "[ACL][Blocked] new-first" {
		t.Fatalf("replacement start skipped: %+v %v", rows, err)
	}
}

func TestACLReplacementIdentityCommitsOnlyAfterAcknowledgementAndSurvivesReload(t *testing.T) {
	dir := t.TempDir()
	path, cursorPath := filepath.Join(dir, "acl.log"), filepath.Join(dir, "cursor.json")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := LoadCursorStore(cursorPath)
	if err != nil {
		t.Fatal(err)
	}
	c := &Collector{ACL: &ACLFileReader{Path: path}, Store: store}
	_, first, err := c.Collect(1)
	if err != nil || first.ACLIdentity == "" {
		t.Fatal(first, err)
	}
	if err := c.ApplyCursors(first); err != nil {
		t.Fatal(err)
	}
	oldIdentity, oldOffset := store.ACLIdentity, store.ACLOffset
	if err := os.Rename(path, filepath.Join(dir, "acl.log.1")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[ACL][Blocked] new-first\n"+strings.Repeat("ordinary line\n", 20)), 0600); err != nil {
		t.Fatal(err)
	}
	batches, pending, err := c.Collect(1)
	if err != nil || len(batches[0].Lines) != 1 || batches[0].Lines[0].Line != "[ACL][Blocked] new-first" || pending.ACLIdentity == oldIdentity {
		t.Fatal(batches, pending, err)
	}
	if store.ACLIdentity != oldIdentity || store.ACLOffset != oldOffset {
		t.Fatal("identity committed before acknowledgement")
	}
	retry, again, err := c.Collect(1)
	if err != nil || len(retry) != 1 || len(retry[0].Lines) != 1 || retry[0].Lines[0].EventID != batches[0].Lines[0].EventID || again.ACLIdentity != pending.ACLIdentity {
		t.Fatal("retry changed identity", retry, again, err)
	}
	if err := c.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadCursorStore(cursorPath)
	if err != nil || reloaded.ACLIdentity != pending.ACLIdentity || reloaded.ACLOffset != pending.ACLOffset {
		t.Fatal("identity not persisted", reloaded, err)
	}
}
