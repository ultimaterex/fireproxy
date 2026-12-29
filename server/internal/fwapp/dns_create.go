package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	ErrDNSCreateUnavailable = errors.New("DNS creation inventory unavailable")
	ErrDNSCreateInvalid     = errors.New("invalid DNS domain, literal IP answer, notes or scope")
	ErrDNSCreateConflict    = errors.New("DNS inventory changed or is incomplete; reload before creating")
	ErrDNSCreateExists      = errors.New("a matching DNS address or resolver rule already exists, including paused rules; manage it separately")
	ErrDNSCreateUncertain   = errors.New("DNS creation could not be confirmed; reload and inspect records before further action")
)

type DNSCreationView struct {
	Rules              []ScopedControlRule `json:"rules"`
	Scopes             []RegionScope       `json:"scopes"`
	Revision           string              `json:"revision"`
	Writable           bool                `json:"writable"`
	RulesOmitted       int                 `json:"rules_omitted,omitempty"`
	ScopesOmitted      int                 `json:"scopes_omitted,omitempty"`
	MissingInventories []string            `json:"missing_inventories,omitempty"`
}
type DNSCreateRequest struct {
	Action   string `json:"action,omitempty"`
	Revision string `json:"revision"`
	Domain   string `json:"domain"`
	Answer   string `json:"answer"`
	Notes    string `json:"notes"`
	Kind     string `json:"kind"`
	ID       string `json:"id"`
}
type DNSCreateResult struct {
	Record    *DNSRecord      `json:"record,omitempty"`
	View      DNSCreationView `json:"view"`
	Attempted bool            `json:"-"`
}
type dnsCreationState struct {
	view        DNSCreationView
	generation  uint64
	existingIDs map[string]bool
	sourceData  []byte
}

