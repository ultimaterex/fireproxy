package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/sourceidentity"
	"sort"
	"strings"
)

var ErrScanControlsInvalid = errors.New("invalid scan policy control selection")
var ErrScanControlsConflict = errors.New("scan policy inputs changed or are read-only; reload and review again")
var ErrScanControlsUncertain = errors.New("scan policy control outcome unconfirmed; reload and inspect before another attempt")

type ScanTargetOverride struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	State    string `json:"state"`
	Writable bool   `json:"writable"`
}
type ScanPolicyControlsView struct {
	Context            ScanScopeView        `json:"context"`
	Scopes             []ScanTargetOverride `json:"scopes"`
	Revision           string               `json:"revision"`
	Omitted            int                  `json:"omitted"`
	MissingInventories []string             `json:"missing_inventories"`
	RuntimeOverride    *bool                `json:"runtime_override,omitempty"`
	RuntimeWritable    bool                 `json:"runtime_writable"`
}
type ScanTargetOverridePatch struct {
	Revision string `json:"revision"`
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	State    string `json:"state"`
}
type ScanRuntimePatch struct {
	Revision string `json:"revision"`
	Enabled  *bool  `json:"enabled"`
}
type ScanPolicyControlsUpdate struct {
	View      *ScanPolicyControlsView `json:"view,omitempty"`
	Changed   bool                    `json:"changed"`
	Attempted bool                    `json:"attempted"`
	Outcome   string                  `json:"outcome"`
	Before    *ScanPolicyControlsView `json:"-"`
}
type scanTargetRaw struct {
	view             ScanTargetOverride
	policy, override map[string]json.RawMessage
	collection       string
}
type scanControlsRead struct {
	base    scanScheduleRead
	view    ScanPolicyControlsView
	targets map[string]scanTargetRaw
	token   CaptureIdentityToken
}

