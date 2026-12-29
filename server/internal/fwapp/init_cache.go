package fwapp

import (
	"context"
	"fmt"
	"sync"
	"time"

	"fireproxy/pkg/inventory"
)

// InitCacheTTL is how long a successful init stays warm for EnsureInit
// (on-demand refresh only — no background poll).
const InitCacheTTL = 5 * time.Minute

// PreferInitHold is how long observatory facades prefer fw-app init after an
// explicit header/control refresh (so a demand pull is not overridden by a
// still-fresh agent catalog).
const PreferInitHold = time.Minute

const initFlightKey = "init"

// ObservatoryCache holds the last successful init-backed observatory snapshot.
type ObservatoryCache struct {
	mu          sync.Mutex
	snap        ObservatorySnapshot
	refreshedAt time.Time
	ok          bool
}

// Set replaces the cached observatory snapshot.
func (c *ObservatoryCache) Set(snap ObservatorySnapshot, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snap = cloneObservatorySnapshot(snap)
	c.refreshedAt = at
	c.ok = true
}

// Get returns a copy of the cached snapshot. ok is false when empty.
func (c *ObservatoryCache) Get() (ObservatorySnapshot, time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ok {
		return ObservatorySnapshot{}, time.Time{}, false
	}
	return cloneObservatorySnapshot(c.snap), c.refreshedAt, true
}

// Clear drops the cached snapshot (e.g. on unpair).
func (c *ObservatoryCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snap = ObservatorySnapshot{}
	c.refreshedAt = time.Time{}
	c.ok = false
}

func cloneObservatorySnapshot(in ObservatorySnapshot) ObservatorySnapshot {
	out := in
	out.Services = cloneNetworkServicesView(in.Services)
	out.DDNS = cloneDDNSView(in.DDNS)
	out.Protection = cloneProtectionView(in.Protection)
	if in.Access != nil {
		access := *in.Access
		access.Clients = append([]AccessClient{}, in.Access.Clients...)
		out.Access = &access
	}
	out.WGPeers = append([]InitWGPeer(nil), in.WGPeers...)
	out.AWGPeers = append([]InitWGPeer(nil), in.AWGPeers...)
	out.WGClients = append([]InitWGClient(nil), in.WGClients...)
	if in.ClientProfiles != nil {
		out.ClientProfiles = append([]InitVPNClientFamily(nil), in.ClientProfiles...)
		for i := range out.ClientProfiles {
			out.ClientProfiles[i].Profiles = append([]InitVPNClientProfile(nil), in.ClientProfiles[i].Profiles...)
		}
	}
	if in.NewAlarms != nil {
		out.NewAlarms = cloneAlarmSamples(in.NewAlarms)
	}
	if in.Transfer24h.Points != nil {
		out.Transfer24h.Points = append([]inventory.BytePoint(nil), in.Transfer24h.Points...)
	}
	if in.MonthlyWANs != nil {
		out.MonthlyWANs = append([]inventory.WANUsage(nil), in.MonthlyWANs...)
	}
	if in.Speedtest != nil {
		out.Speedtest = make([]inventory.SpeedtestWAN, len(in.Speedtest))
		for i, w := range in.Speedtest {
			out.Speedtest[i] = w
			if w.Points != nil {
				out.Speedtest[i].Points = append([]inventory.SpeedtestPoint(nil), w.Points...)
			}
		}
	}
	if in.Box != nil {
		b := *in.Box
		out.Box = &b
	}
	if in.Devices != nil {
		out.Devices = make([]inventory.Device, len(in.Devices))
		for i, d := range in.Devices {
			out.Devices[i] = cloneObservatoryDevice(d)
		}
	}
	if in.SysMetrics != nil {
		m := *in.SysMetrics
		out.SysMetrics = &m
	}
	if in.NICStates != nil {
		out.NICStates = append([]InitNICState(nil), in.NICStates...)
	}
	if in.VirtWANs != nil {
		out.VirtWANs = make([]InitVirtWAN, len(in.VirtWANs))
		for i, v := range in.VirtWANs {
			out.VirtWANs[i] = v
			out.VirtWANs[i].WANs = append([]string(nil), v.WANs...)
			out.VirtWANs[i].Failback = cloneBool(v.Failback)
			out.VirtWANs[i].StrictVPN = cloneBool(v.StrictVPN)
		}
	}
	if in.WanFeatures != nil {
		out.WanFeatures = &WanFeatures{
			DualWAN:            cloneBool(in.WanFeatures.DualWAN),
			SingleWANConnCheck: cloneBool(in.WanFeatures.SingleWANConnCheck),
		}
	}
	if in.WanTest != nil {
		out.WanTest = &WanTest{
			Connected: in.WanTest.Connected,
			Wans:      make(map[string]WanTestWAN, len(in.WanTest.Wans)),
		}
		for name, wan := range in.WanTest.Wans {
			wan.Ready = cloneBool(wan.Ready)
			wan.Active = cloneBool(wan.Active)
			if wan.TS != nil {
				ts := *wan.TS
				wan.TS = &ts
			}
			wan.Failures = append([]string(nil), wan.Failures...)
			out.WanTest.Wans[name] = wan
		}
	}
	out.TopUpload = cloneRankedFlows(in.TopUpload)
	out.TopDownload = cloneRankedFlows(in.TopDownload)
	out.TopDestUpload = cloneRankedFlows(in.TopDestUpload)
	out.TopDestDownload = cloneRankedFlows(in.TopDestDownload)
	out.TopRegions = cloneRankedFlows(in.TopRegions)
	out.DestFlows = cloneRankedFlows(in.DestFlows)
	return out
}

