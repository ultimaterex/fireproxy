package fwapp

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

type CategoryControlsView struct {
	CustomDefinitions  *CategoryCustomDefinitions `json:"custom_definitions,omitempty"`
	AppCapabilities    *CategoryAppCapabilities   `json:"app_capabilities,omitempty"`
	Rules              []ScopedControlRule        `json:"rules"`
	InventoryRules     int                        `json:"inventory_rules"`
	RulesOmitted       int                        `json:"rules_omitted,omitempty"`
	ScopesOmitted      int                        `json:"scopes_omitted,omitempty"`
	MissingInventories []string                   `json:"missing_inventories,omitempty"`
}

// GetCategoryControls reads configured category rules, not the router's available
// category vocabulary or effective filtering state. No category refresh is run.
func (s *Service) GetCategoryControls(ctx context.Context) (CategoryControlsView, error) {
	if !s.secretsReady() {
		return CategoryControlsView{}, ErrProtectionScopesUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return CategoryControlsView{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return CategoryControlsView{}, ErrProtectionScopesUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return CategoryControlsView{}, ErrProtectionScopesUnavailable
	}
	combined, inventory, inventoryErr := s.policyInventorySnapshot(ctx, generation, data)
	if inventoryErr != nil {
		return CategoryControlsView{}, inventoryErr
	}
	view, err := parseCategoryControls(combined)
	view.InventoryRules = len(inventory.Rows)
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return CategoryControlsView{}, ErrNotPaired
	}
	return view, err
}

func parseCategoryControls(data []byte) (CategoryControlsView, error) {
	view := CategoryControlsView{Rules: []ScopedControlRule{}}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return view, ErrProtectionScopesUnavailable
	}
	view.AppCapabilities = parseCategoryAppCapabilities(root["appConfs"])
	view.CustomDefinitions = parseCategoryCustomDefinitions(root["customizedCategories"])
	var rows []json.RawMessage
	if raw, exists := root["policyRules"]; !exists || string(raw) == "null" || json.Unmarshal(raw, &rows) != nil {
		return view, ErrProtectionScopesUnavailable
	}
	inventory, err := parseProtectionScopes(data, "adblock")
	if err != nil {
		return view, err
	}
	view.ScopesOmitted, view.MissingInventories = inventory.view.Omitted, inventory.view.MissingInventories
	scopes := []RegionScope{}
	for _, scope := range inventory.view.Scopes {
		scopes = append(scopes, RegionScope{Kind: scope.Kind, ID: scope.ID, Label: scope.Label, TagType: scope.TagType})
	}
	seen := map[string]bool{}
	for _, raw := range rows {
		fields := protectionObject(raw)
		if protectionText(fields["type"]) != "category" {
			continue
		}
		if len(view.Rules) >= 512 {
			view.RulesOmitted++
			continue
		}
		var policy rawPolicyRule
		if json.Unmarshal(raw, &policy) != nil || !queueRuleID.MatchString(string(policy.PID)) || strings.TrimSpace(policy.Target) == "" || seen[string(policy.PID)] {
			return CategoryControlsView{}, ErrProtectionScopesUnavailable
		}
		seen[string(policy.PID)] = true
		rule := normalizePolicyRule(policy, nil, nil)
		if rule.CronTime != "" {
			rule.ScheduleTimezone = protectionText(root["timezone"])
		}
		selectors, known, selectorKnown := regionRuleScopes(fields, scopes)
		labels := []string{}
		for _, scope := range selectors {
			labels = append(labels, scope.Label)
		}
		rule.ScopeLabel = "Scope not fully identified"
		if known {
			rule.ScopeLabel = strings.Join(labels, ", ")
		}
		view.Rules = append(view.Rules, ScopedControlRule{Rule: rule, Scopes: selectors, ScopeKnown: known, SelectorKnown: selectorKnown})
	}
	sort.Slice(view.Rules, func(i, j int) bool { return view.Rules[i].Rule.ID < view.Rules[j].Rule.ID })
	return view, nil
}
