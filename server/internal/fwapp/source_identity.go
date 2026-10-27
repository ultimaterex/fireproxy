package fwapp

import (
	"context"
	"crypto/subtle"
	"fireproxy/pkg/sourceidentity"
	"time"
)

// AgentSourceIdentityReader observes identity separately from event/scan data.
// Its result can never retroactively bind a previously captured dataset.
type AgentSourceIdentityReader interface {
	QuerySourceIdentity(context.Context) (sourceidentity.Snapshot, uint64, error)
	ConnectionGeneration() uint64
}
type SourceIdentityComparison struct {
	State                string `json:"state"`
	Reason               string `json:"reason"`
	AgentGeneration      uint64 `json:"agent_generation"`
	ControllerGeneration uint64 `json:"controller_generation"`
	ReadAt               string `json:"read_at"`
}

func UnknownSourceIdentity(reason string) SourceIdentityComparison {
	return SourceIdentityComparison{State: "unknown", Reason: reason, ReadAt: time.Now().UTC().Format(time.RFC3339Nano)}
}
func (s *Service) CompareAgentSourceIdentity(ctx context.Context, reader AgentSourceIdentityReader) SourceIdentityComparison {
	result := UnknownSourceIdentity("controller-unavailable")
	if s == nil || !s.secretsReady() {
		return result
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	s.mu.Unlock()
	result.ControllerGeneration = generation
	if err != nil {
		return result
	}
	if !paired || creds.SymKey == "" {
		result.Reason = "controller-unpaired"
		return result
	}
	expected, err := sourceidentity.Digest(creds.Gid)
	if err != nil {
		result.Reason = "controller-identity-unavailable"
		return result
	}
	if reader == nil {
		result.Reason = "agent-unavailable"
		return result
	}
	beforeAgentGeneration := reader.ConnectionGeneration()
	snapshot, agentGeneration, readErr := reader.QuerySourceIdentity(ctx)
	result.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
	if readErr != nil {
		result.Reason = "agent-unavailable"
		return result
	}
	if snapshot.Validate() != nil {
		result.Reason = "agent-identity-invalid"
		return result
	}
	if agentGeneration == 0 || agentGeneration != beforeAgentGeneration || reader.ConnectionGeneration() != agentGeneration {
		result.Reason = "agent-source-changed"
		return result
	}
	// Reread only the protected credential vault, never a router getter. Even a
	// vault replacement without a service generation increment cannot misbind it.
	s.mu.Lock()
	afterGeneration := s.pairGeneration
	after, stillPaired, afterErr := s.vault.Load()
	s.mu.Unlock()
	if afterErr != nil || !stillPaired || after.SymKey == "" || afterGeneration != generation {
		result.Reason = "controller-changed"
		return result
	}
	afterDigest, err := sourceidentity.Digest(after.Gid)
	if err != nil || subtle.ConstantTimeCompare([]byte(afterDigest), []byte(expected)) != 1 {
		result.Reason = "controller-changed"
		return result
	}
	if reader.ConnectionGeneration() != agentGeneration {
		result.Reason = "agent-source-changed"
		return result
	}
	result.AgentGeneration = agentGeneration
	if snapshot.State != "reported" {
		result.Reason = "agent-identity-" + snapshot.State
		return result
	}
	if subtle.ConstantTimeCompare([]byte(snapshot.Digest), []byte(expected)) == 1 {
		result.State = "match"
		result.Reason = "reported-identifiers-equal"
	} else {
		result.State = "mismatch"
		result.Reason = "reported-identifiers-differ"
	}
	return result
}
