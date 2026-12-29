package fwapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrScanManagementInvalid = errors.New("invalid scan action or reviewed device")
var ErrScanManagementUnavailable = errors.New("scan management observations unavailable")
var ErrScanManagementConflict = errors.New("scan review expired, was consumed, or changed; reload and review again")
var ErrScanManagementUncertain = errors.New("scan request outcome uncertain; inspect observations before reviewing another request; do not automatically retry")

const scanReviewTTL = 5 * time.Minute

type ScanManagementDevice struct {
	MAC   string `json:"mac"`
	Label string `json:"label"`
}
type ScanManagementView struct {
	Devices         []ScanManagementDevice `json:"devices"`
	Snapshot        *PassiveScan           `json:"snapshot"`
	ReviewToken     string                 `json:"review_token,omitempty"`
	ReviewExpiresAt string                 `json:"review_expires_at,omitempty"`
	Coverage        string                 `json:"coverage"`
	StopScope       string                 `json:"stop_scope"`
}
type ScanManagementRequest struct {
	Action      string `json:"action"`
	Target      string `json:"target,omitempty"`
	ReviewToken string `json:"review_token"`
}
type ScanManagementResult struct {
	Action    string       `json:"action"`
	Scope     string       `json:"scope"`
	Outcome   string       `json:"outcome"`
	Snapshot  *PassiveScan `json:"snapshot,omitempty"`
	Attempted bool         `json:"attempted"`
}
type scanManagementState struct {
	mu      sync.Mutex
	reviews map[string]scanReview
}
type scanReview struct {
	revision   string
	generation uint64
	expires    time.Time
}
type scanManagementRead struct {
	view       ScanManagementView
	revision   string
	generation uint64
	maxTaskTS  float64
	active     bool
}

func (s *Service) readScanManagement(ctx context.Context) (scanManagementRead, error) {
	out := scanManagementRead{view: ScanManagementView{Devices: []ScanManagementDevice{}, Coverage: "latest_reported_task_only", StopScope: "all_queued_and_scanning_tasks"}}
	if !s.secretsReady() {
		return out, ErrScanManagementUnavailable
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
		return out, ErrScanManagementUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return out, ErrScanManagementUnavailable
	}
	root := protectionObject(data)
	if root == nil {
		return out, ErrScanManagementUnavailable
	}
	var hosts []struct {
		MAC   string `json:"mac"`
		Name  string `json:"name"`
		BName string `json:"bname"`
	}
	if string(root["hosts"]) == "null" || json.Unmarshal(root["hosts"], &hosts) != nil || len(hosts) > 10000 {
		return out, ErrScanManagementUnavailable
	}
	seen := map[string]bool{}
	for _, host := range hosts {
		mac, err := ParseMAC(host.MAC)
		if err != nil || seen[mac] {
			return out, ErrScanManagementUnavailable
		}
		seen[mac] = true
		label := strings.TrimSpace(host.Name)
		if label == "" {
			label = strings.TrimSpace(host.BName)
		}
		if len(label) > 256 {
			label = mac
		}
		if label == "" {
			label = mac
		}
		out.view.Devices = append(out.view.Devices, ScanManagementDevice{MAC: mac, Label: label})
	}
	sort.Slice(out.view.Devices, func(i, j int) bool { return out.view.Devices[i].MAC < out.view.Devices[j].MAC })
	// No stored scan result is normal before the first scan. Absence remains
	// unknown, never global idle; the source start command has its own busy guard.
	// An explicitly present malformed object/tasks field must not become absence.
	var scan map[string]json.RawMessage
	var tasks map[string]json.RawMessage
	if rawScan, exists := root["weakPasswordScanResult"]; exists {
		scan = protectionObject(rawScan)
		if scan == nil {
			return out, ErrScanManagementUnavailable
		}
		if rawTasks, exists := scan["tasks"]; exists {
			tasks = protectionObject(rawTasks)
			if tasks == nil {
				return out, ErrScanManagementUnavailable
			}
		}
	}
	// Reject unknown/malformed lifecycle data before offering an operation. Init is
	// latest-only, so even a known idle latest task cannot establish global idle.
	for _, rawTask := range tasks {
		task := protectionObject(rawTask)
		if task == nil {
			return out, ErrScanManagementUnavailable
		}
		ts := protectionTimestamp(task["ts"])
		state := protectionEnum(task["state"], "queued", "scanning", "complete", "stopped")
		if ts == nil || state == "" {
			return out, ErrScanManagementUnavailable
		}
		if *ts > out.maxTaskTS {
			out.maxTaskTS = *ts
		}
		out.active = out.active || state == "queued" || state == "scanning"
	}
	out.view.Snapshot = parsePassiveScan(root["weakPasswordScanResult"])
	// Bind a review to the actual latest lifecycle/results and known device
	// identity/labels. Do not bind constantly changing unrelated init telemetry.
	stable, _ := json.Marshal([]any{generation, out.view.Devices, scan})
	sum := sha256.Sum256(stable)
	out.revision = hex.EncodeToString(sum[:])
	out.generation = generation
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return out, ErrNotPaired
	}
	return out, nil
}

