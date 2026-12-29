package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net"
	"sort"
	"strings"
)

var (
	ErrQueueCreateUnavailable = errors.New("queue creation inventory unavailable")
	ErrQueueCreateInvalid     = errors.New("invalid queue match, scope or shaping configuration")
	ErrQueueCreateConflict    = errors.New("queue inventory changed or is incomplete; reload before creating")
	ErrQueueCreateExists      = errors.New("a matching queue rule already exists, including paused rules; manage it separately")
	ErrQueueCreateUncertain   = errors.New("queue creation could not be confirmed; reload and inspect rules before further action")
)

type QueueCreationView struct {
	MatchType           string              `json:"match_type,omitempty"`
	Countries           []string            `json:"countries,omitempty"`
	CountryVocabulary   bool                `json:"country_vocabulary,omitempty"`
	CountryMatchUnknown bool                `json:"country_match_unknown,omitempty"`
	Rules               []ScopedControlRule `json:"rules"`
	Scopes              []RegionScope       `json:"scopes"`
	Revision            string              `json:"revision"`
	Writable            bool                `json:"writable"`
	RulesOmitted        int                 `json:"rules_omitted,omitempty"`
	ScopesOmitted       int                 `json:"scopes_omitted,omitempty"`
	MissingInventories  []string            `json:"missing_inventories,omitempty"`
}
type QueueCreateRequest struct {
	Revision         string  `json:"revision"`
	Type             string  `json:"type"`
	Target           string  `json:"target"`
	Kind             string  `json:"kind"`
	ID               string  `json:"id"`
	TrafficDirection string  `json:"traffic_direction"`
	Priority         int     `json:"priority"`
	RateLimitMbps    float64 `json:"rate_limit_mbps"`
	Discipline       string  `json:"discipline"`
}
type QueueCreateResult struct {
	Rule      *ScopedControlRule `json:"rule,omitempty"`
	View      QueueCreationView  `json:"view"`
	Attempted bool               `json:"-"`
}
type queueCreationState struct {
	view        QueueCreationView
	generation  uint64
	existingIDs map[string]bool
}

