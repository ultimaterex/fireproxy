package fwapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrDoHResolverConflict    = errors.New("resolver configuration changed; reload before applying")
	ErrDoHResolverUnavailable = errors.New("resolver configuration unavailable")
	ErrDoHResolverInvalid     = errors.New("invalid resolver selection")
	ErrDoHResolverEmpty       = errors.New("select at least one resolver; an empty selection makes the router fall back to all resolvers")
	ErrDoHResolverUncertain   = errors.New("resolver update could not be confirmed; reload configuration before retrying")
	dohResolverMutation       sync.Mutex
)

type DoHResolverCandidate struct {
	ID       string `json:"id"`
	Selected bool   `json:"selected"`
}
type DoHResolverView struct {
	Candidates        []DoHResolverCandidate `json:"candidates"`
	PreservedSelected int                    `json:"preserved_selected"`
	Revision          string                 `json:"revision"`
	Writable          bool                   `json:"writable"`
}
type DoHResolverPatch struct {
	Revision string   `json:"revision"`
	Add      []string `json:"add"`
	Remove   []string `json:"remove"`
}
type DoHResolverUpdate struct {
	View    DoHResolverView  `json:"view"`
	Changed bool             `json:"changed"`
	Before  *DoHResolverView `json:"-"`
}

type dohResolverState struct {
	selected, all []string
	view          DoHResolverView
	generation    uint64
}

func parseDoHResolverState(raw json.RawMessage) (dohResolverState, error) {
	data, err := unwrapCmdData(raw)
	if err != nil {
		return dohResolverState{}, ErrDoHResolverUnavailable
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return dohResolverState{}, ErrDoHResolverUnavailable
	}
	var selected, all []string
	if len(root["selectedServers"]) == 0 || string(root["selectedServers"]) == "null" || json.Unmarshal(root["selectedServers"], &selected) != nil || len(root["allServers"]) == 0 || string(root["allServers"]) == "null" || json.Unmarshal(root["allServers"], &all) != nil || len(selected) > 256 || len(all) > 256 {
		return dohResolverState{}, ErrDoHResolverUnavailable
	}
	state := dohResolverState{selected: selected, all: all, view: DoHResolverView{Candidates: []DoHResolverCandidate{}, Writable: true}}
	revisionData, _ := json.Marshal([][]string{selected, all})
	sum := sha256.Sum256(revisionData)
	state.view.Revision = hex.EncodeToString(sum[:])
	chosen := map[string]bool{}
	for _, id := range selected {
		chosen[id] = true
	}
	seen := map[string]bool{}
	for _, id := range all {
		if !servicesResolverLabel.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		state.view.Candidates = append(state.view.Candidates, DoHResolverCandidate{ID: id, Selected: chosen[id]})
	}
	sort.Slice(state.view.Candidates, func(i, j int) bool { return state.view.Candidates[i].ID < state.view.Candidates[j].ID })
	for _, id := range selected {
		if !seen[id] {
			state.view.PreservedSelected++
		}
	}
	return state, nil
}

func (s *Service) readDoHResolverState(ctx context.Context) (dohResolverState, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "dohConfig", "value": map[string]any{}})
	if err != nil {
		return dohResolverState{}, ErrDoHResolverUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return dohResolverState{}, ErrNotPaired
	}
	state, err := parseDoHResolverState(raw)
	state.generation = generation
	return state, err
}

func (s *Service) GetDoHResolvers(ctx context.Context) (DoHResolverView, error) {
	state, err := s.readDoHResolverState(ctx)
	return state.view, err
}

// UpdateDoHResolvers patches known catalog IDs only; unexposed selected strings
// remain internal and unchanged. No kill-switch/custom-server/feature policy is sent.
func (s *Service) UpdateDoHResolvers(ctx context.Context, patch DoHResolverPatch) (DoHResolverUpdate, error) {
	dohResolverMutation.Lock()
	defer dohResolverMutation.Unlock()
	result := DoHResolverUpdate{}
	if len(patch.Revision) != 64 || len(patch.Add) > 256 || len(patch.Remove) > 256 {
		return result, ErrDoHResolverInvalid
	}
	current, err := s.readDoHResolverState(ctx)
	if err != nil {
		return result, err
	}
	result.View = current.view
	before := current.view
	result.Before = &before
	if current.view.Revision != patch.Revision {
		return result, ErrDoHResolverConflict
	}
	allowed := map[string]bool{}
	for _, candidate := range current.view.Candidates {
		allowed[candidate.ID] = true
	}
	add, remove := map[string]bool{}, map[string]bool{}
	for _, id := range patch.Add {
		if !allowed[id] || add[id] {
			return result, ErrDoHResolverInvalid
		}
		add[id] = true
	}
	for _, id := range patch.Remove {
		if !allowed[id] || remove[id] || add[id] {
			return result, ErrDoHResolverInvalid
		}
		remove[id] = true
	}
	merged := []string{}
	chosen := map[string]bool{}
	for _, id := range current.selected {
		if !remove[id] {
			merged = append(merged, id)
			chosen[id] = true
		}
	}
	for _, id := range patch.Add {
		if !chosen[id] {
			merged = append(merged, id)
			chosen[id] = true
		}
	}
	if len(merged) == 0 {
		return result, ErrDoHResolverEmpty
	}
	if sameDoHServers(current.selected, merged) {
		return result, nil
	}
	// Pairing and the narrow set request are serialized together. The direct send
	// avoids helpers that re-lock s.mu, and never logs/returns raw transport errors.
	s.mu.Lock()
	generation := s.pairGeneration
	if generation != current.generation {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "dohConfig", "value": map[string]any{"servers": merged}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrDoHResolverUncertain
	}
	// An acknowledgement alone is not success. Read actual selection back once;
	// never automatically retry a write after transport or readback uncertainty.
	after, err := s.readDoHResolverState(ctx)
	s.mu.Lock()
	changed := generation != s.pairGeneration
	if err == nil && !changed && sameDoHServers(after.selected, merged) {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if err != nil || !sameDoHServers(after.selected, merged) {
		return result, ErrDoHResolverUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}

func sameDoHServers(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func DoHResolverHistory(view DoHResolverView) map[string]any {
	selected := []string{}
	for _, candidate := range view.Candidates {
		if candidate.Selected {
			selected = append(selected, candidate.ID)
		}
	}
	return map[string]any{"selected": selected, "preserved_entries": view.PreservedSelected}
}
func ValidDoHRevision(revision string) bool {
	return len(revision) == 64 && strings.IndexFunc(revision, func(r rune) bool { return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') }) < 0
}
