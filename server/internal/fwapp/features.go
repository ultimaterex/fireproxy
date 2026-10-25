package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type featureMeta struct {
	ID      string
	Label   string
	Confirm bool
}

var curatedFeatures = []featureMeta{
	{ID: "adblock", Label: "Ad block"},
	{ID: "safe_search", Label: "Safe search"},
	{ID: "family_protect", Label: "Family protect", Confirm: true},
	{ID: "unbound", Label: "Unbound", Confirm: true},
	{ID: "doh", Label: "DNS over HTTPS", Confirm: true},
}

var writableFeatureIDs = func() map[string]struct{} {
	ids := make(map[string]struct{}, len(curatedFeatures))
	for _, meta := range curatedFeatures {
		ids[meta.ID] = struct{}{}
	}
	return ids
}()

// Feature is one curated Firewalla feature.
type Feature struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
	Known    bool   `json:"known"`
	Source   string `json:"source,omitempty"`
	Writable bool   `json:"writable"`
	Confirm  bool   `json:"confirm"`
}

// DNSPosture is the read-only DNS state exposed by the init response.
type DNSPosture struct {
	UnboundKnown   bool     `json:"unbound_known"`
	DoHKnown       bool     `json:"doh_known"`
	UnboundEnabled bool     `json:"unbound_enabled"`
	DoHEnabled     bool     `json:"doh_enabled"`
	DoHSelected    []string `json:"doh_selected"`
	DoHAll         []string `json:"doh_all"`
	UnboundSummary string   `json:"unbound_summary"`
	ConfigWritable bool     `json:"config_writable"`
}

// FeaturesView is the curated feature list and DNS posture with service status.
type FeaturesView struct {
	Status   Status     `json:"status"`
	Features []Feature  `json:"features"`
	DNS      DNSPosture `json:"dns"`
}

type rawInitFeatures struct {
	RuntimeFeatures        map[string]json.RawMessage `json:"runtimeFeatures"`
	RuntimeDynamicFeatures map[string]json.RawMessage `json:"runtimeDynamicFeatures"`
	DoHConfig              struct {
		AllServers      []string `json:"allServers"`
		SelectedServers []string `json:"selectedServers"`
	} `json:"dohConfig"`
	UnboundConfig struct {
		VPNClient *struct {
			State *bool `json:"state"`
		} `json:"vpnClient"`
	} `json:"unboundConfig"`
}

// ParseInitFeatures normalizes a full or unwrapped init response.
func ParseInitFeatures(raw []byte) (FeaturesView, error) {
	data, err := unwrapInitData(raw)
	if err != nil {
		return FeaturesView{}, err
	}
	var root rawInitFeatures
	if err := json.Unmarshal(data, &root); err != nil {
		return FeaturesView{}, fmt.Errorf("fwapp: parse init features: %w", err)
	}

	features := make([]Feature, 0, len(curatedFeatures))
	enabledByID := make(map[string]bool, len(curatedFeatures))
	knownByID := make(map[string]bool, len(curatedFeatures))
	for _, meta := range curatedFeatures {
		enabled, ok := runtimeFeatureBool(root.RuntimeFeatures[meta.ID])
		source := "runtime"
		if !ok {
			source = "dynamic"
			switch strings.TrimSpace(string(root.RuntimeDynamicFeatures[meta.ID])) {
			case `"1"`:
				enabled, ok = true, true
			case `"0"`:
				enabled, ok = false, true
			}
		}
		if !ok {
			source = ""
		}
		enabledByID[meta.ID] = enabled
		knownByID[meta.ID] = ok
		features = append(features, Feature{
			ID:      meta.ID,
			Label:   meta.Label,
			Enabled: enabled,
			Known:   ok,
			Source:  source,
			Confirm: meta.Confirm,
		})
	}

	unboundSummary := "unknown"
	if knownByID["unbound"] {
		unboundSummary = "off"
	}
	if knownByID["unbound"] && enabledByID["unbound"] {
		unboundSummary = "on"
	}
	if root.UnboundConfig.VPNClient != nil {
		vpnState := "unknown"
		if root.UnboundConfig.VPNClient.State != nil {
			vpnState = "off"
		}
		if root.UnboundConfig.VPNClient.State != nil && *root.UnboundConfig.VPNClient.State {
			vpnState = "on"
		}
		unboundSummary += " · vpnClient " + vpnState
	}

	return FeaturesView{
		Features: features,
		DNS: DNSPosture{
			UnboundKnown:   knownByID["unbound"],
			DoHKnown:       knownByID["doh"],
			UnboundEnabled: enabledByID["unbound"],
			DoHEnabled:     enabledByID["doh"],
			DoHSelected:    append([]string(nil), root.DoHConfig.SelectedServers...),
			DoHAll:         append([]string(nil), root.DoHConfig.AllServers...),
			UnboundSummary: unboundSummary,
			ConfigWritable: false,
		},
	}, nil
}

