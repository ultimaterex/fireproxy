package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

var ErrScanScheduleInvalid = errors.New("invalid weekly scan schedule; weekday, hour and minute are required")
var ErrScanScheduleUnavailable = errors.New("scan schedule observations unavailable")
var ErrScanScheduleConflict = errors.New("scan schedule or reported scope inputs changed; reload and review again")
var ErrScanScheduleUncertain = errors.New("stored scan schedule could not be confirmed; reload before any further attempt; do not automatically retry")

type WeeklyScanSchedule struct {
	Weekday int `json:"weekday"`
	Hour    int `json:"hour"`
	Minute  int `json:"minute"`
}
type ScanScheduleView struct {
	Cron               string              `json:"cron,omitempty"`
	Schedule           *WeeklyScanSchedule `json:"schedule,omitempty"`
	Timezone           string              `json:"timezone,omitempty"`
	DefaultInclusion   *bool               `json:"default_inclusion,omitempty"`
	IncludeVPNNetworks *bool               `json:"include_vpn_networks,omitempty"`
	RuntimeEnabled     *bool               `json:"runtime_enabled,omitempty"`
	Writable           bool                `json:"writable"`
	Revision           string              `json:"revision"`
	ScopeCoverage      string              `json:"scope_coverage"`
	Limitations        []string            `json:"limitations"`
	ReadAt             string              `json:"read_at"`
}
type ScanSchedulePatch struct {
	Revision string `json:"revision"`
	Weekday  *int   `json:"weekday"`
	Hour     *int   `json:"hour"`
	Minute   *int   `json:"minute"`
}
type ScanScheduleUpdate struct {
	View      *ScanScheduleView `json:"view,omitempty"`
	Changed   bool              `json:"changed"`
	Attempted bool              `json:"attempted"`
	Outcome   string            `json:"outcome"`
	Before    *ScanScheduleView `json:"-"`
}
type scanScheduleState struct {
	mu    sync.Mutex
	epoch uint64
}
type scanScheduleRead struct {
	root       map[string]json.RawMessage
	view       ScanScheduleView
	policy     map[string]json.RawMessage
	scope      []byte
	generation uint64
}

func parseWeeklyScanSchedule(cron string) *WeeklyScanSchedule {
	fields := strings.Fields(cron)
	if len(fields) == 6 && fields[0] == "0" {
		fields = fields[1:]
	}
	if len(fields) != 5 || fields[2] != "*" || fields[3] != "*" {
		return nil
	}
	for _, field := range []string{fields[0], fields[1], fields[4]} {
		for _, digit := range field {
			if digit < '0' || digit > '9' {
				return nil
			}
		}
	}
	minute, e1 := strconv.Atoi(fields[0])
	hour, e2 := strconv.Atoi(fields[1])
	weekday, e3 := strconv.Atoi(fields[4])
	if e1 != nil || e2 != nil || e3 != nil || minute < 0 || minute > 59 || hour < 0 || hour > 23 || weekday < 0 || weekday > 6 {
		return nil
	}
	return &WeeklyScanSchedule{Weekday: weekday, Hour: hour, Minute: minute}
}
func scanScheduleCanonical(value any) []byte {
	raw, _ := json.Marshal(value)
	var normalized any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&normalized) != nil {
		return nil
	}
	out, _ := json.Marshal(normalized)
	return out
}
func scanScheduleProjectRow(raw json.RawMessage) map[string]json.RawMessage {
	row := protectionObject(raw)
	if row == nil {
		return map[string]json.RawMessage{"unknown": raw}
	}
	out := map[string]json.RawMessage{}
	for _, key := range []string{"mac", "uid", "uuid", "intf", "intf_uuid", "type", "active", "state", "tags", "userTags", "deviceTags", "ssidTags", "tag_ids", "user_tag_ids", "device_tag_ids", "ssid_tag_ids", "ipv4Subnets", "ipv6Subnets"} {
		if value, ok := row[key]; ok {
			out[key] = value
		}
	}
	policy := protectionObject(row["policy"])
	selected := map[string]json.RawMessage{}
	for _, key := range []string{"weak_password_scan", "tags", "userTags", "deviceTags", "ssidTags"} {
		if value, ok := policy[key]; ok {
			selected[key] = value
		}
	}
	if len(selected) > 0 {
		encoded, _ := json.Marshal(selected)
		out["policy"] = encoded
	}
	return out
}
func scanScheduleScopeInputs(root map[string]json.RawMessage) []byte {
	projection := map[string]any{}
	for _, key := range []string{"hosts", "networkProfiles", "tags", "userTags", "deviceTags", "ssidTags"} {
		raw, exists := root[key]
		if !exists {
			projection[key] = nil
			continue
		}
		var rows []json.RawMessage
		if key == "hosts" && string(raw) != "null" && json.Unmarshal(raw, &rows) == nil {
			projected := []string{}
			for _, row := range rows {
				projected = append(projected, string(scanScheduleCanonical(scanScheduleProjectRow(row))))
			}
			sort.Strings(projected)
			projection[key] = projected
			continue
		}
		objects := protectionObject(raw)
		if objects == nil {
			projection[key] = raw
			continue
		}
		projected := map[string]any{}
		for id, row := range objects {
			projected[id] = scanScheduleProjectRow(row)
		}
		projection[key] = projected
	}
	// Membership is dynamic and init is not a complete target plan. Bind other
	// reported identity input bytes if present without exposing them in the DTO.
	if raw, exists := root["identities"]; exists {
		projection["identities"] = raw
	}
	return scanScheduleCanonical(projection)
}