func cloneBool(in *bool) *bool {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

func cloneObservatoryDevice(d inventory.Device) inventory.Device {
	out := d
	if d.TagIDs != nil {
		out.TagIDs = append([]string(nil), d.TagIDs...)
	}
	if d.DeviceTagIDs != nil {
		out.DeviceTagIDs = append([]string(nil), d.DeviceTagIDs...)
	}
	if d.UserTagIDs != nil {
		out.UserTagIDs = append([]string(nil), d.UserTagIDs...)
	}
	out.TopDests = cloneRankedFlows(d.TopDests)
	if d.Destinations24h != nil {
		sample := *d.Destinations24h
		sample.Rows = append([]inventory.DeviceDestination(nil), sample.Rows...)
		for i := range sample.Rows {
			if sample.Rows[i].Upload != nil {
				value := *sample.Rows[i].Upload
				sample.Rows[i].Upload = &value
			}
			if sample.Rows[i].Download != nil {
				value := *sample.Rows[i].Download
				sample.Rows[i].Download = &value
			}
		}
		out.Destinations24h = &sample
	}
	out.Ports = inventory.CloneDevicePorts(d.Ports)
	if d.Traffic24h != nil {
		history := *d.Traffic24h
		copyCount := func(value *int64) *int64 {
			if value == nil {
				return nil
			}
			copied := *value
			return &copied
		}
		history.Upload = copyCount(history.Upload)
		history.Download = copyCount(history.Download)
		history.Points = append([]inventory.DeviceTrafficPoint(nil), history.Points...)
		for i := range history.Points {
			history.Points[i].Upload = copyCount(history.Points[i].Upload)
			history.Points[i].Download = copyCount(history.Points[i].Download)
		}
		out.Traffic24h = &history
	}
	if d.DAP != nil {
		dap := *d.DAP
		if d.DAP.UpdatedAt != nil {
			value := *d.DAP.UpdatedAt
			dap.UpdatedAt = &value
		}
		if dap.CountCoverage != nil {
			dap.CountCoverage = map[string]bool{}
			for key, value := range d.DAP.CountCoverage {
				dap.CountCoverage[key] = value
			}
		}
		out.DAP = &dap
	}
	return out
}

func cloneRankedFlows(in []inventory.RankedFlow) []inventory.RankedFlow {
	if in == nil {
		return nil
	}
	out := make([]inventory.RankedFlow, len(in))
	for i, f := range in {
		out[i] = f
		out[i].Devices = cloneRankedFlows(f.Devices)
		out[i].Targets = cloneRankedFlows(f.Targets)
	}
	return out
}

// initFlight coalesces concurrent init fetches (singleflight).
type initFlight struct {
	mu sync.Mutex
	m  map[string]*initCall
}

type initCall struct {
	wg  sync.WaitGroup
	err error
}

func (g *initFlight) Do(key string, fn func() error) error {
	g.mu.Lock()
	if g.m == nil {
		g.m = make(map[string]*initCall)
	}
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.err
	}
	c := &initCall{}
	c.wg.Add(1)
	g.m[key] = c
	g.mu.Unlock()

	// Wake waiters before deleting the map entry so a concurrent caller cannot
	// miss this flight and start a duplicate while we still hold the result.
	defer func() {
		c.wg.Done()
		g.mu.Lock()
		delete(g.m, key)
		g.mu.Unlock()
	}()

	c.err = fn()
	return c.err
}

