package fwapp

import (
	"fireproxy/pkg/sourceidentity"
	"testing"
	"time"
)

func TestCaptureIdentityAtomicComparisonAndLease(t *testing.T) {
	for _, change := range []string{"match", "mismatch", "missing", "old", "invalid", "pairing", "vault"} {
		t.Run(change, func(t *testing.T) {
			s, _ := pairedMutateService(t)
			token := s.BeginCaptureIdentity()
			digest, _ := sourceidentity.Digest("g1")
			identity := &sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: time.Now().UnixMilli(), State: "reported", SourceBytes: 2, Digest: digest}
			expected := "match"
			switch change {
			case "mismatch":
				identity.Digest, _ = sourceidentity.Digest("other")
				expected = "mismatch"
			case "missing":
				identity.State = "missing"
				identity.SourceBytes = 0
				identity.Digest = ""
				expected = "unknown"
			case "old":
				identity = nil
				expected = "unknown"
			case "invalid":
				identity.Digest = "raw secret"
				expected = "unknown"
			case "pairing":
				s.mu.Lock()
				s.pairGeneration++
				s.mu.Unlock()
				expected = "unknown"
			case "vault":
				creds, _, _ := s.vault.Load()
				creds.Gid = "replacement"
				s.vault.Save(creds)
				expected = "unknown"
			}
			out := s.CompareCaptureIdentity(token, identity, 1)
			if out.State != expected || !ValidCaptureIdentityComparison(out) {
				t.Fatal(out)
			}
			if s.CaptureIdentityCurrent(token) != (change != "pairing" && change != "vault") {
				t.Fatal("lease state incorrect")
			}
		})
	}
}
func TestCaptureIdentityUnpairedAndNilRemainUnknown(t *testing.T) {
	var s *Service
	token := s.BeginCaptureIdentity()
	if !s.CaptureIdentityCurrent(token) || s.CompareCaptureIdentity(token, nil, 1).State != "unknown" {
		t.Fatal("nil service treated as match")
	}
	paired, _ := pairedMutateService(t)
	token = paired.BeginCaptureIdentity()
	paired.vault.Clear()
	if paired.CaptureIdentityCurrent(token) {
		t.Fatal("unpaired lease retained")
	}
	for _, v := range []SourceIdentityComparison{{State: "match", Reason: "reported-identifiers-equal", ReadAt: time.Now().Format(time.RFC3339Nano), AgentGeneration: 1}, {State: "unknown", Reason: "raw secret", ReadAt: time.Now().Format(time.RFC3339Nano)}} {
		if ValidCaptureIdentityComparison(v) {
			t.Fatal("forged binding accepted")
		}
	}
}

func TestCaptureIdentityZeroAgentGenerationCannotMatch(t *testing.T) {
	s, _ := pairedMutateService(t)
	token := s.BeginCaptureIdentity()
	digest, _ := sourceidentity.Digest("g1")
	identity := &sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: time.Now().UnixMilli(), State: "reported", SourceBytes: 2, Digest: digest}
	out := s.CompareCaptureIdentity(token, identity, 0)
	if out.State != "unknown" || out.Reason != "agent-source-changed" || !ValidCaptureIdentityComparison(out) {
		t.Fatal(out)
	}
}
