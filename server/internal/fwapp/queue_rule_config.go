package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

var (
	ErrQueueRuleUnavailable = errors.New("queue rule configuration unavailable")
	ErrQueueRuleInvalid     = errors.New("invalid queue rule changes")
	ErrQueueRuleReadOnly    = errors.New("this rule does not support queue configuration editing")
	ErrQueueRuleConflict    = errors.New("queue rule changed; reload before applying")
	ErrQueueRuleUncertain   = errors.New("queue rule update could not be confirmed; reload before retrying")
	queueRuleMutation       sync.Mutex
	queueRuleID             = regexp.MustCompile(`^[0-9]{1,20}$`)
)

type QueueRuleConfigView struct {
	Rule     Rule   `json:"rule"`
	Revision string `json:"revision"`
	Writable bool   `json:"writable"`
}
type QueueRuleConfigPatch struct {
	Revision      string                  `json:"revision"`
	Priority      *int                    `json:"priority,omitempty"`
	RateLimitMbps *float64                `json:"rate_limit_mbps,omitempty"`
	Discipline    *string                 `json:"discipline,omitempty"`
	Schedule      *QueueRuleSchedulePatch `json:"schedule,omitempty"`
}
type QueueRuleSchedulePatch struct {
	CronTime        string `json:"cron_time"`
	DurationSeconds int    `json:"duration_seconds"`
}

// Restrict new schedules to daily/weekly local-time starts. Existing arbitrary
// expressions remain untouched unless explicitly replaced or removed.
func validQueueSchedule(schedule QueueRuleSchedulePatch) bool {
	if schedule.CronTime == "" {
		return schedule.DurationSeconds == 0
	}
	if schedule.DurationSeconds < 60 || schedule.DurationSeconds > 604800 {
		return false
	}
	parts := strings.Split(schedule.CronTime, " ")
	if len(parts) != 5 || parts[2] != "*" || parts[3] != "*" {
		return false
	}
	for i, max := range []int{59, 23} {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 || n > max || strconv.Itoa(n) != parts[i] {
			return false
		}
	}
	if parts[4] == "*" {
		return true
	}
	for _, day := range strings.Split(parts[4], ",") {
		bounds := strings.Split(day, "-")
		if len(bounds) > 2 {
			return false
		}
		previous := -1
		for _, bound := range bounds {
			n, err := strconv.Atoi(bound)
			if err != nil || n < 0 || n > 6 || n <= previous || strconv.Itoa(n) != bound {
				return false
			}
			previous = n
		}
	}
	return true
}

type QueueRuleConfigUpdate struct {
	View    QueueRuleConfigView  `json:"view"`
	Changed bool                 `json:"changed"`
	Before  *QueueRuleConfigView `json:"-"`
}
type queueRuleConfigState struct {
	config     map[string]any
	view       QueueRuleConfigView
	generation uint64
}