func queueCreateTarget(typ, target string) (string, bool) {
	if typ == "country" {
		code := strings.ToUpper(strings.TrimSpace(target))
		return code, regionCode.MatchString(code)
	}
	if typ == "dns" {
		domain, ok := dnsDomain(target)
		// Domain matching, not wildcard syntax or literal IP matching.
		return domain, ok && !strings.HasPrefix(domain, "*.") && net.ParseIP(domain) == nil
	}
	if typ == "ip" {
		if ip := net.ParseIP(target); ip != nil {
			return ip.String(), true
		}
		if _, network, err := net.ParseCIDR(target); err == nil {
			return network.String(), true
		}
	}
	return "", false
}
func parseQueueCreation(data []byte) (QueueCreationView, error) {
	view := QueueCreationView{Rules: []ScopedControlRule{}, Scopes: []RegionScope{}}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return view, ErrQueueCreateUnavailable
	}
	var rows []json.RawMessage
	if raw, exists := root["policyRules"]; !exists || string(raw) == "null" || json.Unmarshal(raw, &rows) != nil {
		return view, ErrQueueCreateUnavailable
	}
	inventory, err := parseProtectionScopes(data, "adblock")
	if err != nil {
		return view, ErrQueueCreateUnavailable
	}
	view.ScopesOmitted, view.MissingInventories = inventory.view.Omitted, inventory.view.MissingInventories
	identities := [][3]string{}
	for _, entry := range inventory.view.Scopes {
		scope := RegionScope{Kind: entry.Kind, ID: entry.ID, Label: entry.Label, TagType: entry.TagType}
		if scope.Kind == "system" {
			scope.Label = "All devices (system rule)"
		}
		if key, _ := regionSelector(scope); key == "invalid" {
			continue
		}
		view.Scopes = append(view.Scopes, scope)
		identities = append(identities, [3]string{scope.Kind, scope.ID, scope.TagType})
	}
	stable := []json.RawMessage{}
	seen := map[string]bool{}
	for _, raw := range rows {
		fields := protectionObject(raw)
		if protectionText(fields["action"]) != "qos" {
			continue
		}
		stable = append(stable, regionCanonical(raw))
		if protectionText(fields["type"]) == "country" {
			// Multi-target and negated country policies can overlap a different
			// primary target. Do not turn the normalized row into a safe match.
			for _, key := range []string{"targets", "remoteNegate"} {
				if raw, exists := fields[key]; exists && string(raw) != "null" && string(raw) != "[]" && string(raw) != "false" && string(raw) != "0" {
					view.CountryMatchUnknown = true
				}
			}
		}
		if len(view.Rules) >= 512 {
			view.RulesOmitted++
			continue
		}
		var policy rawPolicyRule
		if json.Unmarshal(raw, &policy) != nil || !queueRuleID.MatchString(string(policy.PID)) || seen[string(policy.PID)] {
			return view, ErrQueueCreateUnavailable
		}
		seen[string(policy.PID)] = true
		rule := normalizePolicyRule(policy, nil, nil)
		if rule.CronTime != "" {
			rule.ScheduleTimezone = protectionText(root["timezone"])
		}
		scopes, known, selectorKnown := regionRuleScopes(fields, view.Scopes)
		labels := []string{}
		for _, scope := range scopes {
			labels = append(labels, scope.Label)
		}
		rule.ScopeLabel = "Scope not fully identified"
		if known {
			rule.ScopeLabel = strings.Join(labels, ", ")
		}
		view.Rules = append(view.Rules, ScopedControlRule{Rule: rule, Scopes: scopes, ScopeKnown: known, SelectorKnown: selectorKnown})
	}
	sort.Slice(view.Rules, func(i, j int) bool { return view.Rules[i].Rule.ID < view.Rules[j].Rule.ID })
	sort.Slice(stable, func(i, j int) bool { return bytes.Compare(stable[i], stable[j]) < 0 })
	canonical, _ := json.Marshal([]any{stable, identities, view.RulesOmitted, view.ScopesOmitted})
	sum := sha256.Sum256(canonical)
	view.Revision = hex.EncodeToString(sum[:])
	view.Writable = view.RulesOmitted == 0 && view.ScopesOmitted == 0 && len(view.Scopes) > 0 && len(view.Rules) < 512
	return view, nil
}
func (s *Service) readQueueCreation(ctx context.Context) (queueCreationState, error) {
	if !s.secretsReady() {
		return queueCreationState{}, ErrQueueCreateUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return queueCreationState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return queueCreationState{}, ErrQueueCreateUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return queueCreationState{}, ErrQueueCreateUnavailable
	}
	combined, inventory, inventoryErr := s.policyInventorySnapshot(ctx, generation, data)
	if inventoryErr != nil {
		return queueCreationState{}, inventoryErr
	}
	view, err := parseQueueCreation(combined)
	existingIDs := inventory.IDs
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return queueCreationState{}, ErrNotPaired
	}
	return queueCreationState{view: view, generation: generation, existingIDs: existingIDs}, err
}
func (s *Service) GetQueueCreation(ctx context.Context) (QueueCreationView, error) {
	state, err := s.readQueueCreation(ctx)
	return state.view, err
}