func scanOverrideState(raw json.RawMessage, present bool) (string, bool, map[string]json.RawMessage) {
	if !present {
		return "unset", true, nil
	}
	object := protectionObject(raw)
	if object == nil {
		return "unknown", false, nil
	}
	state, exists := object["state"]
	if !exists {
		return "unknown", false, object
	}
	if bytes.Equal(bytes.TrimSpace(state), []byte("null")) {
		return "exclude", true, object
	}
	value := protectionBool(state)
	if value == nil {
		return "unknown", false, object
	}
	if *value {
		return "include", true, object
	}
	return "inherit", true, object
}
func parseScanTargets(root map[string]json.RawMessage) ([]ScanTargetOverride, map[string]scanTargetRaw, []string, int, error) {
	rows := []ScanTargetOverride{}
	targets := map[string]scanTargetRaw{}
	missing := []string{}
	omitted := 0
	add := func(kind, id, collection string, raw json.RawMessage) error {
		if !validProtectionScope(kind, id) || kind == "system" {
			omitted++
			return nil
		}
		key := protectionScopeKey(kind, id)
		if _, exists := targets[key]; exists {
			return ErrScanControlsConflict
		}
		row := protectionObject(raw)
		if row == nil {
			omitted++
			return nil
		}
		policy := protectionObject(row["policy"])
		state, writable, override := scanOverrideState(policy["weak_password_scan"], policy != nil && policy["weak_password_scan"] != nil)
		if policy == nil {
			state, writable = "unknown", false
		}
		label := boundedEventText(strings.TrimSpace(protectionText(row["name"])))
		if label == "" {
			label = boundedEventText(strings.TrimSpace(protectionText(row["bname"])))
		}
		if label == "" {
			label = id
		}
		view := ScanTargetOverride{Kind: kind, ID: id, Label: label, State: state, Writable: writable}
		targets[key] = scanTargetRaw{view: view, policy: policy, override: override, collection: collection}
		rows = append(rows, view)
		return nil
	}
	var hosts []json.RawMessage
	if raw, ok := root["hosts"]; !ok || string(raw) == "null" || json.Unmarshal(raw, &hosts) != nil {
		missing = append(missing, "devices")
	} else {
		for _, raw := range hosts {
			row := protectionObject(raw)
			mac, e := ParseMAC(protectionText(row["mac"]))
			if e != nil {
				omitted++
				continue
			}
			if e = add("device", mac, "hosts", raw); e != nil {
				return nil, nil, nil, 0, e
			}
		}
	}
	for _, collection := range []string{"networkProfiles", "tags"} {
		objects := protectionObject(root[collection])
		if objects == nil {
			missing = append(missing, collection)
			continue
		}
		kind := "network"
		if collection == "tags" {
			kind = "tag"
		}
		for id, raw := range objects {
			row := protectionObject(raw)
			reported := protectionText(row["uuid"])
			if kind == "tag" {
				reported = protectionText(row["uid"])
			}
			if reported != "" && reported != id {
				omitted++
				continue
			}
			if e := add(kind, id, collection, raw); e != nil {
				return nil, nil, nil, 0, e
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].ID < rows[j].ID
	})
	if len(rows) > 2048 {
		omitted += len(rows) - 2048
		rows = rows[:2048]
	}
	return rows, targets, missing, omitted, nil
}
func scanControlsCanonical(root map[string]json.RawMessage) []byte {
	_, targets, _, _, _ := parseScanTargets(root)
	policies := map[string]any{}
	for key, target := range targets {
		policies[key] = []any{target.view.Label, target.policy}
	}
	return scanScheduleCanonical([]any{root["policy"], root["timezone"], root["runtimeFeatures"], root["runtimeDynamicFeatures"], scanScheduleScopeInputs(root), policies})
}
func (s *Service) readScanPolicyControls(ctx context.Context) (scanControlsRead, error) {
	out := scanControlsRead{token: s.BeginCaptureIdentity()}
	base, e := s.readScanSchedule(ctx)
	if e != nil {
		return out, e
	}
	if !s.CaptureIdentityCurrent(out.token) {
		return out, ErrNotPaired
	}
	out.base = base
	rows, targets, missing, omitted, e := parseScanTargets(base.root)
	if e != nil {
		return out, e
	}
	out.targets = targets
	out.view = ScanPolicyControlsView{Context: scanScopeView(base), Scopes: rows, MissingInventories: missing, Omitted: omitted}
	for i := range out.view.Scopes {
		out.view.Scopes[i].Writable = out.view.Scopes[i].Writable && out.view.Context.Writable
	}
	runtime, dynamic := protectionObject(base.root["runtimeFeatures"]), protectionObject(base.root["runtimeDynamicFeatures"])
	effective := protectionBool(runtime["weak_password_scan"])
	overrideValid := true
	if raw, exists := dynamic["weak_password_scan"]; exists {
		var value string
		if json.Unmarshal(raw, &value) != nil || (value != "0" && value != "1") {
			overrideValid = false
		} else {
			enabled := value == "1"
			out.view.RuntimeOverride = &enabled
		}
	}
	out.view.RuntimeWritable = out.view.Context.Writable && effective != nil && overrideValid
	sum := sha256.Sum256(scanScheduleCanonical([]any{base.view.Revision, scanControlsCanonical(base.root)}))
	out.view.Revision = hex.EncodeToString(sum[:])
	return out, nil
}
func (s *Service) GetScanPolicyControls(ctx context.Context) (ScanPolicyControlsView, error) {
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	state, e := s.readScanPolicyControls(ctx)
	return state.view, e
}
func scanRootOverride(root map[string]json.RawMessage, target scanTargetRaw, value json.RawMessage) map[string]json.RawMessage {
	copy := map[string]json.RawMessage{}
	for key, raw := range root {
		copy[key] = raw
	}
	change := func(raw json.RawMessage) json.RawMessage {
		row := protectionObject(raw)
		policy := protectionObject(row["policy"])
		policy["weak_password_scan"] = value
		row["policy"], _ = json.Marshal(policy)
		encoded, _ := json.Marshal(row)
		return encoded
	}
	if target.collection == "hosts" {
		var rows []json.RawMessage
		_ = json.Unmarshal(copy["hosts"], &rows)
		for i, raw := range rows {
			row := protectionObject(raw)
			mac, _ := ParseMAC(protectionText(row["mac"]))
			if mac == target.view.ID {
				rows[i] = change(raw)
			}
		}
		copy["hosts"], _ = json.Marshal(rows)
	} else {
		rows := protectionObject(copy[target.collection])
		rows[target.view.ID] = change(rows[target.view.ID])
		copy[target.collection], _ = json.Marshal(rows)
	}
	return copy
}
func scanRootRuntime(root map[string]json.RawMessage, enabled bool) map[string]json.RawMessage {
	copy := map[string]json.RawMessage{}
	for key, raw := range root {
		copy[key] = raw
	}
	runtime, dynamic := protectionObject(copy["runtimeFeatures"]), protectionObject(copy["runtimeDynamicFeatures"])
	if dynamic == nil {
		dynamic = map[string]json.RawMessage{}
	}
	runtime["weak_password_scan"], _ = json.Marshal(enabled)
	flag := "0"
	if enabled {
		flag = "1"
	}
	dynamic["weak_password_scan"], _ = json.Marshal(flag)
	copy["runtimeFeatures"], _ = json.Marshal(runtime)
	copy["runtimeDynamicFeatures"], _ = json.Marshal(dynamic)
	return copy
}
func (s *Service) applyScanPolicyControl(ctx context.Context, before scanControlsRead, data map[string]any, target, outcome string, expectedRoot map[string]json.RawMessage) (ScanPolicyControlsUpdate, error) {
	result := ScanPolicyControlsUpdate{View: &before.view, Before: &before.view, Outcome: "not_attempted"}
	if !s.CaptureIdentityCurrent(before.token) {
		return result, ErrNotPaired
	}
	s.mu.Lock()
	creds, paired, e := s.vault.Load()
	digest, digestErr := sourceidentity.Digest(creds.Gid)
	if e != nil || !paired || creds.SymKey == "" || s.pairGeneration != before.base.generation || digestErr != nil || subtle.ConstantTimeCompare([]byte(digest), []byte(before.token.expected)) != 1 {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	s.scanSchedule.epoch++
	result.Attempted = true
	result.View = nil
	result.Outcome = "uncertain"
	kind := MTypeSet
	if data["item"] != "policy" {
		kind = MTypeCmd
	}
	raw, sendErr := s.send(ctx, creds, kind, data, target)
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrScanControlsUncertain
	}
	var ack struct {
		Code int `json:"code"`
	}
	if json.Unmarshal(raw, &ack) != nil || ack.Code != 200 {
		return result, ErrScanControlsUncertain
	}
	after, e := s.readScanPolicyControls(ctx)
	if e != nil || !s.CaptureIdentityCurrent(before.token) {
		return result, ErrScanControlsUncertain
	}
	if !bytes.Equal(scanControlsCanonical(expectedRoot), scanControlsCanonical(after.base.root)) {
		return result, ErrScanControlsUncertain
	}
	s.mu.Lock()
	if s.pairGeneration != before.base.generation {
		s.mu.Unlock()
		return result, ErrScanControlsUncertain
	}
	s.obsCache.Clear()
	s.features.Clear()
	s.mu.Unlock()
	result.View = &after.view
	result.Changed = true
	result.Outcome = outcome
	return result, nil
}
func (s *Service) UpdateScanTargetOverride(ctx context.Context, p ScanTargetOverridePatch) (ScanPolicyControlsUpdate, error) {
	result := ScanPolicyControlsUpdate{Outcome: "not_attempted"}
	if !ValidDoHRevision(p.Revision) || !validProtectionScope(p.Kind, p.ID) || p.Kind == "system" || (p.State != "include" && p.State != "inherit" && p.State != "exclude") {
		return result, ErrScanControlsInvalid
	}
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	before, e := s.readScanPolicyControls(ctx)
	if e != nil {
		return result, e
	}
	result.View = &before.view
	result.Before = &before.view
	target, exists := before.targets[protectionScopeKey(p.Kind, p.ID)]
	visible := false
	for _, row := range before.view.Scopes {
		if row.Kind == p.Kind && row.ID == p.ID {
			visible = row.Writable
		}
	}
	if !exists || !visible || before.view.Revision != p.Revision {
		return result, ErrScanControlsConflict
	}
	if target.view.State == p.State || (target.view.State == "unset" && p.State == "inherit") {
		result.Outcome = "unchanged"
		return result, nil
	}
	override := map[string]json.RawMessage{}
	for key, raw := range target.override {
		override[key] = raw
	}
	switch p.State {
	case "include":
		override["state"] = json.RawMessage(`true`)
	case "inherit":
		override["state"] = json.RawMessage(`false`)
	case "exclude":
		override["state"] = json.RawMessage(`null`)
	}
	value, _ := json.Marshal(override)
	expected := scanRootOverride(before.base.root, target, value)
	return s.applyScanPolicyControl(ctx, before, map[string]any{"item": "policy", "value": map[string]any{"weak_password_scan": override}}, protectionScopeTarget(p.Kind, p.ID), "stored_override_observed", expected)
}
func (s *Service) UpdateScanRuntime(ctx context.Context, p ScanRuntimePatch) (ScanPolicyControlsUpdate, error) {
	result := ScanPolicyControlsUpdate{Outcome: "not_attempted"}
	if !ValidDoHRevision(p.Revision) || p.Enabled == nil {
		return result, ErrScanControlsInvalid
	}
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	before, e := s.readScanPolicyControls(ctx)
	if e != nil {
		return result, e
	}
	result.View = &before.view
	result.Before = &before.view
	if !before.view.RuntimeWritable || before.view.Revision != p.Revision {
		return result, ErrScanControlsConflict
	}
	if before.view.RuntimeOverride != nil && *before.view.RuntimeOverride == *p.Enabled && before.view.Context.RuntimeEnabled != nil && *before.view.Context.RuntimeEnabled == *p.Enabled {
		result.Outcome = "unchanged"
		return result, nil
	}
	item := "disableFeature"
	if *p.Enabled {
		item = "enableFeature"
	}
	return s.applyScanPolicyControl(ctx, before, map[string]any{"item": item, "value": map[string]any{"featureName": "weak_password_scan"}}, "0.0.0.0", "reported_runtime_observed", scanRootRuntime(before.base.root, *p.Enabled))
}
