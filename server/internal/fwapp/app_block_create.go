package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
)

var (
	ErrAppBlockUnavailable = errors.New("app block inventory unavailable")
	ErrAppBlockInvalid     = errors.New("invalid reported ACL app, scope or direction")
	ErrAppBlockConflict    = errors.New("app capability, scope or policy inventory changed; reload before creating")
	ErrAppBlockExists      = errors.New("a matching app block exists, including paused or managed rules; inspect it separately")
	ErrAppBlockUncertain   = errors.New("app block creation could not be confirmed; reload and inspect rules before further action")
)

type AppBlockCreationView struct {
	Apps                []string      `json:"apps"`
	Scopes              []RegionScope `json:"scopes"`
	Revision            string        `json:"revision"`
	Writable            bool          `json:"writable"`
	CapabilityAvailable bool          `json:"capability_available"`
	MatchUnknown        bool          `json:"match_unknown"`
	ScopesOmitted       int           `json:"scopes_omitted,omitempty"`
	MissingInventories  []string      `json:"missing_inventories,omitempty"`
}
type AppBlockCreateRequest struct {
	App       string `json:"app"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Revision  string `json:"revision"`
}
type AppBlockCreateResult struct {
	Rule      *ScopedControlRule   `json:"rule,omitempty"`
	View      AppBlockCreationView `json:"view"`
	Attempted bool                 `json:"-"`
}
type appBlockState struct {
	view       AppBlockCreationView
	rows       []json.RawMessage
	ids        map[string]bool
	generation uint64
}

func appBlockTargets(fields map[string]json.RawMessage) ([]string, bool) {
	var target string
	if json.Unmarshal(fields["target"], &target) != nil || target == "" {
		return nil, false
	}
	targets := []string{target}
	if raw, exists := fields["targets"]; exists && string(raw) != "null" {
		var list []string
		if json.Unmarshal(raw, &list) != nil || len(list) > 1024 {
			return nil, false
		}
		for _, value := range list {
			if value == "" {
				return nil, false
			}
			targets = append(targets, value)
		}
	}
	return targets, true
}
func (s *Service) readAppBlockCreation(ctx context.Context) (appBlockState, error) {
	state := appBlockState{view: AppBlockCreationView{Apps: []string{}, Scopes: []RegionScope{}}}
	if !s.secretsReady() {
		return state, ErrAppBlockUnavailable
	}
	s.mu.Lock()
	state.generation = s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return state, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return state, ErrAppBlockUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return state, ErrAppBlockUnavailable
	}
	combined, inventory, err := s.policyInventorySnapshot(ctx, state.generation, data)
	if err != nil {
		return state, err
	}
	root := protectionObject(combined)
	caps := parseCategoryAppCapabilities(root["appConfs"])
	state.view.CapabilityAvailable = caps != nil && caps.Omitted == 0 && caps.Invalid == 0
	if caps != nil {
		for _, app := range caps.Apps {
			// The special internet target is handled as a MAC rule by the source.
			if app.ID != "internet" && app.ACL != nil && *app.ACL {
				state.view.Apps = append(state.view.Apps, app.ID)
			}
		}
	}
	scopes, err := parseProtectionScopes(combined, "adblock")
	if err != nil {
		return state, ErrAppBlockUnavailable
	}
	state.view.ScopesOmitted = scopes.view.Omitted
	state.view.MissingInventories = scopes.view.MissingInventories
	for _, scope := range scopes.view.Scopes {
		candidate := RegionScope{Kind: scope.Kind, ID: scope.ID, Label: scope.Label, TagType: scope.TagType}
		if key, _ := regionSelector(candidate); key != "invalid" {
			state.view.Scopes = append(state.view.Scopes, candidate)
		}
	}
	state.rows, state.ids = inventory.Rows, inventory.IDs
	canonical := []json.RawMessage{}
	for _, row := range state.rows {
		canonical = append(canonical, regionCanonical(row))
		fields := protectionObject(row)
		if protectionText(fields["type"]) == "category" && (protectionText(fields["action"]) == "block" || protectionText(fields["action"]) == "") {
			if _, known := appBlockTargets(fields); !known {
				state.view.MatchUnknown = true
			}
		}
	}
	sort.Slice(canonical, func(i, j int) bool { return bytes.Compare(canonical[i], canonical[j]) < 0 })
	encoded, _ := json.Marshal([]any{caps, canonical, state.view.Scopes, state.view.ScopesOmitted, state.view.MissingInventories})
	sum := sha256.Sum256(encoded)
	state.view.Revision = hex.EncodeToString(sum[:])
	state.view.Writable = state.view.CapabilityAvailable && len(state.view.Apps) > 0 && len(state.view.Scopes) > 0 && state.view.ScopesOmitted == 0 && !state.view.MatchUnknown
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return appBlockState{}, ErrNotPaired
	}
	return state, nil
}
func (s *Service) GetAppBlockCreation(ctx context.Context) (AppBlockCreationView, error) {
	state, err := s.readAppBlockCreation(ctx)
	return state.view, err
}
func appBlockSupported(view AppBlockCreationView, app string) bool {
	for _, id := range view.Apps {
		if id == app {
			return true
		}
	}
	return false
}
func (s *Service) CreateAppBlock(ctx context.Context, request AppBlockCreateRequest) (AppBlockCreateResult, error) {
	allowBlockCreationMutation.Lock()
	defer allowBlockCreationMutation.Unlock()
	result := AppBlockCreateResult{}
	if !categoryAppID.MatchString(request.App) || request.App == "internet" || !validProtectionScope(request.Kind, request.ID) || !ValidDoHRevision(request.Revision) || (request.Direction != "outbound" && request.Direction != "bidirection") {
		return result, ErrAppBlockInvalid
	}
	state, err := s.readAppBlockCreation(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	if !state.view.Writable || state.view.Revision != request.Revision {
		return result, ErrAppBlockConflict
	}
	if !appBlockSupported(state.view, request.App) {
		return result, ErrAppBlockInvalid
	}
	var scope *RegionScope
	for _, entry := range state.view.Scopes {
		if entry.Kind == request.Kind && entry.ID == request.ID {
			if scope != nil {
				return result, ErrAppBlockInvalid
			}
			value := entry
			scope = &value
		}
	}
	if scope == nil {
		return result, ErrAppBlockInvalid
	}
	target := "TLX-fw-" + request.App
	for _, row := range state.rows {
		fields := protectionObject(row)
		if protectionText(fields["type"]) != "category" || (protectionText(fields["action"]) != "block" && protectionText(fields["action"]) != "") {
			continue
		}
		targets, known := appBlockTargets(fields)
		if !known {
			return result, ErrAppBlockConflict
		}
		matches := false
		for _, value := range targets {
			matches = matches || value == target
		}
		if !matches {
			continue
		}
		selectors, _, known := regionRuleScopes(fields, state.view.Scopes)
		if !known {
			return result, ErrAppBlockExists
		}
		for _, candidate := range selectors {
			if candidate.Kind == scope.Kind && candidate.ID == scope.ID {
				return result, ErrAppBlockExists
			}
		}
	}
	value := map[string]any{"action": "block", "type": "category", "target": target, "direction": request.Direction}
	if key, selectors := regionSelector(*scope); key != "" {
		value[key] = selectors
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
	result.Attempted = true
	reply, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{"item": "policy:create", "value": value}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrAppBlockUncertain
	}
	created, parseErr := parsePolicyCmdRule(reply)
	if parseErr != nil || !queueRuleID.MatchString(created.ID) || state.ids[created.ID] {
		return result, ErrAppBlockUncertain
	}
	after, readErr := s.readAppBlockCreation(ctx)
	if readErr != nil || after.generation != state.generation || !after.view.CapabilityAvailable || !appBlockSupported(after.view, request.App) {
		return result, ErrAppBlockUncertain
	}
	for _, raw := range after.rows {
		fields := protectionObject(raw)
		var policy rawPolicyRule
		if json.Unmarshal(raw, &policy) != nil || string(policy.PID) != created.ID {
			continue
		}
		rule := normalizePolicyRule(policy, nil, nil)
		selectors, namesKnown, selectorKnown := regionRuleScopes(fields, after.view.Scopes)
		targets, known := appBlockTargets(fields)
		for _, extra := range []string{"localPort", "remotePort", "protocol", "expire", "cronTime", "duration", "parentRgId", "wanUUID", "routeType", "useBf", "dnsmasq_only"} {
			if v, exists := fields[extra]; exists && string(v) != "null" && string(v) != `""` && string(v) != "false" && string(v) != "0" {
				known = false
			}
		}
		row := ScopedControlRule{Rule: rule, Scopes: selectors, ScopeKnown: namesKnown, SelectorKnown: selectorKnown}
		if !known || len(targets) != 1 || rule.Action != "block" || rule.Type != "category" || rule.Target != target || rule.Direction != request.Direction || rule.Disabled || rule.ReadOnly || !namesKnown || !sameRegionScope(row, *scope) {
			return result, ErrAppBlockUncertain
		}
		s.mu.Lock()
		if state.generation != s.pairGeneration {
			s.mu.Unlock()
			return result, ErrAppBlockUncertain
		}
		s.rules.Clear()
		s.clearPersistedRulesCache()
		s.obsCache.Clear()
		s.mu.Unlock()
		result.Rule = &row
		result.View = after.view
		return result, nil
	}
	return result, ErrAppBlockUncertain
}