// Country creation uses a separate fresh vocabulary-bound revision. Existing
// DNS/IP creation remains usable when country discovery is unavailable.
func (s *Service) readQueueCountryCreation(ctx context.Context) (queueCreationState, error) {
	state, err := s.readQueueCreation(ctx)
	if err != nil {
		return state, err
	}
	state.view.Countries = []string{}
	state.view.MatchType = "country"
	raw, getErr := s.sendGet(ctx, map[string]any{"item": "country:supported", "value": map[string]any{}})
	if getErr == nil {
		codes, available := parseRegionVocabulary(raw)
		state.view.CountryVocabulary = available
		if codes != nil {
			state.view.Countries = codes
		}
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return queueCreationState{}, ErrNotPaired
	}
	state.view.Writable = state.view.Writable && state.view.CountryVocabulary && len(state.view.Countries) > 0 && !state.view.CountryMatchUnknown
	canonical, _ := json.Marshal([]any{"country", state.view.Revision, state.view.Countries, state.view.CountryVocabulary})
	sum := sha256.Sum256(canonical)
	state.view.Revision = hex.EncodeToString(sum[:])
	return state, nil
}
func (s *Service) GetQueueCountryCreation(ctx context.Context) (QueueCreationView, error) {
	state, err := s.readQueueCountryCreation(ctx)
	return state.view, err
}
func (s *Service) CreateQueueRule(ctx context.Context, request QueueCreateRequest) (QueueCreateResult, error) {
	// Serialize against existing rule edits as well as other creates in this process.
	queueRuleMutation.Lock()
	defer queueRuleMutation.Unlock()
	result := QueueCreateResult{}
	target, valid := queueCreateTarget(request.Type, request.Target)
	if !valid || target != request.Target || !ValidDoHRevision(request.Revision) || !validProtectionScope(request.Kind, request.ID) || (request.TrafficDirection != "upload" && request.TrafficDirection != "download") || (request.Priority != 2 && request.Priority != 4 && request.Priority != 6) || (request.Discipline != "fq_codel" && request.Discipline != "cake") || math.IsNaN(request.RateLimitMbps) || math.IsInf(request.RateLimitMbps, 0) || request.RateLimitMbps <= 0 || request.RateLimitMbps > 10240 {
		return result, ErrQueueCreateInvalid
	}
	read := s.readQueueCreation
	if request.Type == "country" {
		read = s.readQueueCountryCreation
	}
	state, err := read(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	if !state.view.Writable || state.view.Revision != request.Revision {
		return result, ErrQueueCreateConflict
	}
	if request.Type == "country" {
		supported := false
		for _, code := range state.view.Countries {
			supported = supported || code == target
		}
		if !supported {
			return result, ErrQueueCreateInvalid
		}
	}
	var selected *RegionScope
	for _, scope := range state.view.Scopes {
		if scope.Kind == request.Kind && scope.ID == request.ID {
			copy := scope
			selected = &copy
			break
		}
	}
	if selected == nil {
		return result, ErrQueueCreateInvalid
	}
	for _, row := range state.view.Rules {
		existing, known := queueCreateTarget(row.Rule.Type, row.Rule.Target)
		// Unknown shaping direction may overlap either requested direction.
		if row.Rule.Type == request.Type && (row.Rule.Target == target || known && existing == target) && (row.Rule.TrafficDirection == request.TrafficDirection || row.Rule.TrafficDirection == "") && (sameRegionScope(row, *selected) || !(row.ScopeKnown || row.SelectorKnown)) {
			return result, ErrQueueCreateExists
		}
	}
	value := map[string]any{"action": "qos", "type": request.Type, "target": target, "direction": "bidirection", "trafficDirection": request.TrafficDirection, "priority": request.Priority, "rateLimit": request.RateLimitMbps, "qdisc": request.Discipline}
	if key, values := regionSelector(*selected); key != "" {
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
		return result, ErrQueueCreateUncertain
	}
	created, parseErr := parsePolicyCmdRule(reply)
	if parseErr != nil || !queueRuleID.MatchString(created.ID) || state.existingIDs[created.ID] {
		return result, ErrQueueCreateUncertain
	}
	for _, row := range state.view.Rules {
		if row.Rule.ID == created.ID {
			return result, ErrQueueCreateUncertain
		}
	}
	after, readErr := read(ctx)
	if readErr != nil || after.generation != state.generation {
		return result, ErrQueueCreateUncertain
	}
	if request.Type == "country" {
		supported := false
		for _, code := range after.view.Countries {
			supported = supported || code == target
		}
		if !after.view.CountryVocabulary || !supported || after.view.CountryMatchUnknown {
			return result, ErrQueueCreateUncertain
		}
	}
	for _, row := range after.view.Rules {
		rule := row.Rule
		if rule.ID != created.ID {
			continue
		}
		if !row.ScopeKnown || rule.Action != "qos" || rule.Type != request.Type || rule.Target != target || rule.Direction != "bidirection" || rule.TrafficDirection != request.TrafficDirection || rule.Disabled || rule.Priority == nil || *rule.Priority != float64(request.Priority) || rule.RateLimitMbps == nil || *rule.RateLimitMbps != request.RateLimitMbps || rule.QueueDiscipline != request.Discipline || rule.CronTime != "" || rule.DurationSeconds != nil || rule.ExpireSeconds != nil || !sameRegionScope(row, *selected) {
			return result, ErrQueueCreateUncertain
		}
		s.mu.Lock()
		if state.generation != s.pairGeneration {
			s.mu.Unlock()
			return result, ErrQueueCreateUncertain
		}
		s.rules.Clear()
		s.clearPersistedRulesCache()
		s.obsCache.Clear()
		s.mu.Unlock()
		result.Rule = &row
		result.View = after.view
		return result, nil
	}
	return result, ErrQueueCreateUncertain
}
