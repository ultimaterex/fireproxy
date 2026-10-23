package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	ErrCategoryRuleUnavailable = errors.New("category rule configuration unavailable")
	ErrCategoryRuleInvalid     = errors.New("invalid category rule changes")
	ErrCategoryRuleReadOnly    = errors.New("this rule does not support category metadata editing")
	ErrCategoryRuleConflict    = errors.New("category rule changed; reload before applying")
	ErrCategoryRuleUncertain   = errors.New("category rule update could not be confirmed; reload before retrying")
	categoryRuleMutation       sync.Mutex
)

type CategoryRuleConfigView struct {
	Rule     Rule   `json:"rule"`
	Revision string `json:"revision"`
	Writable bool   `json:"writable"`
}
type CategoryRuleConfigPatch struct {
	Revision string                  `json:"revision"`
	Notes    *string                 `json:"notes,omitempty"`
	Schedule *QueueRuleSchedulePatch `json:"schedule,omitempty"`
}

type CategoryRuleConfigUpdate struct {
	View    CategoryRuleConfigView  `json:"view"`
	Changed bool                    `json:"changed"`
	Before  *CategoryRuleConfigView `json:"-"`
}
type categoryRuleConfigState struct {
	config     map[string]any
	view       CategoryRuleConfigView
	generation uint64
}

func parseCategoryRuleConfig(raw json.RawMessage, id string) (categoryRuleConfigState, error) {
	data, err := unwrapCmdData(raw)
	if err != nil {
		return categoryRuleConfigState{}, ErrCategoryRuleUnavailable
	}
	var config map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&config) != nil || config == nil {
		return categoryRuleConfigState{}, ErrCategoryRuleUnavailable
	}
	var pr rawPolicyRule
	if json.Unmarshal(data, &pr) != nil || string(pr.PID) != id {
		return categoryRuleConfigState{}, ErrCategoryRuleUnavailable
	}
	rule := normalizePolicyRule(pr, nil, nil)
	if rule.Type != "category" {
		return categoryRuleConfigState{}, ErrCategoryRuleReadOnly
	}
	stable := stableQueueRuleConfig(config)
	encoded, _ := json.Marshal(stable)
	sum := sha256.Sum256(encoded)
	fields := protectionObject(data)
	selectors, _, selectorKnown := regionRuleScopes(fields, nil)
	method := strings.ToLower(strings.TrimSpace(pr.Method))
	writable := rule.Action == "block" && !rule.ReadOnly && strings.TrimSpace(pr.Purpose) == "" && (method == "" || method == "manual") && selectorKnown && len(selectors) == 1 && strings.TrimSpace(pr.Target) != ""
	if _, exists := config["targets"]; exists {
		writable = false
	}
	if _, exists := config["disturbMethod"]; exists {
		writable = false
	}

	return categoryRuleConfigState{config: stable, view: CategoryRuleConfigView{Rule: rule, Revision: hex.EncodeToString(sum[:]), Writable: writable}}, nil
}
func (s *Service) readCategoryRuleConfig(ctx context.Context, id string) (categoryRuleConfigState, error) {
	if !queueRuleID.MatchString(id) {
		return categoryRuleConfigState{}, ErrCategoryRuleInvalid
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "policy", "value": map[string]any{"pid": id}})
	if err != nil {
		return categoryRuleConfigState{}, ErrCategoryRuleUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return categoryRuleConfigState{}, ErrNotPaired
	}
	state, err := parseCategoryRuleConfig(raw, id)
	state.generation = generation
	return state, err
}
func (s *Service) GetCategoryRuleConfig(ctx context.Context, id string) (CategoryRuleConfigView, error) {
	state, err := s.readCategoryRuleConfig(ctx, id)
	return state.view, err
}
func (s *Service) UpdateCategoryRuleConfig(ctx context.Context, id string, patch CategoryRuleConfigPatch) (CategoryRuleConfigUpdate, error) {
	categoryRuleMutation.Lock()
	defer categoryRuleMutation.Unlock()
	result := CategoryRuleConfigUpdate{}
	if patch.Schedule != nil && !validQueueSchedule(*patch.Schedule) {
		return result, ErrCategoryRuleInvalid
	}
	if !ValidDoHRevision(patch.Revision) || patch.Notes != nil && (!utf8.ValidString(*patch.Notes) || len(*patch.Notes) > 200 || strings.ContainsAny(*patch.Notes, "\x00\r")) {
		return result, ErrCategoryRuleInvalid
	}

	current, err := s.readCategoryRuleConfig(ctx, id)
	if err != nil {
		return result, err
	}
	result.View = current.view
	before := current.view
	result.Before = &before
	if current.view.Revision != patch.Revision {
		return result, ErrCategoryRuleConflict
	}
	if !current.view.Writable {
		return result, ErrCategoryRuleReadOnly
	}
	original, _ := json.Marshal(current.config)
	value := map[string]any{"pid": id}
	if patch.Notes != nil {
		value["notes"] = *patch.Notes
		if *patch.Notes == "" {
			delete(current.config, "notes")
		} else {
			current.config["notes"] = *patch.Notes
		}
	}
	if patch.Schedule != nil {
		value["cronTime"] = patch.Schedule.CronTime
		if patch.Schedule.CronTime == "" {
			value["duration"] = ""
			delete(current.config, "cronTime")
			delete(current.config, "duration")
		} else {
			value["duration"] = patch.Schedule.DurationSeconds
			current.config["cronTime"] = patch.Schedule.CronTime
			current.config["duration"] = json.Number(fmt.Sprint(patch.Schedule.DurationSeconds))
		}
	}
	expected, _ := json.Marshal(current.config)
	if bytes.Equal(original, expected) {
		return result, nil
	}
	s.mu.Lock()
	if current.generation != s.pairGeneration {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{"item": "policy:update", "value": value}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrCategoryRuleUncertain
	}
	after, readErr := s.readCategoryRuleConfig(ctx, id)
	actual, _ := json.Marshal(after.config)
	s.mu.Lock()
	changed := current.generation != s.pairGeneration
	if readErr == nil && !changed && bytes.Equal(expected, actual) {
		s.rules.Clear()
		s.clearPersistedRulesCache()
		s.obsCache.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if readErr != nil || !bytes.Equal(expected, actual) {
		return result, ErrCategoryRuleUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}
func CategoryRuleConfigHistory(view CategoryRuleConfigView, patch CategoryRuleConfigPatch) map[string]any {
	out := map[string]any{}
	if patch.Schedule != nil {
		out["cron_time"] = view.Rule.CronTime
		out["duration_seconds"] = view.Rule.DurationSeconds
	}
	if patch.Notes != nil {
		out["notes_changed"] = true
	}
	return out
}
