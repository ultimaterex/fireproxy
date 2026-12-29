package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	ErrProtectionScopesUnavailable = errors.New("protection scope policies unavailable")
	ErrProtectionScopeInvalid      = errors.New("invalid protection scope or setting")
	ErrProtectionScopeConflict     = errors.New("scope policy changed or is unavailable; reload before applying")
	ErrProtectionScopeUncertain    = errors.New("scope policy update could not be confirmed; reload before retrying")
	protectionScopeMutation        sync.Mutex
	protectionScopeID              = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

type ProtectionScope struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	TagType  string `json:"tag_type,omitempty"`
	State    string `json:"state"`
	Revision string `json:"revision"`
	Writable bool   `json:"writable"`
}
type ProtectionScopesView struct {
	Service            string            `json:"service"`
	RuntimeEnabled     *bool             `json:"runtime_enabled,omitempty"`
	Scopes             []ProtectionScope `json:"scopes"`
	Omitted            int               `json:"omitted,omitempty"`
	MissingInventories []string          `json:"missing_inventories,omitempty"`
}
type ProtectionScopePatch struct {
	Service  string `json:"service"`
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision string `json:"revision"`
	State    string `json:"state"`
}
type ProtectionScopeUpdate struct {
	Scope   ProtectionScope  `json:"scope"`
	Changed bool             `json:"changed"`
	Before  *ProtectionScope `json:"-"`
}
type scopedProtectionState struct {
	view       ProtectionScopesView
	values     map[string]any
	present    map[string]bool
	generation uint64
}

