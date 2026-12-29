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
	ErrAdBlockUnavailable = errors.New("ad block configuration unavailable")
	ErrAdBlockConflict    = errors.New("ad block configuration changed; reload before applying")
	ErrAdBlockInvalid     = errors.New("choose default or strict configured filter mode")
	ErrAdBlockUncertain   = errors.New("ad block update could not be confirmed; reload before retrying")
	adBlockMutation       sync.Mutex
)

type AdBlockConfigView struct {
	Mode     string `json:"mode,omitempty"`
	Revision string `json:"revision"`
	Writable bool   `json:"writable"`
}
type AdBlockConfigPatch struct {
	Revision string `json:"revision"`
	Mode     string `json:"mode"`
}
type AdBlockConfigUpdate struct {
	View    AdBlockConfigView  `json:"view"`
	Changed bool               `json:"changed"`
	Before  *AdBlockConfigView `json:"-"`
}
type adBlockState struct {
	config     map[string]any
	view       AdBlockConfigView
	generation uint64
}

func parseAdBlockConfig(data []byte) (adBlockState, error) {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	var policy map[string]json.RawMessage
	if json.Unmarshal(root["policy"], &policy) != nil {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	var config map[string]any
	decoder := json.NewDecoder(bytes.NewReader(policy["adblock_ext"]))
	decoder.UseNumber()
	if decoder.Decode(&config) != nil || config == nil {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	users, ok := config["userconfig"].(map[string]any)
	if !ok || users == nil {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	mode := ""
	if users["ads-adv"] == "on" {
		mode = "strict"
	} else if users["ads-adv"] == "off" {
		mode = "default"
	}
	encoded, _ := json.Marshal(config)
	sum := sha256.Sum256(encoded)
	return adBlockState{config: config, view: AdBlockConfigView{Mode: mode, Revision: hex.EncodeToString(sum[:]), Writable: true}}, nil
}
func (s *Service) readAdBlockConfig(ctx context.Context) (adBlockState, error) {
	if !s.secretsReady() {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch := s.fetchInitFn
	lan := s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return adBlockState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return adBlockState{}, ErrNotPaired
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return adBlockState{}, ErrAdBlockUnavailable
	}
	state, err := parseAdBlockConfig(data)
	state.generation = generation
	return state, err
}
func (s *Service) GetAdBlockConfig(ctx context.Context) (AdBlockConfigView, error) {
	state, err := s.readAdBlockConfig(ctx)
	return state.view, err
}
func (s *Service) UpdateAdBlockConfig(ctx context.Context, patch AdBlockConfigPatch) (AdBlockConfigUpdate, error) {
	adBlockMutation.Lock()
	defer adBlockMutation.Unlock()
	result := AdBlockConfigUpdate{}
	if !ValidDoHRevision(patch.Revision) || patch.Mode != "default" && patch.Mode != "strict" {
		return result, ErrAdBlockInvalid
	}
	state, err := s.readAdBlockConfig(ctx)
	if err != nil {
		return result, err
	}
	before := state.view
	result.Before = &before
	result.View = before
	if patch.Revision != before.Revision {
		return result, ErrAdBlockConflict
	}
	if patch.Mode == before.Mode {
		return result, nil
	}
	mode := "off"
	if patch.Mode == "strict" {
		mode = "on"
	}
	state.config["userconfig"].(map[string]any)["ads-adv"] = mode
	expected, _ := json.Marshal(state.config)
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
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "policy", "value": map[string]any{"adblock_ext": state.config}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrAdBlockUncertain
	}
	after, readErr := s.readAdBlockConfig(ctx)
	actual, _ := json.Marshal(after.config)
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	confirmed := readErr == nil && !changed && bytes.Equal(expected, actual)
	if confirmed {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if !confirmed {
		return result, ErrAdBlockUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}
func AdBlockConfigHistory(view AdBlockConfigView) map[string]any {
	return map[string]any{"mode": view.Mode}
}
