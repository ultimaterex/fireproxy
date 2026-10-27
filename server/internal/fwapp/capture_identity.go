package fwapp

import (
	"crypto/subtle"
	"fireproxy/pkg/sourceidentity"
	"time"
)

// CaptureIdentityToken stays server-side. It binds one acquisition and its cache
// lease to the protected controller identity observed before the agent read.
// It never contains or retains the agent's reported digest.
type CaptureIdentityToken struct {
	generation       uint64
	expected, reason string
}

func (s *Service) BeginCaptureIdentity() CaptureIdentityToken {
	token := CaptureIdentityToken{reason: "controller-unavailable"}
	if s == nil || !s.secretsReady() {
		return token
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	token.generation = s.pairGeneration
	creds, paired, err := s.vault.Load()
	if err != nil {
		return token
	}
	if !paired || creds.SymKey == "" {
		token.reason = "controller-unpaired"
		return token
	}
	token.expected, err = sourceidentity.Digest(creds.Gid)
	if err != nil {
		token.reason = "controller-identity-unavailable"
		return token
	}
	token.reason = ""
	return token
}
func (s *Service) CaptureIdentityCurrent(token CaptureIdentityToken) bool {
	current := s.BeginCaptureIdentity()
	return current.generation == token.generation && current.reason == token.reason && subtle.ConstantTimeCompare([]byte(current.expected), []byte(token.expected)) == 1
}

// CompareCaptureIdentity compares only identity acquired in the same atomic
// source invocation as the dataset. Equality is not attestation or operation ownership.
func (s *Service) CompareCaptureIdentity(token CaptureIdentityToken, identity *sourceidentity.Snapshot, agentGeneration uint64) SourceIdentityComparison {
	out := UnknownSourceIdentity(token.reason)
	out.ControllerGeneration = token.generation
	out.AgentGeneration = agentGeneration
	if !s.CaptureIdentityCurrent(token) {
		out.Reason = "controller-changed"
		return out
	}
	if agentGeneration == 0 {
		out.Reason = "agent-source-changed"
		return out
	}
	if token.reason != "" {
		return out
	}
	if identity == nil {
		out.Reason = "capture-identity-unavailable"
		return out
	}
	if identity.Validate() != nil {
		out.Reason = "agent-identity-invalid"
		return out
	}
	if identity.State != "reported" {
		out.Reason = "agent-identity-" + identity.State
		return out
	}
	if subtle.ConstantTimeCompare([]byte(token.expected), []byte(identity.Digest)) == 1 {
		out.State = "match"
		out.Reason = "captured-identifiers-equal"
	} else {
		out.State = "mismatch"
		out.Reason = "captured-identifiers-differ"
	}
	return out
}

// ValidCaptureIdentityComparison accepts only the sanitized capture-specific DTO.
func ValidCaptureIdentityComparison(v SourceIdentityComparison) bool {
	if _, err := time.Parse(time.RFC3339Nano, v.ReadAt); err != nil {
		return false
	}
	switch v.State {
	case "match":
		return v.Reason == "captured-identifiers-equal" && v.AgentGeneration > 0
	case "mismatch":
		return v.Reason == "captured-identifiers-differ" && v.AgentGeneration > 0
	case "unknown":
		switch v.Reason {
		case "agent-source-changed", "controller-unavailable", "controller-unpaired", "controller-identity-unavailable", "controller-changed", "capture-identity-unavailable", "agent-identity-invalid", "agent-identity-missing", "agent-identity-overflow":
			return true
		}
	}
	return false
}
