package fwapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
)

var ErrScanScopeInvalid = errors.New("both default inclusion and VPN inclusion booleans and a revision are required")
var ErrScanScopeConflict = errors.New("scan selection inputs changed or are read-only; reload and review again")
var ErrScanScopeUncertain = errors.New("stored scan selection was not confirmed; reload and inspect before another attempt")

type ScanScopeView ScanScheduleView
type ScanScopePatch struct {
	Revision           string `json:"revision"`
	DefaultInclusion   *bool  `json:"default_inclusion"`
	IncludeVPNNetworks *bool  `json:"include_vpn_networks"`
}
type ScanScopeUpdate struct {
	View      *ScanScopeView `json:"view,omitempty"`
	Changed   bool           `json:"changed"`
	Attempted bool           `json:"attempted"`
	Outcome   string         `json:"outcome"`
	Before    *ScanScopeView `json:"-"`
}

func scanScopeView(state scanScheduleRead) ScanScopeView {
	v := ScanScopeView(state.view)
	v.Writable = v.Writable && v.Schedule != nil && v.DefaultInclusion != nil && v.IncludeVPNNetworks != nil
	v.Limitations = []string{"Changes only existing global default inclusion and VPN-network inclusion used by scheduled and whole-system requests; the stored recurrence, independent runtime gate and scoped policies are preserved.", "Global default exclusion does not disable scans: network, group or device policies can still select targets. VPN inclusion can expand the dynamically resolved target population.", "Loading issues no manual scan command. Scheduled scans may run when due and can generate service discovery and authentication attempts. Stored readback does not prove asynchronous activation, actual recipients or execution; source rollback remains possible."}
	return v
}
func (s *Service) GetScanScope(ctx context.Context) (ScanScopeView, error) {
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	state, e := s.readScanSchedule(ctx)
	return scanScopeView(state), e
}
func (s *Service) UpdateScanScope(ctx context.Context, p ScanScopePatch) (ScanScopeUpdate, error) {
	result := ScanScopeUpdate{Outcome: "not_attempted"}
	if !ValidDoHRevision(p.Revision) || p.DefaultInclusion == nil || p.IncludeVPNNetworks == nil {
		return result, ErrScanScopeInvalid
	}
	s.scanSchedule.mu.Lock()
	defer s.scanSchedule.mu.Unlock()
	before, e := s.readScanSchedule(ctx)
	if e != nil {
		return result, e
	}
	view := scanScopeView(before)
	result.View = &view
	result.Before = &view
	if !view.Writable || view.Revision != p.Revision {
		return result, ErrScanScopeConflict
	}
	if *view.DefaultInclusion == *p.DefaultInclusion && *view.IncludeVPNNetworks == *p.IncludeVPNNetworks {
		result.Outcome = "unchanged"
		return result, nil
	}
	before.policy["state"], _ = json.Marshal(*p.DefaultInclusion)
	before.policy["includeVPNNetworks"], _ = json.Marshal(*p.IncludeVPNNetworks)
	expected := scanScheduleCanonical(before.policy)
	s.mu.Lock()
	if s.pairGeneration != before.generation {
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
	raw, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "policy", "value": map[string]any{"weak_password_scan": before.policy}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrScanScopeUncertain
	}
	var ack struct {
		Code int `json:"code"`
	}
	if json.Unmarshal(raw, &ack) != nil || ack.Code != 200 {
		return result, ErrScanScopeUncertain
	}
	after, e := s.readScanSchedule(ctx)
	if e != nil {
		return result, ErrScanScopeUncertain
	}
	if after.generation != before.generation {
		return result, ErrNotPaired
	}
	if !bytes.Equal(expected, scanScheduleCanonical(after.policy)) || !bytes.Equal(before.scope, after.scope) {
		return result, ErrScanScopeUncertain
	}
	afterView := scanScopeView(after)
	if !afterView.Writable || afterView.DefaultInclusion == nil || *afterView.DefaultInclusion != *p.DefaultInclusion || afterView.IncludeVPNNetworks == nil || *afterView.IncludeVPNNetworks != *p.IncludeVPNNetworks {
		return result, ErrScanScopeUncertain
	}
	s.mu.Lock()
	changed := s.pairGeneration != before.generation
	if !changed {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	result.View = &afterView
	result.Changed = true
	result.Outcome = "stored_scope_observed"
	return result, nil
}
func ScanScopeHistory(v ScanScopeView) map[string]any {
	return map[string]any{"default_inclusion": v.DefaultInclusion, "include_vpn_networks": v.IncludeVPNNetworks}
}
