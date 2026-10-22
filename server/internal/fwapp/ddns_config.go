package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
)

var (
	ErrDDNSConfigUnavailable = errors.New("DDNS policy unavailable")
	ErrDDNSConfigInvalid     = errors.New("invalid DDNS policy changes")
	ErrDDNSConfigConflict    = errors.New("DDNS policy changed; reload before applying")
	ErrDDNSConfigUncertain   = errors.New("DDNS policy update could not be confirmed; reload before retrying")
	ddnsConfigMutation       sync.Mutex
)

type DDNSConfigView struct {
	Enabled   *bool  `json:"enabled,omitempty"`
	V4Enabled *bool  `json:"v4_enabled,omitempty"`
	V6Enabled *bool  `json:"v6_enabled,omitempty"`
	Revision  string `json:"revision"`
	Writable  bool   `json:"writable"`
}
type DDNSConfigPatch struct {
	Revision  string `json:"revision"`
	Enabled   *bool  `json:"enabled,omitempty"`
	V4Enabled *bool  `json:"v4_enabled,omitempty"`
	V6Enabled *bool  `json:"v6_enabled,omitempty"`
}
type DDNSConfigUpdate struct {
	View    DDNSConfigView  `json:"view"`
	Changed bool            `json:"changed"`
	Before  *DDNSConfigView `json:"-"`
}
type ddnsConfigState struct {
	policy     map[string]any
	view       DDNSConfigView
	generation uint64
}

func parseDDNSConfig(data []byte) (ddnsConfigState, error) {
	var root struct {
		Policy map[string]json.RawMessage `json:"policy"`
	}
	if json.Unmarshal(data, &root) != nil {
		return ddnsConfigState{}, ErrDDNSConfigUnavailable
	}
	var policy map[string]any
	decoder := json.NewDecoder(bytes.NewReader(root.Policy["ddns"]))
	decoder.UseNumber()
	if decoder.Decode(&policy) != nil || policy == nil {
		return ddnsConfigState{}, ErrDDNSConfigUnavailable
	}
	raw, _ := json.Marshal(policy)
	sum := sha256.Sum256(raw)
	explicit := func(key string) *bool {
		if value, ok := policy[key].(bool); ok {
			return &value
		}
		return nil
	}
	return ddnsConfigState{policy: policy, view: DDNSConfigView{Enabled: explicit("state"), V4Enabled: explicit("v4Enabled"), V6Enabled: explicit("v6Enabled"), Revision: hex.EncodeToString(sum[:]), Writable: true}}, nil
}
func (s *Service) readDDNSConfig(ctx context.Context) (ddnsConfigState, error) {
	if !s.secretsReady() {
		return ddnsConfigState{}, ErrDDNSConfigUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return ddnsConfigState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return ddnsConfigState{}, ErrDDNSConfigUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return ddnsConfigState{}, ErrNotPaired
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return ddnsConfigState{}, ErrDDNSConfigUnavailable
	}
	state, err := parseDDNSConfig(data)
	state.generation = generation
	return state, err
}
func (s *Service) GetDDNSConfig(ctx context.Context) (DDNSConfigView, error) {
	state, err := s.readDDNSConfig(ctx)
	return state.view, err
}
func (s *Service) UpdateDDNSConfig(ctx context.Context, patch DDNSConfigPatch) (DDNSConfigUpdate, error) {
	ddnsConfigMutation.Lock()
	defer ddnsConfigMutation.Unlock()
	result := DDNSConfigUpdate{}
	if !ValidDoHRevision(patch.Revision) {
		return result, ErrDDNSConfigInvalid
	}
	state, err := s.readDDNSConfig(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	before := state.view
	result.Before = &before
	if patch.Revision != state.view.Revision {
		return result, ErrDDNSConfigConflict
	}
	original, _ := json.Marshal(state.policy)
	if patch.Enabled != nil {
		state.policy["state"] = *patch.Enabled
	}
	if patch.V4Enabled != nil {
		state.policy["v4Enabled"] = *patch.V4Enabled
	}
	if patch.V6Enabled != nil {
		state.policy["v6Enabled"] = *patch.V6Enabled
	}
	expected, _ := json.Marshal(state.policy)
	if bytes.Equal(original, expected) {
		return result, nil
	}
	s.mu.Lock()
	if state.generation != s.pairGeneration {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "policy", "value": map[string]any{"ddns": state.policy}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrDDNSConfigUncertain
	}
	after, readErr := s.readDDNSConfig(ctx)
	actual, _ := json.Marshal(after.policy)
	if readErr != nil || !bytes.Equal(expected, actual) {
		return result, ErrDDNSConfigUncertain
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	if !changed {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}

// History contains only explicitly edited booleans, never WAN/IP or hidden policy fields.
func DDNSConfigHistory(view DDNSConfigView, patch DDNSConfigPatch) map[string]any {
	out := map[string]any{}
	if patch.Enabled != nil {
		out["enabled"] = view.Enabled
	}
	if patch.V4Enabled != nil {
		out["v4_enabled"] = view.V4Enabled
	}
	if patch.V6Enabled != nil {
		out["v6_enabled"] = view.V6Enabled
	}
	return out
}
