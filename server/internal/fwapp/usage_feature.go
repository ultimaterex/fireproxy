package fwapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
)

var (
	ErrUsageFeatureUnavailable = errors.New("plan feature state unavailable")
	ErrUsageFeatureInvalid     = errors.New("plan feature requires an explicit state and valid reported plan")
	ErrUsageFeatureConflict    = errors.New("plan or feature changed; reload before applying")
	ErrUsageFeatureUncertain   = errors.New("plan feature update could not be confirmed; reload before retrying")
	usageFeatureMutation       sync.Mutex
)

type UsageFeatureView struct {
	Enabled             *bool  `json:"enabled,omitempty"`
	Override            *bool  `json:"override,omitempty"`
	AlarmFeatureEnabled *bool  `json:"alarm_feature_enabled,omitempty"`
	CanEnable           bool   `json:"can_enable"`
	Revision            string `json:"revision"`
}
type UsageFeaturePatch struct {
	Revision string `json:"revision"`
	Enabled  *bool  `json:"enabled"`
}
type UsageFeatureUpdate struct {
	View      UsageFeatureView  `json:"view"`
	Changed   bool              `json:"changed"`
	Before    *UsageFeatureView `json:"-"`
	Attempted bool              `json:"-"`
}
type usageFeatureState struct {
	view         UsageFeatureView
	planRevision string
	generation   uint64
}

func canEnableUsageFeature(plan usagePlanState) bool {
	if !plan.view.Writable || planStoredInteger(plan.config["total"]) <= 0 || planStoredInteger(plan.config["date"]) < 1 {
		return false
	}
	wans, _ := plan.config["wanConfs"].(map[string]any)
	for id, raw := range wans {
		entry, _ := raw.(map[string]any)
		flag, exists := entry["enable"]
		if !exists || flag == nil {
			continue
		}
		enabled, ok := flag.(bool)
		if !ok {
			return false
		}
		if !enabled {
			continue
		}
		found := false
		for _, wan := range plan.view.ReportedWANs {
			if wan.ID == id {
				found = true
			}
		}
		if !plan.view.WANInventoryAvailable || !found {
			return false
		}
		n := planStoredInteger(entry["total"])
		if n == 0 {
			n = planStoredInteger(plan.config["total"])
		}
		day := planStoredInteger(entry["date"])
		if day == 0 {
			day = planStoredInteger(plan.config["date"])
		}
		if n <= 0 || n > maxPlanBytes || day < 1 || day > 31 {
			return false
		}
	}
	return true
}
func (s *Service) readUsageFeature(ctx context.Context) (usageFeatureState, error) {
	plan, err := s.readUsagePlan(ctx)
	if err != nil {
		return usageFeatureState{}, ErrUsageFeatureUnavailable
	}
	s.mu.Lock()
	creds, paired, loadErr := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if loadErr != nil || !paired || creds.SymKey == "" {
		return usageFeatureState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return usageFeatureState{}, ErrUsageFeatureUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return usageFeatureState{}, ErrUsageFeatureUnavailable
	}
	var root struct {
		Dynamic  map[string]json.RawMessage `json:"runtimeDynamicFeatures"`
		Features map[string]json.RawMessage `json:"runtimeFeatures"`
	}
	if json.Unmarshal(data, &root) != nil || root.Dynamic == nil || plan.view.FeatureEnabled == nil {
		return usageFeatureState{}, ErrUsageFeatureUnavailable
	}
	reportedRaw, reportedExists := root.Features["data_plan"]
	var reported bool
	if !reportedExists || string(reportedRaw) == "null" || json.Unmarshal(reportedRaw, &reported) != nil || reported != *plan.view.FeatureEnabled {
		return usageFeatureState{}, ErrUsageFeatureUnavailable
	}
	view := UsageFeatureView{Enabled: plan.view.FeatureEnabled, CanEnable: canEnableUsageFeature(plan)}
	if raw, exists := root.Dynamic["data_plan"]; exists {
		var flag string
		if json.Unmarshal(raw, &flag) != nil || (flag != "0" && flag != "1") {
			return usageFeatureState{}, ErrUsageFeatureUnavailable
		}
		value := flag == "1"
		view.Override = &value
	}
	if raw, exists := root.Features["data_plan_alarm"]; exists {
		var flag bool
		if json.Unmarshal(raw, &flag) == nil && string(raw) != "null" {
			view.AlarmFeatureEnabled = &flag
		}
	}
	s.mu.Lock()
	changed := plan.generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return usageFeatureState{}, ErrNotPaired
	}
	encoded, _ := json.Marshal([]any{plan.view.Revision, view.Enabled, view.Override, view.AlarmFeatureEnabled, view.CanEnable})
	sum := sha256.Sum256(encoded)
	view.Revision = hex.EncodeToString(sum[:])
	return usageFeatureState{view: view, planRevision: plan.view.Revision, generation: plan.generation}, nil
}
func (s *Service) GetUsageFeature(ctx context.Context) (UsageFeatureView, error) {
	state, err := s.readUsageFeature(ctx)
	return state.view, err
}
func (s *Service) UpdateUsageFeature(ctx context.Context, patch UsageFeaturePatch) (UsageFeatureUpdate, error) {
	usageFeatureMutation.Lock()
	defer usageFeatureMutation.Unlock()
	// Plan editors and global activation cannot cross each other's preflight in this process.
	usagePlanMutation.Lock()
	defer usagePlanMutation.Unlock()
	result := UsageFeatureUpdate{}
	if !ValidDoHRevision(patch.Revision) || patch.Enabled == nil {
		return result, ErrUsageFeatureInvalid
	}
	state, err := s.readUsageFeature(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	before := state.view
	result.Before = &before
	if patch.Revision != state.view.Revision {
		return result, ErrUsageFeatureConflict
	}
	if *patch.Enabled && !state.view.CanEnable {
		return result, ErrUsageFeatureInvalid
	}
	if state.view.Override != nil && *state.view.Override == *patch.Enabled && state.view.Enabled != nil && *state.view.Enabled == *patch.Enabled {
		return result, nil
	}
	s.mu.Lock()
	if state.generation != s.pairGeneration {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, e := s.vault.Load()
	if e != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	item := "disableFeature"
	if *patch.Enabled {
		item = "enableFeature"
	}
	result.Attempted = true
	_, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{"item": item, "value": map[string]any{"featureName": "data_plan"}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrUsageFeatureUncertain
	}
	after, readErr := s.readUsageFeature(ctx)
	if readErr != nil || after.generation != state.generation || after.planRevision != state.planRevision || after.view.Override == nil || *after.view.Override != *patch.Enabled || after.view.Enabled == nil || *after.view.Enabled != *patch.Enabled {
		return result, ErrUsageFeatureUncertain
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	if !changed {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrUsageFeatureUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}