// Caller holds scanSchedule.mu, including during readback, to bind the local
// revision epoch and serialize edits without replaying ambiguous submissions.
func (s *Service) readScanSchedule(ctx context.Context) (scanScheduleRead, error) {
	out := scanScheduleRead{view: ScanScheduleView{ScopeCoverage: "reported_inputs_only", Limitations: []string{
		"This edits only an existing stored weekly schedule. Stored readback does not prove asynchronous scheduler activation or execution; the router can later revert a rejected policy.",
		"Default target inclusion, VPN inclusion, runtime feature state and scoped policies are independent observations and are not changed by this editor.",
		"Targets are resolved dynamically from network, group, device and VPN inputs at execution time. Reported init inputs are not a complete target plan or guaranteed target count.",
	}}}
	if !s.secretsReady() {
		return out, ErrScanScheduleUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return out, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return out, ErrScanScheduleUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return out, ErrScanScheduleUnavailable
	}
	root := protectionObject(data)
	if root == nil {
		return out, ErrScanScheduleUnavailable
	}
	out.root = root
	policy := protectionObject(root["policy"])
	out.policy = protectionObject(policy["weak_password_scan"])
	if out.policy != nil {
		out.view.DefaultInclusion = protectionBool(out.policy["state"])
		out.view.IncludeVPNNetworks = protectionBool(out.policy["includeVPNNetworks"])
		cron := protectionText(out.policy["cron"])
		printable := true
		for _, r := range cron {
			if r < 32 || r > 126 {
				printable = false
			}
		}
		if len(cron) > 0 && len(cron) <= 256 && printable {
			out.view.Cron = cron
			out.view.Schedule = parseWeeklyScanSchedule(cron)
		}
	}
	timezone := protectionText(root["timezone"])
	if timezone != "" && timezone != "Local" && len(timezone) <= 128 {
		if _, err := time.LoadLocation(timezone); err == nil {
			out.view.Timezone = timezone
		}
	}
	runtime, dynamic := protectionObject(root["runtimeFeatures"]), protectionObject(root["runtimeDynamicFeatures"])
	out.view.RuntimeEnabled = protectionRuntimeFeature(runtime, dynamic, "weak_password_scan")
	out.scope = scanScheduleCanonical([]any{scanScheduleScopeInputs(root), root["timezone"], runtime["weak_password_scan"], dynamic["weak_password_scan"]})
	out.view.Writable = out.policy != nil && out.view.Cron != "" && out.view.Timezone != ""
	stable := scanScheduleCanonical([]any{generation, s.scanSchedule.epoch, out.policy, out.scope})
	sum := sha256.Sum256(stable)
	out.view.Revision = hex.EncodeToString(sum[:])
	out.generation = generation
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return out, ErrNotPaired
	}
	out.view.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
	return out, nil
}
func (s *Service) GetScanSchedule(ctx context.Context) (ScanScheduleView, error) {
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	state, err := s.readScanSchedule(ctx)
	return state.view, err
}

func (s *Service) UpdateScanSchedule(ctx context.Context, patch ScanSchedulePatch) (ScanScheduleUpdate, error) {
	result := ScanScheduleUpdate{Outcome: "not_attempted"}
	if !ValidDoHRevision(patch.Revision) || patch.Weekday == nil || patch.Hour == nil || patch.Minute == nil || *patch.Weekday < 0 || *patch.Weekday > 6 || *patch.Hour < 0 || *patch.Hour > 23 || *patch.Minute < 0 || *patch.Minute > 59 {
		return result, ErrScanScheduleInvalid
	}
	schedule := WeeklyScanSchedule{Weekday: *patch.Weekday, Hour: *patch.Hour, Minute: *patch.Minute}
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	state, err := s.readScanSchedule(ctx)
	if err != nil {
		return result, err
	}
	result.View = &state.view
	before := state.view
	result.Before = &before
	if !state.view.Writable || state.view.Revision != patch.Revision {
		return result, ErrScanScheduleConflict
	}
	if state.view.Schedule != nil && *state.view.Schedule == schedule {
		result.Outcome = "unchanged"
		return result, nil
	}
	cron := fmt.Sprintf("%d %d * * %d", schedule.Minute, schedule.Hour, schedule.Weekday)
	encoded, _ := json.Marshal(cron)
	state.policy["cron"] = encoded
	expected := scanScheduleCanonical(state.policy)
	s.mu.Lock()
	if s.pairGeneration != state.generation {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	s.scanSchedule.epoch++
	result.Attempted = true
	result.Outcome = "uncertain"
	result.View = nil
	raw, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "policy", "value": map[string]any{"weak_password_scan": state.policy}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrScanScheduleUncertain
	}
	// SET acknowledgement alone says nothing about asynchronous CronJob apply.
	var envelope struct {
		Code int `json:"code"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Code != 200 {
		return result, ErrScanScheduleUncertain
	}
	after, err := s.readScanSchedule(ctx)
	if err != nil {
		return result, ErrScanScheduleUncertain
	}
	if after.generation != state.generation {
		return result, ErrNotPaired
	}
	if !bytes.Equal(expected, scanScheduleCanonical(after.policy)) || !bytes.Equal(state.scope, after.scope) || after.view.Schedule == nil || *after.view.Schedule != schedule || after.view.Timezone != state.view.Timezone {
		return result, ErrScanScheduleUncertain
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	if !changed {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	result.View = &after.view
	result.Changed = true
	result.Outcome = "stored_schedule_observed"
	return result, nil
}

func ScanScheduleHistory(view ScanScheduleView) map[string]any {
	return map[string]any{"cron": view.Cron, "timezone": view.Timezone}
}