// GetScanManagement reads normal init only. The specialized tasks getter is not
// used because it updates upstream running status when tasks are absent.
func (s *Service) GetScanManagement(ctx context.Context) (ScanManagementView, error) {
	s.scanManagement.mu.Lock()
	defer s.scanManagement.mu.Unlock()
	state, err := s.readScanManagement(ctx)
	if err != nil {
		return state.view, err
	}
	now := time.Now()
	if s.scanManagement.reviews == nil {
		s.scanManagement.reviews = map[string]scanReview{}
	}
	for token, review := range s.scanManagement.reviews {
		if now.After(review.expires) {
			delete(s.scanManagement.reviews, token)
		}
	}
	if len(s.scanManagement.reviews) >= 128 {
		return state.view, ErrScanManagementUnavailable
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return state.view, ErrScanManagementUnavailable
	}
	token := hex.EncodeToString(random[:])
	expires := now.Add(scanReviewTTL)
	s.scanManagement.reviews[token] = scanReview{revision: state.revision, generation: state.generation, expires: expires}
	state.view.ReviewToken = token
	state.view.ReviewExpiresAt = expires.UTC().Format(time.RFC3339Nano)
	return state.view, nil
}

func (s *Service) ManageScan(ctx context.Context, request ScanManagementRequest) (ScanManagementResult, error) {
	result := ScanManagementResult{Action: request.Action, Outcome: "not_attempted"}
	switch request.Action {
	case "start":
		mac, err := ParseMAC(request.Target)
		if err != nil || mac != request.Target {
			return result, ErrScanManagementInvalid
		}
		result.Scope = "single_host"
	case "stop_all":
		if request.Target != "" {
			return result, ErrScanManagementInvalid
		}
		result.Scope = "all_queued_and_scanning_tasks"
	default:
		return result, ErrScanManagementInvalid
	}
	if !ValidDoHRevision(request.ReviewToken) {
		return result, ErrScanManagementInvalid
	}
	s.scanManagement.mu.Lock()
	defer s.scanManagement.mu.Unlock()
	review, exists := s.scanManagement.reviews[request.ReviewToken]
	// Consume before any preflight/network call. Concurrent submits and replay can
	// never issue a second command, including after an ambiguous transport error.
	delete(s.scanManagement.reviews, request.ReviewToken)
	if !exists || time.Now().After(review.expires) {
		return result, ErrScanManagementConflict
	}
	state, err := s.readScanManagement(ctx)
	if err != nil {
		return result, err
	}

	if state.revision != review.revision || state.generation != review.generation {
		return result, ErrScanManagementConflict
	}
	if request.Action == "start" {
		known := false
		for _, host := range state.view.Devices {
			known = known || host.MAC == request.Target
		}
		if !known {
			return result, ErrScanManagementInvalid
		}
		if state.active {
			return result, ErrScanManagementConflict
		}
	}
	item := "stopWeakPasswordScanTask"
	value := map[string]any{}
	if request.Action == "start" {
		item = "scheduleWeakPasswordScanTask"
		value = map[string]any{"type": "host", "target": request.Target}
	}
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
	// Any submitted operation invalidates all other reviews of the prior state.
	s.scanManagement.reviews = map[string]scanReview{}
	// Never present the preflight observation as the operation's result.
	result.Snapshot = nil
	result.Attempted = true
	result.Outcome = "uncertain"
	raw, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{"item": item, "value": value}, "0.0.0.0")
	s.mu.Unlock()
	finish := func(outcomeErr error) (ScanManagementResult, error) {
		s.mu.Lock()
		changed := s.pairGeneration != state.generation
		s.mu.Unlock()
		if changed {
			result.Snapshot = nil
			result.Outcome = "uncertain"
			return result, ErrNotPaired
		}
		return result, outcomeErr
	}
	if sendErr != nil {
		return finish(ErrScanManagementUncertain)
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return finish(ErrScanManagementUncertain)
	}
	root := protectionObject(data)
	if root == nil {
		return finish(ErrScanManagementUncertain)
	}
	result.Snapshot = parsePassiveScan(data)
	if request.Action == "start" {
		task := protectionObject(protectionObject(root["tasks"])[request.Target])
		ts := protectionTimestamp(task["ts"])
		stateName := protectionEnum(task["state"], "queued", "scanning")
		// Compare source timestamps, not the server wall clock. No upstream operation
		// ID exists, so this observes a new matching task without proving ownership.
		if ts != nil && *ts > state.maxTaskTS && stateName != "" {
			result.Outcome = "new_matching_task_observed"
			return finish(nil)
		}
	}
	// Global stop's latest-only reply cannot prove all queued/scanning jobs have
	// stopped. Never convert a stopped latest task into global completion.
	return finish(ErrScanManagementUncertain)
}