// EnsureInit fills rules, observatory, and features caches from one LAN init when cold or past TTL.
// Concurrent callers share a single in-flight FetchInit.
func (s *Service) EnsureInit(ctx context.Context) error {
	if !s.secretsReady() {
		return fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	s.mu.Lock()
	generation := s.pairGeneration
	c, ok, err := s.vault.Load()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if !ok || c.SymKey == "" {
		return ErrNotPaired
	}
	if s.initCacheWarm() {
		return nil
	}
	return s.initGroup.Do(fmt.Sprintf("%s:%d", initFlightKey, generation), func() error {
		if s.initCacheWarm() {
			return nil
		}
		return s.fetchAndApplyInit(ctx)
	})
}

// ObservatorySnapshot returns the cached observatory read model. ok is false when empty.
// Falls back to a persisted SQLite/KV snapshot so restarts don't require a full LAN init.
func (s *Service) ObservatorySnapshot() (ObservatorySnapshot, time.Time, bool) {
	if snap, at, ok := s.obsCache.Get(); ok {
		return snap, at, true
	}
	return s.hydrateObservatoryCacheFromStore()
}

// ColdStart hydrates Rules + observatory from KV when paired, then runs one EnsureInit.
// No retry loop or background poll. Safe at process start; EnsureInit errors leave hydrate in place.
func (s *Service) ColdStart(ctx context.Context) {
	if s == nil || !s.secretsReady() {
		return
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" {
		return
	}
	_, _, _ = s.hydrateRulesCacheFromStore()
	_, _, _ = s.hydrateObservatoryCacheFromStore()
	_ = s.EnsureInit(ctx)
}

func (s *Service) initCacheWarm() bool {
	_, at, ok := s.obsCache.Get()
	if !ok || at.IsZero() {
		return false
	}
	return time.Since(at) < InitCacheTTL
}

// fetchAndApplyInit refreshes init-backed views and persists Rules and observatory.
func (s *Service) fetchAndApplyInit(ctx context.Context) error {
	_, err := s.fetchAndApplyInitRules(ctx)
	return err
}

type initViews struct {
	rules    RulesSnapshot
	features FeaturesView
}

// fetchAndApplyInitRules returns this request's parsed snapshot, independently
// of later writes to the shared cache by other init readers.
func (s *Service) fetchAndApplyInitRules(ctx context.Context) (RulesSnapshot, error) {
	views, err := s.fetchAndApplyInitViews(ctx)
	return views.rules, err
}

func (s *Service) fetchAndApplyInitViews(ctx context.Context) (initViews, error) {
	if !s.secretsReady() {
		return initViews{}, fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	s.mu.Lock()
	generation := s.pairGeneration
	c, ok, err := s.vault.Load()
	s.mu.Unlock()
	if err != nil {
		return initViews{}, err
	}
	if !ok || c.SymKey == "" {
		return initViews{}, ErrNotPaired
	}
	raw, err := s.fetchInit(ctx, c)
	if err != nil {
		s.mu.Lock()
		if generation != s.pairGeneration {
			s.mu.Unlock()
			return initViews{}, ErrNotPaired
		}
		s.lastPingOK = false
		s.lastPingAt = time.Now().UTC()
		s.state = "lan-down"
		s.lastErr = err.Error()
		s.mu.Unlock()
		return initViews{}, err
	}
	rulesSnap, err := ParseInitRules(raw)
	if err != nil {
		return initViews{}, err
	}
	obsSnap, err := ParseInitObservatory(raw)
	if err != nil {
		return initViews{}, err
	}
	featuresView, err := ParseInitFeatures(raw)
	if err != nil {
		return initViews{}, err
	}
	at := time.Now().UTC()
	// Re-check pairing under the same lock Unpair uses so a concurrent
	// Unpair cannot Clear then lose to a late Set.
	s.mu.Lock()
	c2, ok2, err2 := s.vault.Load()
	if err2 != nil {
		s.mu.Unlock()
		return initViews{}, err2
	}
	if !ok2 || c2.SymKey == "" || generation != s.pairGeneration || c2.Gid != c.Gid || c2.Eid != c.Eid || c2.SymKey != c.SymKey {
		s.mu.Unlock()
		return initViews{}, ErrNotPaired
	}
	s.rules.Set(rulesSnap, at)
	s.obsCache.Set(obsSnap, at)
	s.features.Set(featuresView, at)
	s.lastPingOK = true
	s.lastPingAt = at
	s.state = "lan-ok"
	s.lastErr = ""
	// Persistence is part of the same commit as memory updates. Unpair must
	// clear both after this commit, never between the Set and the final PutKV.
	s.persistRulesCache(rulesSnap, at)
	s.persistObservatoryCache(obsSnap, at)
	s.mu.Unlock()
	return initViews{rules: rulesSnap, features: featuresView}, nil
}

// refreshInitForced always fetches init (for Rules mutations).
// It does not join the EnsureInit singleflight so post-mutation refresh
// never waits on / shares a cache-miss EnsureInit in flight.
func (s *Service) refreshInitForced(ctx context.Context) error {
	if !s.secretsReady() {
		return fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	c, ok, err := s.vault.Load()
	if err != nil {
		return err
	}
	if !ok || c.SymKey == "" {
		return ErrNotPaired
	}
	return s.fetchAndApplyInit(ctx)
}