func protectionServiceField(service string) string {
	switch service {
	case "adblock":
		return "adblock"
	case "safe_search":
		return "safeSearch"
	}
	return ""
}
func validProtectionScope(kind, id string) bool {
	switch kind {
	case "system":
		return id == "0.0.0.0"
	case "device":
		mac, err := ParseMAC(id)
		return err == nil && mac == id
	case "tag", "network":
		return protectionScopeID.MatchString(id)
	}
	return false
}
func protectionScopeKey(kind, id string) string { return kind + "/" + id }
func protectionScopeTarget(kind, id string) string {
	if kind == "network" || kind == "tag" {
		return kind + ":" + id
	}
	return id
}
func scopePolicyState(service, kind string, value any, present bool) (string, bool) {
	if !present {
		return "unset", true
	}
	if service == "safe_search" {
		if value == nil {
			return "unknown", true
		}
		config, ok := value.(map[string]any)
		if !ok {
			return "unknown", false
		}
		var have bool
		value, have = config["state"]
		if !have {
			return "unset", true
		}
	}
	if value == nil {
		if kind == "system" {
			return "off", true
		}
		return "exclude", true
	}
	if enabled, ok := value.(bool); ok {
		if enabled {
			return "on", true
		}
		if kind == "system" {
			return "off", true
		}
		return "inherit", true
	}
	return "unknown", service == "safe_search"
}
func parseProtectionScopes(data []byte, service string) (scopedProtectionState, error) {
	field := protectionServiceField(service)
	if field == "" {
		return scopedProtectionState{}, ErrProtectionScopeInvalid
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return scopedProtectionState{}, ErrProtectionScopesUnavailable
	}
	state := scopedProtectionState{view: ProtectionScopesView{Service: service, Scopes: []ProtectionScope{}}, values: map[string]any{}, present: map[string]bool{}}
	if posture := parseProtectionInit(data); posture != nil {
		for _, control := range posture.Controls {
			if control.ID == service {
				state.view.RuntimeEnabled = control.RuntimeEnabled
			}
		}
	}
	add := func(kind, id, label, tagType string, raw json.RawMessage) error {
		if !validProtectionScope(kind, id) {
			return nil
		}
		key := protectionScopeKey(kind, id)
		if _, exists := state.present[key]; exists {
			return ErrProtectionScopesUnavailable
		}
		var policy map[string]any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		available := decoder.Decode(&policy) == nil && policy != nil
		value, present := policy[field]
		mode, writable := scopePolicyState(service, kind, value, present)
		if !available {
			mode, writable = "unknown", false
		}
		canonical, _ := json.Marshal([]any{service, kind, id, available, present, value})
		sum := sha256.Sum256(canonical)
		label = boundedEventText(strings.TrimSpace(label))
		if label == "" {
			label = id
		}
		state.view.Scopes = append(state.view.Scopes, ProtectionScope{Kind: kind, ID: id, Label: label, TagType: tagType, State: mode, Writable: writable, Revision: hex.EncodeToString(sum[:])})
		state.values[key], state.present[key] = value, present
		return nil
	}
	if err := add("system", "0.0.0.0", "System default", "", root["policy"]); err != nil {
		return state, err
	}
	var hosts []struct {
		MAC    string          `json:"mac"`
		Name   string          `json:"name"`
		BName  string          `json:"bname"`
		Policy json.RawMessage `json:"policy"`
	}
	if raw, exists := root["hosts"]; !exists || string(raw) == "null" || json.Unmarshal(raw, &hosts) != nil {
		state.view.MissingInventories = append(state.view.MissingInventories, "devices")
	} else {
		for _, host := range hosts {
			mac, err := ParseMAC(host.MAC)
			if err != nil {
				continue
			}
			label := host.Name
			if strings.TrimSpace(label) == "" {
				label = host.BName
			}
			if err := add("device", mac, label, "", host.Policy); err != nil {
				return state, err
			}
		}
	}
	for _, meta := range []struct{ key, kind, label string }{{"tags", "tag", "group"}, {"userTags", "tag", "user"}, {"deviceTags", "tag", "device"}, {"ssidTags", "tag", "ssid"}, {"networkProfiles", "network", ""}} {
		var entries map[string]struct {
			Name   string          `json:"name"`
			Intf   string          `json:"intf"`
			Policy json.RawMessage `json:"policy"`
		}
		raw, exists := root[meta.key]
		if !exists || string(raw) == "null" || json.Unmarshal(raw, &entries) != nil {
			state.view.MissingInventories = append(state.view.MissingInventories, meta.key)
			continue
		}
		for id, entry := range entries {
			label := entry.Name
			if strings.TrimSpace(label) == "" {
				label = entry.Intf
			}
			if err := add(meta.kind, id, label, meta.label, entry.Policy); err != nil {
				return state, err
			}
		}
	}
	sort.Slice(state.view.Scopes, func(i, j int) bool {
		a, b := state.view.Scopes[i], state.view.Scopes[j]
		if a.Kind == "system" {
			return b.Kind != "system"
		}
		if b.Kind == "system" {
			return false
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.ID < b.ID
	})
	if len(state.view.Scopes) > 2048 {
		state.view.Omitted = len(state.view.Scopes) - 2048
		state.view.Scopes = state.view.Scopes[:2048]
	}
	return state, nil
}
func (s *Service) readProtectionScopes(ctx context.Context, service string) (scopedProtectionState, error) {
	if protectionServiceField(service) == "" {
		return scopedProtectionState{}, ErrProtectionScopeInvalid
	}
	if !s.secretsReady() {
		return scopedProtectionState{}, ErrProtectionScopesUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return scopedProtectionState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return scopedProtectionState{}, ErrProtectionScopesUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return scopedProtectionState{}, ErrNotPaired
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return scopedProtectionState{}, ErrProtectionScopesUnavailable
	}
	state, err := parseProtectionScopes(data, service)
	state.generation = generation
	return state, err
}
func (s *Service) GetProtectionScopes(ctx context.Context, service string) (ProtectionScopesView, error) {
	state, err := s.readProtectionScopes(ctx, service)
	return state.view, err
}
func (s *Service) UpdateProtectionScope(ctx context.Context, patch ProtectionScopePatch) (ProtectionScopeUpdate, error) {
	protectionScopeMutation.Lock()
	defer protectionScopeMutation.Unlock()
	result := ProtectionScopeUpdate{}
	if protectionServiceField(patch.Service) == "" || !validProtectionScope(patch.Kind, patch.ID) || !ValidDoHRevision(patch.Revision) {
		return result, ErrProtectionScopeInvalid
	}
	if patch.Kind == "system" {
		if patch.State != "on" && patch.State != "off" {
			return result, ErrProtectionScopeInvalid
		}
	} else if patch.State != "on" && patch.State != "inherit" && patch.State != "exclude" {
		return result, ErrProtectionScopeInvalid
	}
	state, err := s.readProtectionScopes(ctx, patch.Service)
	if err != nil {
		return result, err
	}
	var before *ProtectionScope
	for _, scope := range state.view.Scopes {
		if scope.Kind == patch.Kind && scope.ID == patch.ID {
			copy := scope
			before = &copy
			break
		}
	}
	if before == nil || !before.Writable || before.Revision != patch.Revision {
		return result, ErrProtectionScopeConflict
	}
	result.Before = before
	result.Scope = *before
	key := protectionScopeKey(patch.Kind, patch.ID)
	var setting any = patch.State == "on"
	if patch.State == "exclude" {
		setting = nil
	}
	var merged any = setting
	if patch.Service == "safe_search" {
		config, _ := state.values[key].(map[string]any)
		if config == nil {
			config = map[string]any{}
		}
		config["state"] = setting
		merged = config
	}
	// Compare the exposed state first to avoid rewriting a semantically identical
	// system null/off representation or an already configured scoped override.
	if before.State == patch.State {
		return result, nil
	}
	expected, _ := json.Marshal(merged)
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
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "policy", "value": map[string]any{protectionServiceField(patch.Service): merged}}, protectionScopeTarget(patch.Kind, patch.ID))
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrProtectionScopeUncertain
	}
	after, readErr := s.readProtectionScopes(ctx, patch.Service)
	actual, _ := json.Marshal(after.values[key])
	var confirmedScope *ProtectionScope
	for _, scope := range after.view.Scopes {
		if scope.Kind == patch.Kind && scope.ID == patch.ID {
			copy := scope
			confirmedScope = &copy
			break
		}
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	confirmed := readErr == nil && !changed && confirmedScope != nil && after.present[key] && bytes.Equal(expected, actual)
	if confirmed {
		s.obsCache.Clear()
		s.rules.Clear()
		s.clearPersistedRulesCache()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if !confirmed {
		return result, ErrProtectionScopeUncertain
	}
	result.Scope = *confirmedScope
	result.Changed = true
	return result, nil
}