func parseDNSCreation(data []byte) (DNSCreationView, error) {
	view := DNSCreationView{Rules: []ScopedControlRule{}, Scopes: []RegionScope{}}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return view, ErrDNSCreateUnavailable
	}
	var rows []json.RawMessage
	if raw, exists := root["policyRules"]; !exists || string(raw) == "null" || json.Unmarshal(raw, &rows) != nil {
		return view, ErrDNSCreateUnavailable
	}
	inventory, err := parseProtectionScopes(data, "adblock")
	if err != nil {
		return view, ErrDNSCreateUnavailable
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
		if action := protectionText(fields["action"]); action != "address" && action != "resolve" {
			continue
		}
		stable = append(stable, regionCanonical(raw))
		if len(view.Rules) >= 256 {
			view.RulesOmitted++
			continue
		}
		var policy rawPolicyRule
		if json.Unmarshal(raw, &policy) != nil || !queueRuleID.MatchString(string(policy.PID)) || seen[string(policy.PID)] {
			return view, ErrDNSCreateUnavailable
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
	view.Writable = view.RulesOmitted == 0 && view.ScopesOmitted == 0 && len(view.Scopes) > 0 && len(view.Rules) < 256
	return view, nil
}
func (s *Service) readDNSCreation(ctx context.Context) (dnsCreationState, error) {
	if !s.secretsReady() {
		return dnsCreationState{}, ErrDNSCreateUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return dnsCreationState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return dnsCreationState{}, ErrDNSCreateUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return dnsCreationState{}, ErrDNSCreateUnavailable
	}
	combined, inventory, inventoryErr := s.policyInventorySnapshot(ctx, generation, data)
	if inventoryErr != nil {
		return dnsCreationState{}, inventoryErr
	}
	view, err := parseDNSCreation(combined)
	existingIDs := inventory.IDs
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return dnsCreationState{}, ErrNotPaired
	}
	return dnsCreationState{view: view, generation: generation, existingIDs: existingIDs, sourceData: combined}, err
}
func (s *Service) GetDNSCreation(ctx context.Context) (DNSCreationView, error) {
	state, err := s.readDNSCreation(ctx)
	return state.view, err
}
func (s *Service) CreateDNSRecord(ctx context.Context, request DNSCreateRequest) (DNSCreateResult, error) {
	// Serialize against existing rule edits as well as other creates in this process.
	dnsRecordsMutation.Lock()
	defer dnsRecordsMutation.Unlock()
	result := DNSCreateResult{}
	action := request.Action
	if action == "" {
		action = "address"
	}
	if action != "address" && action != "resolve" {
		return result, ErrDNSCreateInvalid
	}
	domain, valid := dnsDomain(request.Domain)
	answer := net.ParseIP(request.Answer)
	if !valid || domain != request.Domain || strings.HasPrefix(domain, "*.") || answer == nil || answer.String() != request.Answer || !utf8.ValidString(request.Notes) || len(request.Notes) > 200 || strings.ContainsAny(request.Notes, "\x00\r") || !ValidDoHRevision(request.Revision) || !validProtectionScope(request.Kind, request.ID) {
		return result, ErrDNSCreateInvalid
	}
	state, err := s.readDNSCreation(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	if !state.view.Writable || state.view.Revision != request.Revision {
		return result, ErrDNSCreateConflict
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
		return result, ErrDNSCreateInvalid
	}
	for _, row := range state.view.Rules {
		existing, known := dnsDomain(row.Rule.Target)
		if known && strings.TrimPrefix(existing, "*.") == domain && (sameRegionScope(row, *selected) || !(row.ScopeKnown || row.SelectorKnown)) {
			return result, ErrDNSCreateExists
		}
	}
	value := map[string]any{"action": action, "type": "dns", "target": domain, "resolver": request.Answer, "direction": "outbound"}
	if action == "address" {
		value["ipOnly"] = true
	}
	if request.Notes != "" {
		value["notes"] = request.Notes
	}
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
		return result, ErrDNSCreateUncertain
	}
	created, parseErr := parsePolicyCmdRule(reply)
	if parseErr != nil || !queueRuleID.MatchString(created.ID) || state.existingIDs[created.ID] {
		return result, ErrDNSCreateUncertain
	}
	for _, row := range state.view.Rules {
		if row.Rule.ID == created.ID {
			return result, ErrDNSCreateUncertain
		}
	}
	after, readErr := s.readDNSCreation(ctx)
	if readErr != nil || after.generation != state.generation {
		return result, ErrDNSCreateUncertain
	}
	parsed, parseErr := parseDNSRecords(after.sourceData)
	if parseErr != nil {
		return result, ErrDNSCreateUncertain
	}
	var record *DNSRecord
	for _, candidate := range parsed.view.Records {
		if candidate.ID == created.ID {
			copy := candidate
			record = &copy
			break
		}
	}
	if record == nil {
		return result, ErrDNSCreateUncertain
	}
	fields := parsed.raw[created.ID]
	if ruleReadOnly(dnsString(fields["purpose"]), dnsString(fields["method"]), "") {
		return result, ErrDNSCreateUncertain
	}
	ipOnly := protectionBool(fields["ipOnly"])
	if dnsString(fields["resolver"]) != request.Answer || dnsString(fields["notes"]) != request.Notes {
		return result, ErrDNSCreateUncertain
	}
	if action == "address" && (ipOnly == nil || !*ipOnly) {
		return result, ErrDNSCreateUncertain
	}
	if action == "resolve" {
		if _, unexpected := fields["ipOnly"]; unexpected {
			return result, ErrDNSCreateUncertain
		}
	}
	if _, unexpected := fields["domainExactMatch"]; unexpected {
		return result, ErrDNSCreateUncertain
	}
	for _, row := range after.view.Rules {
		rule := row.Rule
		if rule.ID != created.ID {
			continue
		}
		if !row.ScopeKnown || rule.Action != action || rule.Type != "dns" || rule.Target != domain || rule.Direction != "outbound" || rule.Disabled || rule.CronTime != "" || rule.DurationSeconds != nil || rule.ExpireSeconds != nil || !sameRegionScope(row, *selected) {
			return result, ErrDNSCreateUncertain
		}
		s.mu.Lock()
		if state.generation != s.pairGeneration {
			s.mu.Unlock()
			return result, ErrDNSCreateUncertain
		}
		s.rules.Clear()
		s.clearPersistedRulesCache()
		s.obsCache.Clear()
		s.features.Clear()
		s.mu.Unlock()
		result.Record = record
		result.View = after.view
		return result, nil
	}
	return result, ErrDNSCreateUncertain
}
