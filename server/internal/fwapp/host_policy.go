package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"
)

var ErrHostPolicyBaseline = errors.New("host policy baseline required")
var ErrHostPolicyConflict = errors.New("host policy conflict; source changed and no change was submitted; reload before editing")
var ErrHostPolicyUnavailable = errors.New("host policy preflight unavailable; no change was submitted")

var ErrHostPolicyUncertain = errors.New("host policy was submitted but its refreshed state could not be confirmed")

// HostPolicy is device-level host policy from init (not an allow/block rule).
type HostPolicy struct {
	reported     map[string]any
	Known        map[string]bool `json:"known"`
	MAC          string          `json:"mac"`
	Label        string          `json:"label,omitempty"`
	Monitor      bool            `json:"monitor"`
	Isolated     bool            `json:"isolated"`
	Emergency    bool            `json:"emergency"`
	Adblock      bool            `json:"adblock"`
	AdblockState string          `json:"adblock_state"`
	Family       bool            `json:"family"`
	Note         string          `json:"note,omitempty"`
	Tags         []string        `json:"tags,omitempty"`
}

// HostPolicyPatch is a partial set/policy write.
// Isolation maps to isolation.external; Emergency maps to acl inverted;
// Note maps to _note; Tags maps to group tag UIDs.
type HostPolicyPatch struct {
	Baseline  *HostPolicy `json:"baseline,omitempty"`
	Monitor   *bool       `json:"monitor,omitempty"`
	Isolation *bool       `json:"isolation,omitempty"`
	Emergency *bool       `json:"emergency,omitempty"`
	Adblock   *bool       `json:"adblock,omitempty"`
	Family    *bool       `json:"family,omitempty"`
	Note      *string     `json:"note,omitempty"`
	Tags      *[]string   `json:"tags,omitempty"`
}

func (p HostPolicyPatch) empty() bool {
	return p.Monitor == nil && p.Isolation == nil && p.Emergency == nil && p.Adblock == nil && p.Family == nil && p.Note == nil && p.Tags == nil
}

// LookupHostPolicy returns cached init-backed host flags. Unknown MAC defaults to monitor on.
func (s *Service) LookupHostPolicy(mac string) (HostPolicy, bool) {
	mac, err := ParseMAC(mac)
	if err != nil {
		return HostPolicy{}, false
	}
	snap, _, ok := s.RulesSnapshot()
	if ok {
		for _, h := range snap.Hosts {
			if h.MAC == mac {
				return h, true
			}
		}
	}
	return HostPolicy{MAC: mac, Monitor: true}, true
}

