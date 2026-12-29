package tplink

import (
	"testing"
	"time"
)

func TestStopWaitsForPollLoopBeforeRestart(t *testing.T) {
	m := New(ModuleConfig{Interval: time.Hour})
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	// Starting again after Stop must succeed cleanly without overlapping loops.
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
}