func runtimeFeatureBool(raw json.RawMessage) (bool, bool) {
	switch strings.TrimSpace(string(raw)) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

// FeaturesCache holds the last successful init-backed features view.
type FeaturesCache struct {
	mu          sync.Mutex
	view        FeaturesView
	refreshedAt time.Time
	ok          bool
}

func (c *FeaturesCache) Set(view FeaturesView, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.view = cloneFeaturesView(view)
	c.refreshedAt = at
	c.ok = true
}

func (c *FeaturesCache) Get() (FeaturesView, time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ok {
		return FeaturesView{}, time.Time{}, false
	}
	return cloneFeaturesView(c.view), c.refreshedAt, true
}

func (c *FeaturesCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.view = FeaturesView{}
	c.refreshedAt = time.Time{}
	c.ok = false
}

func cloneFeaturesView(in FeaturesView) FeaturesView {
	out := in
	out.Features = append([]Feature(nil), in.Features...)
	out.DNS.DoHSelected = append([]string(nil), in.DNS.DoHSelected...)
	out.DNS.DoHAll = append([]string(nil), in.DNS.DoHAll...)
	return out
}

// ListFeatures returns curated state without contacting LAN when unpaired.
func (s *Service) ListFeatures(ctx context.Context) (FeaturesView, error) {
	status := s.Status()
	if !status.Paired {
		return FeaturesView{
			Status:   status,
			Features: defaultFeatureRows(),
			DNS:      DNSPosture{UnboundSummary: "unknown"},
		}, nil
	}
	// Persisted observatory data may be warm after restart while feature state
	// has not been loaded yet. A normal EnsureInit would skip that fetch.
	_, _, haveFeatures := s.features.Get()
	var err error
	if haveFeatures {
		err = s.EnsureInit(ctx)
	} else {
		err = s.refreshInitForced(ctx)
	}
	if err != nil {
		return FeaturesView{Status: s.Status()}, err
	}
	view, _, ok := s.features.Get()
	if !ok {
		return FeaturesView{Status: s.Status()}, fmt.Errorf("fwapp: features cache empty after init")
	}
	view.Status = s.Status()
	writable := view.Status.State == "lan-ok"
	for i := range view.Features {
		view.Features[i].Writable = writable && view.Features[i].Known
	}
	return view, nil
}

func (s *Service) RefreshFeatures(ctx context.Context) (FeaturesView, error) {
	views, err := s.fetchAndApplyInitViews(ctx)
	view := views.features
	view.Status = s.Status()
	if err != nil {
		return FeaturesView{Status: view.Status}, err
	}
	for i := range view.Features {
		view.Features[i].Writable = view.Status.State == "lan-ok" && view.Features[i].Known
	}
	return view, nil
}

// SetFeature toggles one allowlisted feature and refreshes init state.
var featureMutation sync.Mutex
var ErrFeatureUnknown = errors.New("feature state is not reported; reload before changing it")
var ErrFeatureConflict = errors.New("feature state changed; reload features before applying again")
var ErrFeatureUncertain = errors.New("feature change could not be confirmed; reload before another action")

func (s *Service) SetFeature(ctx context.Context, id string, enabled, baseline bool) (FeaturesView, error) {
	featureMutation.Lock()
	defer featureMutation.Unlock()
	id = strings.TrimSpace(id)
	if _, ok := writableFeatureIDs[id]; !ok {
		return FeaturesView{}, fmt.Errorf("feature %q not supported", id)
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	before, err := s.RefreshFeatures(ctx)
	if err != nil {
		return before, err
	}
	known, current := false, false
	for _, feature := range before.Features {
		if feature.ID == id {
			known = feature.Known
			current = feature.Enabled
		}
	}
	if !known {
		return before, ErrFeatureUnknown
	}
	if current != baseline {
		return before, ErrFeatureConflict
	}
	item := "disableFeature"
	if enabled {
		item = "enableFeature"
	}
	s.mu.Lock()
	if generation != s.pairGeneration {
		s.mu.Unlock()
		return FeaturesView{}, ErrNotPaired
	}
	creds, paired, err := s.vault.Load()
	if err != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return FeaturesView{}, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{
		"item":  item,
		"value": map[string]any{"featureName": id},
	}, "0.0.0.0")
	if sendErr != nil {
		s.lastPingOK = false
		s.lastPingAt = time.Now().UTC()
		s.state = "lan-down"
		s.lastErr = "feature change outcome unavailable"
	}
	s.mu.Unlock()
	if sendErr != nil {
		return FeaturesView{Status: s.Status()}, ErrFeatureUncertain
	}
	after, err := s.RefreshFeatures(ctx)
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if err != nil || changed {
		return FeaturesView{Status: s.Status()}, ErrFeatureUncertain
	}
	for _, feature := range after.Features {
		if feature.ID == id && feature.Known && feature.Enabled == enabled {
			return after, nil
		}
	}
	return after, ErrFeatureUncertain
}

func defaultFeatureRows() []Feature {
	rows := make([]Feature, 0, len(curatedFeatures))
	for _, meta := range curatedFeatures {
		rows = append(rows, Feature{ID: meta.ID, Label: meta.Label, Confirm: meta.Confirm})
	}
	return rows
}