// ReadHostPolicy returns one owned cache/source snapshot. A forced read must
// never be replaced by a later observation arriving in the shared cache.
func (s *Service) ReadHostPolicy(ctx context.Context, mac string, force bool) (HostPolicy, error) {
	mac, err := ParseMAC(mac)
	if err != nil {
		return HostPolicy{}, err
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	s.mu.Unlock()
	if err != nil {
		return HostPolicy{}, err
	}
	if !paired || creds.SymKey == "" {
		return HostPolicy{}, ErrNotPaired
	}
	snap, _, ok := s.RulesSnapshot()
	if force || !ok {
		snap, err = s.RefreshRules(ctx)
		if err != nil {
			return HostPolicy{}, err
		}
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return HostPolicy{}, ErrNotPaired
	}
	for _, host := range snap.Hosts {
		if host.MAC == mac {
			return host, nil
		}
	}
	return HostPolicy{MAC: mac, Monitor: true}, nil
}

var hostPolicyMutation sync.Mutex

// SetHostPolicy confirms requested fields from fresh init, never an acknowledgement.
func (s *Service) SetHostPolicy(ctx context.Context, mac string, patch HostPolicyPatch) error {
	_, err := s.UpdateHostPolicy(ctx, mac, patch)
	return err
}

// UpdateHostPolicy returns the exact confirmed response, not a later cache lookup.
func (s *Service) UpdateHostPolicy(ctx context.Context, mac string, patch HostPolicyPatch) (HostPolicy, error) {
	hostPolicyMutation.Lock()
	defer hostPolicyMutation.Unlock()
	mac, err := ParseMAC(mac)
	if err != nil {
		return HostPolicy{}, err
	}
	if patch.empty() {
		return HostPolicy{}, fmt.Errorf("monitor, isolation, emergency, adblock, family, note, or tags required")
	}
	value := map[string]any{}
	if patch.Monitor != nil {
		value["monitor"] = *patch.Monitor
		if *patch.Monitor && patch.Emergency == nil {
			value["acl"] = true
		}
	}
	if patch.Isolation != nil {
		value["isolation"] = map[string]any{"external": *patch.Isolation}
	}
	if patch.Emergency != nil {
		value["acl"] = !*patch.Emergency
		if *patch.Emergency && patch.Monitor == nil {
			value["monitor"] = false
		}
	}
	if patch.Adblock != nil {
		value["adblock"] = *patch.Adblock
	}
	if patch.Family != nil {
		value["family"] = *patch.Family
	}
	if patch.Note != nil {
		value["_note"] = *patch.Note
	}
	if patch.Tags != nil {
		tags := *patch.Tags
		if tags == nil {
			tags = []string{}
		}
		value["tags"] = tags
	}
	if patch.Baseline == nil {
		return HostPolicy{}, ErrHostPolicyBaseline
	}
	baselineMAC, baselineErr := ParseMAC(patch.Baseline.MAC)
	if baselineErr != nil || baselineMAC != mac {
		return HostPolicy{}, ErrHostPolicyConflict
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	preflight, err := s.RefreshRules(ctx)
	if err != nil {
		return HostPolicy{}, ErrHostPolicyUnavailable
	}
	fresh := HostPolicy{}
	for _, host := range preflight.Hosts {
		if host.MAC == mac {
			fresh = host
			break
		}
	}
	if !hostPolicyBaselineMatches(fresh, *patch.Baseline, value) {
		return HostPolicy{}, ErrHostPolicyConflict
	}
	if _, err := s.sendSet(ctx, generation, mac, map[string]any{
		"item":  "policy",
		"value": value,
	}); err != nil {
		if errors.Is(err, ErrNotPaired) {
			return HostPolicy{}, ErrHostPolicyUnavailable
		}
		return HostPolicy{}, ErrHostPolicyUncertain
	}
	snap, err := s.RefreshRules(ctx)
	if err != nil {
		return HostPolicy{}, ErrHostPolicyUncertain
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return HostPolicy{}, ErrHostPolicyUncertain
	}
	for _, host := range snap.Hosts {
		if host.MAC == mac && hostPolicyMatches(host.reported, value) {
			return host, nil
		}
	}
	return HostPolicy{}, ErrHostPolicyUncertain
}

func applyHostPolicyPatch(hp HostPolicy, patch HostPolicyPatch) HostPolicy {
	if patch.Monitor != nil {
		hp.Monitor = *patch.Monitor
		if *patch.Monitor && patch.Emergency == nil {
			hp.Emergency = false
		}
	}
	if patch.Isolation != nil {
		hp.Isolated = *patch.Isolation
	}
	if patch.Emergency != nil {
		hp.Emergency = *patch.Emergency
		if *patch.Emergency && patch.Monitor == nil {
			hp.Monitor = false
		}
	}
	if patch.Adblock != nil {
		hp.Adblock = *patch.Adblock
	}
	if patch.Family != nil {
		hp.Family = *patch.Family
	}
	if patch.Note != nil {
		hp.Note = *patch.Note
	}
	if patch.Tags != nil {
		hp.Tags = append([]string(nil), *patch.Tags...)
	}
	return hp
}

// SetEmergency sends cmd policy:setDisableAll (box-wide rule bypass).
func (s *Service) SetEmergency(ctx context.Context, enabled bool, expireMinute int) error {
	if expireMinute < 0 {
		return fmt.Errorf("expireMinute must be >= 0")
	}
	flag := "off"
	if enabled {
		flag = "on"
	}
	if _, err := s.sendCmd(ctx, map[string]any{
		"item": "policy:setDisableAll",
		"value": map[string]any{
			"flag":         flag,
			"expireMinute": expireMinute,
		},
	}); err != nil {
		return err
	}
	_, err := s.RefreshRules(ctx)
	return err
}

func (s *Service) sendSet(ctx context.Context, generation uint64, target string, data map[string]any) (json.RawMessage, error) {
	if !s.secretsReady() {
		return nil, fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.pairGeneration {
		return nil, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil {
		return nil, err
	}
	if !ok || c.SymKey == "" {
		return nil, ErrNotPaired
	}
	raw, err := s.send(ctx, c, MTypeSet, data, target)
	if err != nil {
		s.lastPingOK = false
		s.lastPingAt = time.Now().UTC()
		s.state = "lan-down"
		s.lastErr = err.Error()
		return nil, err
	}
	s.lastPingOK = true
	s.lastPingAt = time.Now().UTC()
	s.state = "lan-ok"
	s.lastErr = ""
	return raw, nil
}

// Missing/null/malformed fields never confirm state. Tags are an unordered set.
func hostPolicyMatches(reported, requested map[string]any) bool {
	for key, want := range requested {
		got, present := reported[key]
		if !present {
			return false
		}
		if key == "isolation" {
			g, ok := got.(map[string]any)
			if !ok {
				return false
			}
			if !reflect.DeepEqual(g["external"], want.(map[string]any)["external"]) {
				return false
			}
		} else if key == "tags" {
			g, ok := got.([]any)
			if !ok {
				return false
			}
			w := want.([]string)
			if len(g) != len(w) {
				return false
			}
			counts := map[string]int{}
			for _, tag := range w {
				counts[tag]++
			}
			for _, tag := range g {
				id, ok := tag.(string)
				if !ok || counts[id] == 0 {
					return false
				}
				counts[id]--
			}
		} else if !reflect.DeepEqual(got, want) {
			return false
		}
	}
	return true
}

// Compare only fields the request changes, including coupled monitor/ACL effects.
// Unrelated policy fields and isolation.internal are neither compared nor written.
func hostPolicyBaselineMatches(fresh, baseline HostPolicy, requested map[string]any) bool {
	for key := range requested {
		field := key
		switch key {
		case "acl":
			field = "emergency"
		case "_note":
			field = "note"
		}
		if !fresh.Known[field] || !baseline.Known[field] {
			return false
		}
		switch field {
		case "monitor":
			if fresh.Monitor != baseline.Monitor {
				return false
			}
		case "emergency":
			if fresh.Emergency != baseline.Emergency {
				return false
			}
		case "isolation":
			if fresh.Isolated != baseline.Isolated {
				return false
			}
		case "adblock":
			if fresh.Adblock != baseline.Adblock {
				return false
			}
		case "family":
			if fresh.Family != baseline.Family {
				return false
			}
		case "note":
			if fresh.Note != baseline.Note {
				return false
			}
		case "tags":
			if len(fresh.Tags) != len(baseline.Tags) {
				return false
			}
			counts := map[string]int{}
			for _, tag := range fresh.Tags {
				counts[tag]++
			}
			for _, tag := range baseline.Tags {
				if counts[tag] == 0 {
					return false
				}
				counts[tag]--
			}
		}
	}
	return true
}
