package fwapp

import (
	"context"
	"testing"
	"time"

	"fireproxy/pkg/sourceidentity"
)

type identityFixture struct {
	snapshot   sourceidentity.Snapshot
	generation uint64
	onRead     func()
}

func (f *identityFixture) ConnectionGeneration() uint64 { return f.generation }
func (f *identityFixture) QuerySourceIdentity(context.Context) (sourceidentity.Snapshot, uint64, error) {
	generation := f.generation
	if f.onRead != nil {
		f.onRead()
	}
	return f.snapshot, generation, nil
}

func TestSourceIdentityComparisonAndGenerationChanges(t *testing.T) {
	for _, mode := range []string{"match", "mismatch", "agent-changed", "controller-changed", "missing"} {
		t.Run(mode, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			creds, _, err := svc.vault.Load()
			if err != nil {
				t.Fatal(err)
			}
			digest, err := sourceidentity.Digest(creds.Gid)
			if err != nil {
				t.Fatal(err)
			}
			snapshot := sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: time.Now().UnixMilli(), State: "reported", SourceBytes: int64(len(creds.Gid)), Digest: digest}
			reader := &identityFixture{snapshot: snapshot, generation: 1}
			switch mode {
			case "mismatch":
				reader.snapshot.Digest, _ = sourceidentity.Digest("different")
			case "agent-changed":
				reader.onRead = func() { reader.generation++ }
			case "controller-changed":
				reader.onRead = func() { svc.mu.Lock(); svc.pairGeneration++; svc.mu.Unlock() }
			case "missing":
				reader.snapshot.State = "missing"
				reader.snapshot.SourceBytes = 0
				reader.snapshot.Digest = ""
			}
			got := svc.CompareAgentSourceIdentity(context.Background(), reader)
			expected := mode
			if mode != "match" && mode != "mismatch" {
				expected = "unknown"
			}
			if got.State != expected {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
