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
	"sync"
)

var (
	ErrUsagePlanUnavailable = errors.New("billing plan unavailable")
	ErrUsagePlanInvalid     = errors.New("invalid billing plan changes; use positive safe-integer bytes and reset days from 1 to 31")
	ErrUsagePlanBlocked     = errors.New("billing plan shape cannot be preserved by the upstream setter")
	ErrUsagePlanConflict    = errors.New("billing plan changed; reload before applying")
	ErrUsagePlanUncertain   = errors.New("billing plan update could not be confirmed; reload before retrying")
	usagePlanMutation       sync.Mutex
	usagePlanWANID          = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

const maxPlanBytes int64 = 9007199254740991

type UsagePlanScope struct {
	TotalBytes *int64 `json:"total_bytes,omitempty"`
	ResetDay   *int   `json:"reset_day,omitempty"`
}
type UsagePlanWAN struct {
	AlarmEnabled *bool  `json:"alarm_enabled,omitempty"`
	ID           string `json:"id"`
	UsagePlanScope
}
type UsagePlanView struct {
	ReportedWANs          []DDNSWAN `json:"reported_wans"`
	WANInventoryAvailable bool      `json:"wan_inventory_available"`
	UsagePlanScope
	WANs           []UsagePlanWAN `json:"wans"`
	FeatureEnabled *bool          `json:"feature_enabled,omitempty"`
	Revision       string         `json:"revision"`
	Writable       bool           `json:"writable"`
	BlockedReason  string         `json:"blocked_reason,omitempty"`
}
type UsagePlanWANPatch struct {
	AlarmEnabled    *bool  `json:"alarm_enabled,omitempty"`
	Create          bool   `json:"create,omitempty"`
	InheritTotal    bool   `json:"inherit_total,omitempty"`
	InheritResetDay bool   `json:"inherit_reset_day,omitempty"`
	ID              string `json:"id"`
	UsagePlanScope
}
type UsagePlanPatch struct {
	Revision string `json:"revision"`
	UsagePlanScope
	WANs []UsagePlanWANPatch `json:"wans,omitempty"`
}
type UsagePlanUpdate struct {
	View    UsagePlanView  `json:"view"`
	Changed bool           `json:"changed"`
	Before  *UsagePlanView `json:"-"`
}
type usagePlanState struct {
	config     map[string]any
	view       UsagePlanView
	generation uint64
}

func planInteger(raw any) (int64, bool) {
	number, ok := raw.(json.Number)
	if !ok {
		return 0, false
	}
	value, err := number.Int64()
	return value, err == nil
}
func planScope(raw map[string]any) (UsagePlanScope, bool) {
	out := UsagePlanScope{}
	valid := true
	if value, present := raw["total"]; present && value != nil {
		if n, ok := planInteger(value); ok && n >= 0 && n <= maxPlanBytes {
			out.TotalBytes = &n
		} else {
			valid = false
		}
	}
	if value, present := raw["date"]; present && value != nil {
		if n, ok := planInteger(value); ok && n >= 1 && n <= 31 {
			day := int(n)
			out.ResetDay = &day
		} else {
			valid = false
		}
	}
	return out, valid
}
func parseUsagePlan(raw json.RawMessage) (usagePlanState, error) {
	data, err := unwrapCmdData(raw)
	if err != nil {
		return usagePlanState{}, ErrUsagePlanUnavailable
	}
	var root map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&root) != nil || root == nil {
		return usagePlanState{}, ErrUsagePlanUnavailable
	}
	view := UsagePlanView{WANs: []UsagePlanWAN{}, Writable: true}
	if enabled, ok := root["enable"].(bool); ok {
		view.FeatureEnabled = &enabled
	}
	config, ok := root["dataPlan"].(map[string]any)
	if !ok {
		view.Writable = false
		view.BlockedReason = "Stored plan is not a supported object."
		return usagePlanState{view: view}, nil
	}
	encoded, _ := json.Marshal(config)
	sum := sha256.Sum256(encoded)
	view.Revision = hex.EncodeToString(sum[:])
	for key := range config {
		if key != "total" && key != "date" && key != "wanConfs" {
			view.Writable = false
			view.BlockedReason = "Upstream writing would discard unsupported plan fields."
		}
	}
	scope, valid := planScope(config)
	view.UsagePlanScope = scope
	if !valid {
		view.Writable = false
		view.BlockedReason = "Stored limits or reset days use an unsupported value."
	}
	if rawWANs, present := config["wanConfs"]; present {
		wans, ok := rawWANs.(map[string]any)
		if !ok || len(wans) > 64 {
			view.Writable = false
			view.BlockedReason = "Stored WAN overrides cannot be safely preserved."
		} else {
			ids := make([]string, 0, len(wans))
			for id := range wans {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				entry, ok := wans[id].(map[string]any)
				if !ok || !usagePlanWANID.MatchString(id) {
					view.Writable = false
					view.BlockedReason = "Stored WAN overrides cannot be safely preserved."
					continue
				}
				wanScope, valid := planScope(entry)
				if !valid {
					view.Writable = false
					view.BlockedReason = "Stored limits or reset days use an unsupported value."
				}
				var alarm *bool
				if value, ok := entry["enable"].(bool); ok {
					alarm = &value
				}
				view.WANs = append(view.WANs, UsagePlanWAN{ID: id, UsagePlanScope: wanScope, AlarmEnabled: alarm})
			}
		}
	}
	return usagePlanState{config: config, view: view}, nil
}
func (s *Service) readUsagePlan(ctx context.Context) (usagePlanState, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "dataPlan", "value": map[string]any{}})
	if err != nil {
		return usagePlanState{}, ErrUsagePlanUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return usagePlanState{}, ErrNotPaired
	}
	state, err := parseUsagePlan(raw)
	if err != nil {
		return state, err
	}
	catalog, catalogErr := s.sendGet(ctx, map[string]any{"item": "networkProfiles", "value": map[string]any{}})
	state.view.ReportedWANs = []DDNSWAN{}
	if catalogErr == nil {
		if data, e := unwrapCmdData(catalog); e == nil {
			state.view.ReportedWANs, state.view.WANInventoryAvailable = reportedWANInventory(data)
		}
	}
	encoded, _ := json.Marshal([]any{state.config, state.view.ReportedWANs, state.view.WANInventoryAvailable})
	sum := sha256.Sum256(encoded)
	state.view.Revision = hex.EncodeToString(sum[:])
	s.mu.Lock()
	changed = generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return usagePlanState{}, ErrNotPaired
	}
	state.generation = generation
	return state, err
}
func (s *Service) GetUsagePlan(ctx context.Context) (UsagePlanView, error) {
	state, err := s.readUsagePlan(ctx)
	return state.view, err
}
func validPlanScope(scope UsagePlanScope) bool {
	return (scope.TotalBytes == nil || *scope.TotalBytes > 0 && *scope.TotalBytes <= maxPlanBytes) && (scope.ResetDay == nil || *scope.ResetDay >= 1 && *scope.ResetDay <= 31)
}
func setPlanScope(target map[string]any, scope UsagePlanScope) {
	if scope.TotalBytes != nil {
		target["total"] = *scope.TotalBytes
	}
	if scope.ResetDay != nil {
		target["date"] = *scope.ResetDay
	}
}
func (s *Service) UpdateUsagePlan(ctx context.Context, patch UsagePlanPatch) (UsagePlanUpdate, error) {
	usagePlanMutation.Lock()
	defer usagePlanMutation.Unlock()
	result := UsagePlanUpdate{}
	if !ValidDoHRevision(patch.Revision) || !validPlanScope(patch.UsagePlanScope) || len(patch.WANs) > 64 {
		return result, ErrUsagePlanInvalid
	}
	seen := map[string]bool{}
	for _, wan := range patch.WANs {
		if !usagePlanWANID.MatchString(wan.ID) || seen[wan.ID] || wan.Create && (wan.TotalBytes == nil || wan.ResetDay == nil || wan.InheritTotal || wan.InheritResetDay || wan.AlarmEnabled != nil) || !validPlanScope(wan.UsagePlanScope) || wan.InheritTotal && wan.TotalBytes != nil || wan.InheritResetDay && wan.ResetDay != nil {
			return result, ErrUsagePlanInvalid
		}
		seen[wan.ID] = true
	}
	state, err := s.readUsagePlan(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	before := state.view
	result.Before = &before
	if !state.view.Writable {
		return result, ErrUsagePlanBlocked
	}
	if patch.Revision != state.view.Revision {
		return result, ErrUsagePlanConflict
	}
	original, _ := json.Marshal(state.config)
	setPlanScope(state.config, patch.UsagePlanScope)
	for _, wan := range patch.WANs {
		wans, _ := state.config["wanConfs"].(map[string]any)
		entry, exists := wans[wan.ID].(map[string]any)
		if wan.Create {
			if exists || !state.view.WANInventoryAvailable || len(wans) >= 64 {
				return result, ErrUsagePlanInvalid
			}
			found := false
			for _, reported := range state.view.ReportedWANs {
				if reported.ID == wan.ID {
					found = true
				}
			}
			if !found {
				return result, ErrUsagePlanInvalid
			}
			if wans == nil {
				wans = map[string]any{}
				state.config["wanConfs"] = wans
			}
			entry = map[string]any{"enable": false}
			wans[wan.ID] = entry
		} else if !exists {
			return result, ErrUsagePlanInvalid
		}
		if wan.AlarmEnabled != nil {
			if *wan.AlarmEnabled {
				found := false
				for _, reported := range state.view.ReportedWANs {
					if reported.ID == wan.ID {
						found = true
					}
				}
				if !state.view.WANInventoryAvailable || !found {
					return result, ErrUsagePlanInvalid
				}
			}
			entry["enable"] = *wan.AlarmEnabled
		}
		setPlanScope(entry, wan.UsagePlanScope)
		if wan.InheritTotal {
			delete(entry, "total")
		}
		if wan.InheritResetDay {
			delete(entry, "date")
		}
	}
	for _, wan := range patch.WANs {
		if wan.AlarmEnabled != nil && *wan.AlarmEnabled {
			entry := state.config["wanConfs"].(map[string]any)[wan.ID].(map[string]any)
			effective := func(key string) int64 {
				n := planStoredInteger(entry[key])
				if n == 0 {
					n = planStoredInteger(state.config[key])
				}
				return n
			}
			total, day := effective("total"), effective("date")
			if total <= 0 || total > maxPlanBytes || day < 1 || day > 31 {
				return result, ErrUsagePlanInvalid
			}
		}
	}
	expected, _ := json.Marshal(state.config)
	if bytes.Equal(original, expected) {
		return result, nil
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
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "dataPlan", "value": state.config}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrUsagePlanUncertain
	}
	after, readErr := s.readUsagePlan(ctx)
	actual, _ := json.Marshal(after.config)
	for _, wan := range patch.WANs {
		if wan.Create || (wan.AlarmEnabled != nil && *wan.AlarmEnabled) {
			found := false
			for _, reported := range after.view.ReportedWANs {
				if reported.ID == wan.ID {
					found = true
				}
			}
			if !after.view.WANInventoryAvailable || !found {
				return result, ErrUsagePlanUncertain
			}
		}
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	if !changed && readErr == nil && bytes.Equal(expected, actual) {
		s.obsCache.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if readErr != nil || !bytes.Equal(expected, actual) {
		return result, ErrUsagePlanUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}
func UsagePlanHistory(view UsagePlanView, patch UsagePlanPatch) map[string]any {
	fields := func(scope UsagePlanScope, change UsagePlanScope) map[string]any {
		out := map[string]any{}
		if change.TotalBytes != nil {
			out["total_bytes"] = scope.TotalBytes
		}
		if change.ResetDay != nil {
			out["reset_day"] = scope.ResetDay
		}
		return out
	}
	out := fields(view.UsagePlanScope, patch.UsagePlanScope)
	if len(patch.WANs) > 0 {
		entries := []map[string]any{}
		for _, change := range patch.WANs {
			for _, wan := range view.WANs {
				if change.ID == wan.ID {
					entry := fields(wan.UsagePlanScope, change.UsagePlanScope)
					if change.AlarmEnabled != nil {
						entry["alarm_enabled"] = wan.AlarmEnabled
					}
					if change.Create {
						entry["created"] = true
						entry["alarm_enabled"] = false
					}
					if change.InheritTotal {
						entry["total_bytes"] = wan.TotalBytes
					}
					if change.InheritResetDay {
						entry["reset_day"] = wan.ResetDay
					}
					entries = append(entries, entry)
				}
			}
		}
		out["wan_overrides"] = entries
	}
	return out
}

func planStoredInteger(value any) int64 {
	switch n := value.(type) {
	case json.Number:
		v, _ := n.Int64()
		return v
	case int:
		return int64(n)
	case int64:
		return n
	}
	return 0
}