// Telemetry and activation bookkeeping may change independently of settings.
// Never send formatted lastHitFlow or a stale whole policy back to the router.
func stableQueueRuleConfig(config map[string]any) map[string]any {
	stable := map[string]any{}
	for key, value := range config {
		switch key {
		case "hitCount", "lastHitTs", "lastHitFlow", "activatedTime", "lastActivatedTime", "updatedTime":
			continue
		}
		switch key {
		case "priority", "rateLimit", "duration", "expire":
			raw, _ := json.Marshal(value)
			if number := protectionNumber(raw); number != nil {
				value = json.Number(strconv.FormatFloat(*number, 'f', -1, 64))
			}
		}
		stable[key] = value
	}
	return stable
}
func parseQueueRuleConfig(raw json.RawMessage, id string) (queueRuleConfigState, error) {
	data, err := unwrapCmdData(raw)
	if err != nil {
		return queueRuleConfigState{}, ErrQueueRuleUnavailable
	}
	var config map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&config) != nil || config == nil {
		return queueRuleConfigState{}, ErrQueueRuleUnavailable
	}
	var pr rawPolicyRule
	if json.Unmarshal(data, &pr) != nil || string(pr.PID) != id {
		return queueRuleConfigState{}, ErrQueueRuleUnavailable
	}
	rule := normalizePolicyRule(pr, nil, nil)
	if rule.Action != "qos" {
		return queueRuleConfigState{}, ErrQueueRuleReadOnly
	}
	stable := stableQueueRuleConfig(config)
	encoded, _ := json.Marshal(stable)
	sum := sha256.Sum256(encoded)
	_, hasDisturb := config["disturbMethod"]
	writable := !rule.ReadOnly && rule.QueueDiscipline != "netem" && !hasDisturb && (rule.TrafficDirection == "upload" || rule.TrafficDirection == "download")
	return queueRuleConfigState{config: stable, view: QueueRuleConfigView{Rule: rule, Revision: hex.EncodeToString(sum[:]), Writable: writable}}, nil
}
func (s *Service) readQueueRuleConfig(ctx context.Context, id string) (queueRuleConfigState, error) {
	if !queueRuleID.MatchString(id) {
		return queueRuleConfigState{}, ErrQueueRuleInvalid
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "policy", "value": map[string]any{"pid": id}})
	if err != nil {
		return queueRuleConfigState{}, ErrQueueRuleUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return queueRuleConfigState{}, ErrNotPaired
	}
	state, err := parseQueueRuleConfig(raw, id)
	state.generation = generation
	return state, err
}
func (s *Service) GetQueueRuleConfig(ctx context.Context, id string) (QueueRuleConfigView, error) {
	state, err := s.readQueueRuleConfig(ctx, id)
	return state.view, err
}
func (s *Service) UpdateQueueRuleConfig(ctx context.Context, id string, patch QueueRuleConfigPatch) (QueueRuleConfigUpdate, error) {
	queueRuleMutation.Lock()
	defer queueRuleMutation.Unlock()
	result := QueueRuleConfigUpdate{}
	if patch.Schedule != nil && !validQueueSchedule(*patch.Schedule) {
		return result, ErrQueueRuleInvalid
	}
	if !ValidDoHRevision(patch.Revision) || patch.Priority != nil && *patch.Priority != 2 && *patch.Priority != 4 && *patch.Priority != 6 || patch.Discipline != nil && *patch.Discipline != "fq_codel" && *patch.Discipline != "cake" {
		return result, ErrQueueRuleInvalid
	}
	if patch.RateLimitMbps != nil && (math.IsNaN(*patch.RateLimitMbps) || math.IsInf(*patch.RateLimitMbps, 0) || *patch.RateLimitMbps <= 0 || *patch.RateLimitMbps > 10240) {
		return result, ErrQueueRuleInvalid
	}
	current, err := s.readQueueRuleConfig(ctx, id)
	if err != nil {
		return result, err
	}
	result.View = current.view
	before := current.view
	result.Before = &before
	if current.view.Revision != patch.Revision {
		return result, ErrQueueRuleConflict
	}
	if !current.view.Writable {
		return result, ErrQueueRuleReadOnly
	}
	original, _ := json.Marshal(current.config)
	value := map[string]any{"pid": id}
	if patch.Priority != nil {
		value["priority"] = *patch.Priority
		current.config["priority"] = json.Number(strconv.Itoa(*patch.Priority))
	}
	if patch.RateLimitMbps != nil {
		value["rateLimit"] = *patch.RateLimitMbps
		current.config["rateLimit"] = json.Number(strconv.FormatFloat(*patch.RateLimitMbps, 'f', -1, 64))
	}
	if patch.Discipline != nil {
		value["qdisc"] = *patch.Discipline
		current.config["qdisc"] = *patch.Discipline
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
			current.config["duration"] = json.Number(strconv.Itoa(patch.Schedule.DurationSeconds))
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
		return result, ErrQueueRuleUncertain
	}
	after, readErr := s.readQueueRuleConfig(ctx, id)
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
		return result, ErrQueueRuleUncertain
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}
func QueueRuleConfigHistory(view QueueRuleConfigView, patch QueueRuleConfigPatch) map[string]any {
	out := map[string]any{}
	if patch.Schedule != nil {
		out["cron_time"] = view.Rule.CronTime
		out["duration_seconds"] = view.Rule.DurationSeconds
	}
	if patch.Priority != nil {
		out["priority"] = view.Rule.Priority
	}
	if patch.RateLimitMbps != nil {
		out["rate_limit_mbps"] = view.Rule.RateLimitMbps
	}
	if patch.Discipline != nil {
		out["discipline"] = view.Rule.QueueDiscipline
	}
	return out
}
