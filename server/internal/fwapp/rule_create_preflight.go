package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

var (
	ErrRuleCreateExists      = errors.New("a matching rule already exists, including paused rules; manage that rule separately")
	ErrRuleCreateScope       = errors.New("rule scope is no longer reported or cannot be identified; reload before creating")
	ErrRuleCreateUnavailable = errors.New("fresh rule inventory unavailable; no creation was attempted")
	ErrRuleCreateUncertain   = errors.New("rule creation could not be confirmed; reload and inspect rules before further action")
)

type ruleCreatePreflight struct {
	generation  uint64
	existingIDs map[string]bool
}

func ruleScopeArray(raw json.RawMessage, macs bool) ([]string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return []string{}, true
	}
	var ids []string
	if json.Unmarshal(raw, &ids) != nil {
		return nil, false
	}
	for i, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, false
		}
		if macs {
			parsed, err := ParseMAC(id)
			if err != nil {
				return nil, false
			}
			ids[i] = parsed
		}
	}
	sort.Strings(ids)
	return ids, true
}
func sameRuleScope(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	left := append([]string{}, a...)
	right := append([]string{}, b...)
	sort.Strings(left)
	sort.Strings(right)
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
func (s *Service) preflightRuleCreate(ctx context.Context, req CreateRuleRequest, apply createApply) (ruleCreatePreflight, error) {
	state := ruleCreatePreflight{existingIDs: map[string]bool{}}
	if !s.secretsReady() {
		return state, ErrRuleCreateUnavailable
	}
	s.mu.Lock()
	state.generation = s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return state, ErrNotPaired
	}
	raw, err := s.sendGet(ctx, map[string]any{"item": "policies", "value": map[string]any{"includingDisabled": true, "limit": 4096, "offset": 0}})
	if err != nil {
		return state, ErrRuleCreateUnavailable
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return state, ErrRuleCreateUnavailable
	}
	var result struct {
		Policies []json.RawMessage `json:"policies"`
		Number   *int              `json:"number"`
	}
	if json.Unmarshal(data, &result) != nil || result.Policies == nil || result.Number == nil || *result.Number < 0 || *result.Number > 4096 || len(result.Policies) != *result.Number {
		return state, ErrRuleCreateUnavailable
	}
	rows := result.Policies
	// Explicit MAC selectors remain supported even before a device is observed.
	// A group selector, however, must still exist: unresolved tags can otherwise
	// lose their intended scope in the source's enforcement path.
	if len(apply.Tag) > 0 {
		var rawInit json.RawMessage
		if fetch != nil {
			rawInit, err = fetch(ctx, creds)
		} else {
			rawInit, err = lan.FetchInit(ctx, creds)
		}
		if err != nil {
			return state, ErrRuleCreateUnavailable
		}
		initData, unwrapErr := unwrapInitData(rawInit)
		if unwrapErr != nil {
			return state, ErrRuleCreateUnavailable
		}
		inventory, parseErr := parseProtectionScopes(initData, "adblock")
		if parseErr != nil || inventory.view.Omitted != 0 {
			return state, ErrRuleCreateUnavailable
		}
		tags := map[string]bool{}
		for _, scope := range inventory.view.Scopes {
			if key, values := regionSelector(RegionScope{Kind: scope.Kind, ID: scope.ID, TagType: scope.TagType}); key == "tag" && len(values) == 1 {
				tags[values[0]] = true
			}
		}
		for _, tag := range apply.Tag {
			if !tags[tag] {
				return state, ErrRuleCreateScope
			}
		}
	}
	for _, raw := range rows {
		fields := protectionObject(raw)
		id := protectionText(fields["pid"])
		if id == "" {
			var number json.Number
			if json.Unmarshal(fields["pid"], &number) == nil {
				id = number.String()
			}
		}
		if !queueRuleID.MatchString(id) || state.existingIDs[id] {
			return state, ErrRuleCreateUnavailable
		}
		state.existingIDs[id] = true
		action := protectionText(fields["action"])
		if action == "" {
			action = "block"
		}
		typ := protectionText(fields["type"])
		if action != strings.ToLower(strings.TrimSpace(req.Action)) || typ != apply.Type {
			continue
		}
		target, err := normalizeCreateTarget(typ, protectionText(fields["target"]))
		if err != nil || target != apply.Target {
			continue
		}
		direction := protectionText(fields["direction"])
		if direction == "" {
			direction = "bidirection"
		}
		if direction != apply.Direction {
			continue
		}
		// A new legacy request carries no recurrence or expiry. Source equality
		// compares those fields, so those existing configurations are distinct and
		// must remain creatable as separate rules rather than being overblocked.
		distinctSchedule := false
		for _, key := range []string{"cronTime", "expire"} {
			value, exists := fields[key]
			if exists && string(value) != "null" && string(value) != `""` {
				distinctSchedule = true
			}
		}
		if distinctSchedule {
			continue
		}
		// Source equality ignores notes, disabled state and MAC-target scope. An
		// unidentified matching selector is rejected conservatively, never global.
		for _, key := range []string{"guids", "intfs", "parentRgId"} {
			v, exists := fields[key]
			if exists && string(v) != "null" && string(v) != "[]" && string(v) != `""` {
				return state, ErrRuleCreateExists
			}
		}
		scope, knownScope := ruleScopeArray(fields["scope"], true)
		tag, knownTag := ruleScopeArray(fields["tag"], false)
		if !knownScope || !knownTag {
			return state, ErrRuleCreateExists
		}
		if typ == "mac" {
			scope = []string{}
		}
		desired := apply.Scope
		if typ == "mac" {
			desired = nil
		}
		if sameRuleScope(scope, desired) && sameRuleScope(tag, apply.Tag) {
			return state, ErrRuleCreateExists
		}
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return state, ErrNotPaired
	}
	return state, nil
}
