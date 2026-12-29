package collect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestACLTrackerWaitsForCompleteLinesAndDetectsReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] partial"), 0600); err != nil {
		t.Fatal(err)
	}
	tracker := &ACLTracker{Path: path}
	if n, err := tracker.DeltaBlocked(); err != nil || n != 0 {
		t.Fatalf("partial line: %d %v", n, err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString(" done\n"); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := tracker.DeltaBlocked(); err != nil || n != 1 {
		t.Fatalf("completed line: %d %v", n, err)
	}
	if n, err := tracker.DeltaBlocked(); err != nil || n != 0 {
		t.Fatalf("repeat: %d %v", n, err)
	}
	if err = os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("[ACL][Blocked] replacement!\n"), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Stat(path + ".old")
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := os.Stat(path)
	if err != nil || replacement.Size() != old.Size() {
		t.Fatal("test requires equal sized files", err)
	}
	if n, err := tracker.DeltaBlocked(); err != nil || n != 1 {
		t.Fatalf("replacement: %d %v", n, err)
	}
}
