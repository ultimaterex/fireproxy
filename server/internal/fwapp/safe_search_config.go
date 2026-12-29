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
	ErrSafeSearchUnavailable = errors.New("Safe Search configuration unavailable")
	ErrSafeSearchInvalid     = errors.New("invalid Safe Search platform changes")
	ErrSafeSearchConflict    = errors.New("Safe Search configuration changed; reload before applying")
	ErrSafeSearchUncertain   = errors.New("Safe Search update could not be confirmed; reload before retrying")
	safeSearchConfigMutation sync.Mutex
)
var safeSearchPlatforms = []string{"google", "bing", "duckduckgo", "youtube", "brave", "startpage"}

type SafeSearchConfigView struct {
	Platforms []SearchPlatform `json:"platforms"`
	Revision  string           `json:"revision"`
	Writable  bool             `json:"writable"`
}
type SafeSearchConfigPatch struct {
	Revision  string            `json:"revision"`
	Platforms map[string]string `json:"platforms"`
}
type SafeSearchConfigUpdate struct {
	View    SafeSearchConfigView  `json:"view"`
	Changed bool                  `json:"changed"`
	Before  *SafeSearchConfigView `json:"-"`
}
type safeSearchConfigState struct {
	config     map[string]any
	view       SafeSearchConfigView
	generation uint64
}

func validSafeSearchMode(id, mode string, legacy bool) bool {
	for _, platform := range safeSearchPlatforms {
		if id != platform {
			continue
		}
		if id == "youtube" {
			return mode == "strict" || mode == "moderate" || mode == "off" || legacy && mode == "on"
		}
		return mode == "on" || mode == "off"
	}
	return false
}
func parseSafeSearchConfig(raw json.RawMessage) (safeSearchConfigState, error) {
	data, err := unwrapCmdData(raw)
	if err != nil {
		return safeSearchConfigState{}, ErrSafeSearchUnavailable
	}
	var config map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&config) != nil || config == nil {
		return safeSearchConfigState{}, ErrSafeSearchUnavailable
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return safeSearchConfigState{}, ErrSafeSearchUnavailable
	}
	sum := sha256.Sum256(encoded)
	state := safeSearchConfigState{config: config, view: SafeSearchConfigView{Platforms: []SearchPlatform{}, Revision: hex.EncodeToString(sum[:]), Writable: true}}
	for _, id := range safeSearchPlatforms {
		if raw, present := config[id]; present {
			mode, _ := raw.(string)
			if !validSafeSearchMode(id, mode, true) {
				mode = ""
			}
			state.view.Platforms = append(state.view.Platforms, SearchPlatform{ID: id, Mode: mode})
		}
	}
	return state, nil
}
func (s *Service) readSafeSearchConfig(ctx context.Context) (safeSearchConfigState, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "safeSearchConfig", "value": map[string]any{}})
	if err != nil {
		return safeSearchConfigState{}, ErrSafeSearchUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return safeSearchConfigState{}, ErrNotPaired
	}
	state, err := parseSafeSearchConfig(raw)
	state.generation = generation
	return state, err
}
func (s *Service) GetSafeSearchConfig(ctx context.Context) (SafeSearchConfigView, error) {
	state, err := s.readSafeSearchConfig(ctx)
	return state.view, err
}
func (s *Service) UpdateSafeSearchConfig(ctx context.Context, patch SafeSearchConfigPatch) (SafeSearchConfigUpdate, error) {
	safeSearchConfigMutation.Lock()
	defer safeSearchConfigMutation.Unlock()
	result := SafeSearchConfigUpdate{}
	if !ValidDoHRevision(patch.Revision) || len(patch.Platforms) > len(safeSearchPlatforms) {
		return result, ErrSafeSearchInvalid
	}
	for id, mode := range patch.Platforms {
		if !validSafeSearchMode(id, mode, false) {
			return result, ErrSafeSearchInvalid
		}
	}
	current, err := s.readSafeSearchConfig(ctx)
	if err != nil {
		return result, err
	}
	result.View = current.view
	before := current.view
	result.Before = &before
	if patch.Revision != current.view.Revision {
		return result, ErrSafeSearchConflict
	}
	original, _ := json.Marshal(current.config)
	for id, mode := range patch.Platforms {
		current.config[id] = mode
	}
	expected, _ := json.Marshal(current.config)
	if bytes.Equal(original, expected) {
		return result, nil
	}
	s.mu.Lock()
	if current.generation != s.pairGeneration {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "safeSearchConfig", "value": current.config}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrSafeSearchUncertain
	}
	after, readErr := s.readSafeSearchConfig(ctx)
	actual, _ := json.Marshal(after.config)
	s.mu.Lock()
	changed := current.generation != s.pairGeneration
	if readErr == nil && !changed && bytes.Equal(expected, actual) {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if readErr != nil || !bytes.Equal(expected, actual) {
		return result, ErrSafeSearchUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}
func SafeSearchConfigHistory(view SafeSearchConfigView, patch SafeSearchConfigPatch) map[string]any {
	out := map[string]any{}
	for id := range patch.Platforms {
		out[id] = nil
		for _, platform := range view.Platforms {
			if platform.ID == id && platform.Mode != "" {
				out[id] = platform.Mode
			}
		}
	}
	return out
}
