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
	ErrRegionsUnavailable      = errors.New("region rule configuration unavailable")
	ErrRegionInvalid           = errors.New("invalid supported region, scope or direction")
	ErrRegionConflict          = errors.New("region configuration changed or cannot be safely added; reload before applying")
	ErrRegionExists            = errors.New("a country block already exists for this scope, including paused rules; manage the existing rule separately")
	ErrRegionUncertain         = errors.New("region rule creation could not be confirmed; reload before any further action")
	regionCode                 = regexp.MustCompile(`^[A-Z]{2}$`)
	allowBlockCreationMutation sync.Mutex
)

type RegionScope struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Label   string `json:"label"`
	TagType string `json:"tag_type,omitempty"`
}
type ScopedControlRule struct {
	Rule          Rule          `json:"rule"`
	ScopeKnown    bool          `json:"scope_known"`
	SelectorKnown bool          `json:"selector_known"`
	Scopes        []RegionScope `json:"scopes"`
}
type RegionRule = ScopedControlRule
type RegionsView struct {
	Countries           []string      `json:"countries"`
	VocabularyAvailable bool          `json:"vocabulary_available"`
	Rules               []RegionRule  `json:"rules"`
	Scopes              []RegionScope `json:"scopes"`
	Revision            string        `json:"revision"`
	Writable            bool          `json:"writable"`
	RulesOmitted        int           `json:"rules_omitted,omitempty"`
	ScopesOmitted       int           `json:"scopes_omitted,omitempty"`
	MissingInventories  []string      `json:"missing_inventories,omitempty"`
}
type CreateRegionRequest struct {
	Country   string `json:"country"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Revision  string `json:"revision"`
}
type CreateRegionResult struct {
	Rule      *RegionRule `json:"rule,omitempty"`
	View      RegionsView `json:"view"`
	Attempted bool        `json:"-"`
}
type regionsState struct {
	view        RegionsView
	stableRules []json.RawMessage
	generation  uint64
	existingIDs map[string]bool
}

func regionTagPrefix(tagType string) string {
	switch tagType {
	case "group":
		return "tag:"
	case "user":
		return "userTag:"
	case "device":
		return "deviceTag:"
	case "ssid":
		return "ssidTag:"
	}
	return ""
}
func regionSelector(scope RegionScope) (key string, values []string) {
	switch scope.Kind {
	case "system":
		return "", nil
	case "device":
		return "scope", []string{scope.ID}
	case "network":
		return "tag", []string{"intf:" + scope.ID}
	case "tag":
		if prefix := regionTagPrefix(scope.TagType); prefix != "" {
			return "tag", []string{prefix + scope.ID}
		}
	}
	return "invalid", nil
}
func regionCanonical(raw json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	for _, key := range []string{"hitCount", "lastHitTs", "lastHitFlow", "activatedTime", "lastActivatedTime", "updatedTime"} {
		delete(fields, key)
	}
	value, _ := json.Marshal(fields)
	return value
}

// ScopeKnown reports resolved inventory metadata. SelectorKnown only reports
// recognizable configured selector syntax; neither proves effective enforcement.
func regionRuleScopes(fields map[string]json.RawMessage, inventory []RegionScope) ([]RegionScope, bool, bool) {
	out := []RegionScope{}
	namesKnown := true
	for _, key := range []string{"guids", "intfs"} {
		if raw, ok := fields[key]; ok && string(raw) != "null" && string(raw) != "[]" {
			return out, false, false
		}
	}
	if raw, ok := fields["parentRgId"]; ok && string(raw) != "null" && string(raw) != `""` {
		return out, false, false
	}
	for _, key := range []string{"scope", "tag"} {
		var ids []string
		if raw, ok := fields[key]; ok && string(raw) != "null" && json.Unmarshal(raw, &ids) != nil {
			return out, false, false
		}
		for _, id := range ids {
			var candidate RegionScope
			if key == "scope" {
				mac, err := ParseMAC(id)
				if err != nil {
					return out, false, false
				}
				candidate = RegionScope{Kind: "device", ID: mac, Label: mac}
			} else {
				recognized := false
				for _, meta := range []struct{ prefix, kind, tagType string }{{"intf:", "network", ""}, {"tag:", "tag", "group"}, {"userTag:", "tag", "user"}, {"deviceTag:", "tag", "device"}, {"ssidTag:", "tag", "ssid"}} {
					if suffix, ok := strings.CutPrefix(id, meta.prefix); ok && protectionScopeID.MatchString(suffix) {
						candidate = RegionScope{Kind: meta.kind, ID: suffix, Label: suffix, TagType: meta.tagType}
						recognized = true
						break
					}
				}
				if !recognized {
					return out, false, false
				}
			}
			found := false
			for _, scope := range inventory {
				field, values := regionSelector(scope)
				wanted := id
				if key == "scope" {
					wanted = candidate.ID
				}
				if field == key && len(values) == 1 && values[0] == wanted {
					candidate = scope
					found = true
					break
				}
			}
			if !found {
				namesKnown = false
			}
			out = append(out, candidate)
		}
	}
	if len(out) == 0 {
		out = append(out, RegionScope{Kind: "system", ID: "0.0.0.0", Label: "All devices (system rule)"})
	}
	return out, namesKnown, true
}
func parseRegions(data []byte) (regionsState, error) {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return regionsState{}, ErrRegionsUnavailable
	}
	var rows []json.RawMessage
	if raw, ok := root["policyRules"]; !ok || string(raw) == "null" || json.Unmarshal(raw, &rows) != nil {
		return regionsState{}, ErrRegionsUnavailable
	}
	scopes, err := parseProtectionScopes(data, "adblock")
	if err != nil {
		return regionsState{}, ErrRegionsUnavailable
	}
	state := regionsState{view: RegionsView{Countries: []string{}, Rules: []RegionRule{}, Scopes: []RegionScope{}, ScopesOmitted: scopes.view.Omitted, MissingInventories: scopes.view.MissingInventories}}
	for _, scope := range scopes.view.Scopes {
		candidate := RegionScope{Kind: scope.Kind, ID: scope.ID, Label: scope.Label, TagType: scope.TagType}
		if scope.Kind == "system" {
			candidate.Label = "All devices (system rule)"
		}
		if key, _ := regionSelector(candidate); key != "invalid" {
			state.view.Scopes = append(state.view.Scopes, candidate)
		}
	}
	seen := map[string]bool{}
	for _, raw := range rows {
		fields := protectionObject(raw)
		if protectionText(fields["type"]) != "country" {
			continue
		}
		state.stableRules = append(state.stableRules, regionCanonical(raw))
		if len(state.view.Rules) >= 512 {
			state.view.RulesOmitted++
			continue
		}
		var policy rawPolicyRule
		if json.Unmarshal(raw, &policy) != nil || !queueRuleID.MatchString(string(policy.PID)) || !regionCode.MatchString(strings.ToUpper(policy.Target)) {
			return state, ErrRegionsUnavailable
		}
		if seen[string(policy.PID)] {
			return state, ErrRegionsUnavailable
		}
		seen[string(policy.PID)] = true
		rule := normalizePolicyRule(policy, nil, nil)
		rule.Target = strings.ToUpper(rule.Target)
		if rule.CronTime != "" {
			rule.ScheduleTimezone = protectionText(root["timezone"])
		}
		selectors, known, selectorKnown := regionRuleScopes(fields, state.view.Scopes)
		labels := []string{}
		for _, scope := range selectors {
			labels = append(labels, scope.Label)
		}
		if known {
			rule.ScopeLabel = strings.Join(labels, ", ")
		} else {
			rule.ScopeLabel = "Scope not fully identified"
		}
		state.view.Rules = append(state.view.Rules, RegionRule{Rule: rule, Scopes: selectors, ScopeKnown: known, SelectorKnown: selectorKnown})
	}
	sort.Slice(state.view.Rules, func(i, j int) bool { return state.view.Rules[i].Rule.ID < state.view.Rules[j].Rule.ID })
	return state, nil
}
func parseRegionVocabulary(raw json.RawMessage) ([]string, bool) {
	data, err := unwrapCmdData(raw)
	if err != nil {
		return nil, false
	}
	var root struct {
		Supported []string `json:"supported"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields["supported"]) == 0 || string(fields["supported"]) == "null" || json.Unmarshal(data, &root) != nil || len(root.Supported) > 1024 {
		return nil, false
	}
	codes := []string{}
	seen := map[string]bool{}
	for _, value := range root.Supported {
		code := strings.ToUpper(strings.TrimSpace(value))
		if regionCode.MatchString(code) && !seen[code] {
			codes = append(codes, code)
			seen[code] = true
		}
	}
	sort.Strings(codes)
	return codes, true
}
func (s *Service) readRegions(ctx context.Context) (regionsState, error) {
	if !s.secretsReady() {
		return regionsState{}, ErrRegionsUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return regionsState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return regionsState{}, ErrRegionsUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return regionsState{}, ErrRegionsUnavailable
	}
	combined, inventory, inventoryErr := s.policyInventorySnapshot(ctx, generation, data)
	if inventoryErr != nil {
		return regionsState{}, inventoryErr
	}
	state, err := parseRegions(combined)
	state.existingIDs = inventory.IDs
	if err != nil {
		return state, err
	}
	vocabulary, getErr := s.sendGet(ctx, map[string]any{"item": "country:supported", "value": map[string]any{}})
	if getErr == nil {
		codes, available := parseRegionVocabulary(vocabulary)
		state.view.VocabularyAvailable = available
		if codes != nil {
			state.view.Countries = codes
		}
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return regionsState{}, ErrNotPaired
	}
	state.generation = generation
	state.view.Writable = state.view.VocabularyAvailable && len(state.view.Countries) > 0 && state.view.ScopesOmitted == 0 && state.view.RulesOmitted == 0
	// Sort canonical source rows so source list order and hit telemetry do not invalidate a draft.
	sort.Slice(state.stableRules, func(i, j int) bool { return bytes.Compare(state.stableRules[i], state.stableRules[j]) < 0 })
	identities := [][3]string{}
	for _, scope := range state.view.Scopes {
		identities = append(identities, [3]string{scope.Kind, scope.ID, scope.TagType})
	}
	canonical, _ := json.Marshal([]any{state.view.Countries, state.view.VocabularyAvailable, state.stableRules, identities, state.view.RulesOmitted, state.view.ScopesOmitted})
	sum := sha256.Sum256(canonical)
	state.view.Revision = hex.EncodeToString(sum[:])
	return state, nil
}
func (s *Service) GetRegions(ctx context.Context) (RegionsView, error) {
	state, err := s.readRegions(ctx)
	return state.view, err
}
func sameRegionScope(rule RegionRule, scope RegionScope) bool {
	return (rule.ScopeKnown || rule.SelectorKnown) && len(rule.Scopes) == 1 && rule.Scopes[0].Kind == scope.Kind && rule.Scopes[0].ID == scope.ID
}
func (s *Service) CreateRegionRule(ctx context.Context, request CreateRegionRequest) (CreateRegionResult, error) {
	allowBlockCreationMutation.Lock()
	defer allowBlockCreationMutation.Unlock()
	result := CreateRegionResult{}
	if !regionCode.MatchString(request.Country) || !validProtectionScope(request.Kind, request.ID) || !ValidDoHRevision(request.Revision) || (request.Direction != "inbound" && request.Direction != "outbound" && request.Direction != "bidirection") {
		return result, ErrRegionInvalid
	}
	state, err := s.readRegions(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	if !state.view.Writable || request.Revision != state.view.Revision {
		return result, ErrRegionConflict
	}
	supported := false
	for _, country := range state.view.Countries {
		if country == request.Country {
			supported = true
		}
	}
	var scope *RegionScope
	for _, entry := range state.view.Scopes {
		if entry.Kind == request.Kind && entry.ID == request.ID {
			copy := entry
			scope = &copy
			break
		}
	}
	if !supported || scope == nil {
		return result, ErrRegionInvalid
	}
	for _, rule := range state.view.Rules {
		if rule.Rule.Action == "block" && rule.Rule.Target == request.Country {
			if sameRegionScope(rule, *scope) || !(rule.ScopeKnown || rule.SelectorKnown) {
				return result, ErrRegionExists
			}
		}
	}
	value := map[string]any{"action": "block", "type": "country", "target": request.Country, "direction": request.Direction}
	if key, values := regionSelector(*scope); key != "" {
		value[key] = values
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
		return result, ErrRegionUncertain
	}
	created, parseErr := parsePolicyCmdRule(reply)
	if parseErr != nil || !queueRuleID.MatchString(created.ID) || state.existingIDs[created.ID] {
		return result, ErrRegionUncertain
	}
	for _, existing := range state.view.Rules {
		if existing.Rule.ID == created.ID {
			return result, ErrRegionUncertain
		}
	}
	after, readErr := s.readRegions(ctx)
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return result, ErrRegionUncertain
	}
	if readErr != nil {
		return result, ErrRegionUncertain
	}
	for _, rule := range after.view.Rules {
		if rule.ScopeKnown && rule.Rule.ID == created.ID && rule.Rule.Action == "block" && rule.Rule.Type == "country" && rule.Rule.Target == request.Country && rule.Rule.Direction == request.Direction && !rule.Rule.Disabled && !rule.Rule.ReadOnly && rule.Rule.CronTime == "" && rule.Rule.DurationSeconds == nil && rule.Rule.ExpireSeconds == nil && sameRegionScope(rule, *scope) {
			s.mu.Lock()
			if state.generation != s.pairGeneration {
				s.mu.Unlock()
				return result, ErrRegionUncertain
			}
			s.obsCache.Clear()
			s.rules.Clear()
			s.clearPersistedRulesCache()
			s.mu.Unlock()
			result.Rule = &rule
			result.View = after.view
			return result, nil
		}
	}
	return result, ErrRegionUncertain
}
