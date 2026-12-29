package observatory

import (
	"context"
	"errors"
	"testing"
	"time"

	"fireproxy/pkg/inventory"
	"fireproxy/pkg/snapshot"
	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/store"
)

func TestDashboardAgentOnlineUsesCatalog(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	catTS := now.Add(-10 * time.Minute).Unix()
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:   catTS,
				Host: "Box",
				Dashboard: &inventory.Dashboard{
					AlarmCount:  7,
					Transfer24h: inventory.Transfer{Upload: 1, Download: 2},
					TopUpload:   []inventory.RankedFlow{{ID: "a", Name: "a", Bytes: 9}},
				},
				Devices:  []inventory.Device{{}},
				Policies: []inventory.Policy{{ID: "1"}},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when agent catalog is fresh")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when agent catalog is fresh")
			return nil
		},
	}

	dash, prov, ok := Dashboard(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceAgent {
		t.Fatalf("source=%q want %q", prov.Source, SourceAgent)
	}
	if dash.AlarmCount != 7 || dash.Transfer24h.Upload != 1 {
		t.Fatalf("dashboard %+v", dash)
	}
	if len(dash.TopUpload) != 1 {
		t.Fatalf("top_upload should come from agent: %+v", dash.TopUpload)
	}
}

func TestDashboardPreferInitOverridesFreshAgent(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-30 * time.Second)
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		PreferInit:  true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS: now.Add(-time.Minute).Unix(),
				Dashboard: &inventory.Dashboard{
					AlarmCount: 999,
					TopUpload:  []inventory.RankedFlow{{ID: "agent"}},
				},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				AlarmCount:  3,
				Transfer24h: inventory.Transfer{Upload: 10, Download: 20},
			}, initAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("warm init should not EnsureInit")
			return nil
		},
	}
	dash, prov, ok := Dashboard(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q", prov.Source)
	}
	if dash.AlarmCount != 3 {
		t.Fatalf("want init alarm_count=3: %+v", dash)
	}
	if len(dash.TopUpload) != 1 || dash.TopUpload[0].ID != "agent" {
		t.Fatalf("want agent tops gap-filled under PreferInit: %+v", dash.TopUpload)
	}
	if prov.EnrichedFrom != SourceAgent {
		t.Fatalf("enriched_from=%q want %q", prov.EnrichedFrom, SourceAgent)
	}
	if prov.Reason != ReasonPrefer {
		t.Fatalf("reason=%q want %q", prov.Reason, ReasonPrefer)
	}
}

func TestDashboardAgentOfflineWarmInit(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-2 * time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			// Recent catalog must not win while agent is offline.
			return inventory.Catalog{
				TS: now.Add(-time.Minute).Unix(),
				Dashboard: &inventory.Dashboard{
					AlarmCount: 999,
					TopUpload:  []inventory.RankedFlow{{ID: "stale"}},
				},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				AlarmCount:  3,
				Transfer24h: inventory.Transfer{Upload: 10, Download: 20},
				MonthlyWANs: []inventory.WANUsage{{UUID: "u1", Name: "WAN", Upload: 1, Download: 2}},
				Speedtest:   []inventory.SpeedtestWAN{{UUID: "u1", Name: "WAN", Down: 100}},
				Devices:     []inventory.Device{{}, {}},
				TopUpload:   nil,
			}, initAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("warm init must not EnsureInit")
			return nil
		},
	}

	dash, prov, ok := Dashboard(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q want %q", prov.Source, SourceFWAppInit)
	}
	if !prov.FetchedAt.Equal(initAt) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, initAt)
	}
	if dash.AlarmCount != 3 || dash.Transfer24h.Upload != 10 || len(dash.MonthlyWANs) != 1 || len(dash.Speedtest) != 1 {
		t.Fatalf("init fields: %+v", dash)
	}
	// Fresh catalog (1m) still within CatalogTTL → gap-fill ranked tops even when agent is offline.
	if len(dash.TopUpload) != 1 || dash.TopUpload[0].ID != "stale" {
		t.Fatalf("want gap-filled tops from recent catalog: %+v", dash.TopUpload)
	}
	if prov.EnrichedFrom != SourceAgent {
		t.Fatalf("enriched_from=%q", prov.EnrichedFrom)
	}
	if prov.Reason != ReasonFallback {
		t.Fatalf("reason=%q want %q", prov.Reason, ReasonFallback)
	}
	if dash.Devices != 2 {
		t.Fatalf("devices=%d want 2", dash.Devices)
	}
}

func TestDashboardUnpairedEmpty(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			return fwapp.ErrNotPaired
		},
	}

	_, prov, ok := Dashboard(context.Background(), deps)
	if ok {
		t.Fatal("expected not ok")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want %q", prov.Source, SourceEmpty)
	}
}

func TestDashboardEnsureInitErrorEmpty(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			return errors.New("lan down")
		},
	}

	_, prov, ok := Dashboard(context.Background(), deps)
	if ok {
		t.Fatal("expected not ok")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want %q", prov.Source, SourceEmpty)
	}
}

func TestDashboardExpiredInitTriggersEnsureInit(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	staleAt := now.Add(-fwapp.InitCacheTTL - time.Minute)
	freshAt := now.Add(-30 * time.Second)
	var ensured int
	var useFresh bool
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			if useFresh {
				return fwapp.ObservatorySnapshot{AlarmCount: 5}, freshAt, true
			}
			return fwapp.ObservatorySnapshot{AlarmCount: 1}, staleAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			ensured++
			useFresh = true
			return nil
		},
	}

	dash, prov, ok := Dashboard(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok after EnsureInit")
	}
	if ensured != 1 {
		t.Fatalf("EnsureInit calls=%d want 1", ensured)
	}
	if prov.Source != SourceFWAppInit || dash.AlarmCount != 5 {
		t.Fatalf("prov=%+v dash=%+v", prov, dash)
	}
	if prov.Stale {
		t.Fatal("rewarmed init must not be marked stale")
	}
}

func TestDashboardStaleFallbackWhenEnsureInitFails(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	staleAt := now.Add(-fwapp.InitCacheTTL - time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{AlarmCount: 9}, staleAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			return errors.New("lan down")
		},
	}

	dash, prov, ok := Dashboard(context.Background(), deps)
	if !ok {
		t.Fatal("expected stale fallback")
	}
	if dash.AlarmCount != 9 {
		t.Fatalf("AlarmCount=%d want 9", dash.AlarmCount)
	}
	if prov.Source != SourceFWAppInit || prov.Reason != ReasonFallback || !prov.Stale {
		t.Fatalf("prov=%+v", prov)
	}
	if !prov.FetchedAt.Equal(staleAt) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, staleAt)
	}
}

func TestDashboardPreferInitDoesNotStaleFallback(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	staleAt := now.Add(-fwapp.InitCacheTTL - time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		PreferInit:  true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:        now.Unix(),
				Dashboard: &inventory.Dashboard{AlarmCount: 1},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{AlarmCount: 9}, staleAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			return errors.New("lan down")
		},
	}

	_, prov, ok := Dashboard(context.Background(), deps)
	if ok {
		t.Fatal("PreferInit must not stale-fallback")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want empty", prov.Source)
	}
}

func TestDashboardRejectsOlderThanPersistMaxAge(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	tooOld := now.Add(-(fwapp.InitPersistMaxAge + time.Hour))
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{AlarmCount: 9}, tooOld, true
		},
		EnsureInit: func(ctx context.Context) error {
			return errors.New("lan down")
		},
	}

	_, prov, ok := Dashboard(context.Background(), deps)
	if ok {
		t.Fatal("expected empty past InitPersistMaxAge")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want empty", prov.Source)
	}
}

func TestMetricsLatestAgentOnline(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	rx := 1.5
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		Latest: func() (store.LatestView, bool) {
			return store.LatestView{
				Snapshot: snapshot.Snapshot{
					TS:   now.Add(-30 * time.Second).Unix(),
					Host: "Box",
					Load: snapshot.Load{M1: 0.5},
				},
				Rates:    map[string]store.Rates{"eth0": {RxMbps: &rx}},
				HavePrev: true,
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when ingest is fresh")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
	}

	view, prov, ok := MetricsLatest(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceAgent {
		t.Fatalf("source=%q", prov.Source)
	}
	if view.Snapshot.Load.M1 != 0.5 || !view.HavePrev || view.Rates["eth0"].RxMbps == nil {
		t.Fatalf("view %+v", view)
	}
}

func TestMetricsLatestOfflineInitReduced(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Latest: func() (store.LatestView, bool) {
			return store.LatestView{
				Snapshot: snapshot.Snapshot{TS: now.Add(-10 * time.Second).Unix(), Load: snapshot.Load{M1: 9}},
				HavePrev: true,
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				SysMetrics: &fwapp.InitSysMetrics{Load1: 1.5, Load5: 1.1, Load15: 0.9, MemUsage: 0.4, TotalMem: 1000},
				NICStates: []fwapp.InitNICState{
					{Name: "eth0", Carrier: "1", Speed: "1000"},
				},
			}, initAt, true
		},
	}

	view, prov, ok := MetricsLatest(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q", prov.Source)
	}
	if view.Snapshot.Load.M1 != 1.5 || view.Snapshot.Load.M5 != 1.1 || view.Snapshot.Load.M15 != 0.9 {
		t.Fatalf("load %+v", view.Snapshot.Load)
	}
	if view.HavePrev {
		t.Fatal("init fallback must not claim have_prev")
	}
	eth, ok := view.Snapshot.Ifaces["eth0"]
	if !ok || !eth.Carrier || eth.SpeedMbps == nil || *eth.SpeedMbps != 1000 {
		t.Fatalf("iface %+v ok=%v", eth, ok)
	}
	if eth.RxBytes != 0 || eth.TxBytes != 0 {
		t.Fatalf("must not invent byte counters: %+v", eth)
	}
	if r, ok := view.Rates["eth0"]; ok && (r.RxMbps != nil || r.TxMbps != nil) {
		t.Fatalf("must not invent rates: %+v", r)
	}
}

func TestMetricsLatestUnpairedEmpty(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Latest: func() (store.LatestView, bool) {
			return store.LatestView{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			return fwapp.ErrNotPaired
		},
	}
	_, prov, ok := MetricsLatest(context.Background(), deps)
	if ok || prov.Source != SourceEmpty {
		t.Fatalf("ok=%v source=%q", ok, prov.Source)
	}
}

func TestDevicesAgentOnlineUsesCatalog(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	catTS := now.Add(-10 * time.Minute).Unix()
	agentDev := inventory.Device{}
	agentDev.MAC = "aa:bb:cc:dd:ee:ff"
	agentDev.Name = "AgentPhone"
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:      catTS,
				Host:    "Box",
				Devices: []inventory.Device{agentDev},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when agent catalog is fresh")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when agent catalog is fresh")
			return nil
		},
	}

	view, prov, ok := Devices(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceAgent {
		t.Fatalf("source=%q want %q", prov.Source, SourceAgent)
	}
	if view.Host != "Box" || view.TS != catTS || len(view.Devices) != 1 || view.Devices[0].Name != "AgentPhone" {
		t.Fatalf("view %+v", view)
	}
}

func TestDevicesAgentOfflineWarmInit(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-2 * time.Minute)
	initDev := inventory.Device{}
	initDev.MAC = "11:22:33:44:55:66"
	initDev.Name = "InitPhone"
	staleDev := inventory.Device{}
	staleDev.MAC = "aa:bb:cc:dd:ee:ff"
	staleDev.Name = "Stale"
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:      now.Add(-time.Minute).Unix(),
				Host:    "StaleHost",
				Devices: []inventory.Device{staleDev},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				Devices: []inventory.Device{initDev},
				Box:     &inventory.Box{Name: "LabBox"},
			}, initAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("warm init must not EnsureInit")
			return nil
		},
	}

	view, prov, ok := Devices(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q want %q", prov.Source, SourceFWAppInit)
	}
	if !prov.FetchedAt.Equal(initAt) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, initAt)
	}
	if len(view.Devices) != 1 || view.Devices[0].Name != "InitPhone" {
		t.Fatalf("devices %+v", view.Devices)
	}
	if view.Host != "LabBox" {
		t.Fatalf("host=%q want LabBox from init box", view.Host)
	}
	if view.Devices[0].Hostname != "" {
		t.Fatalf("init path must not carry UniFi overlay fields: %+v", view.Devices[0])
	}
}

func TestDevicesUnpairedEmpty(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			return fwapp.ErrNotPaired
		},
	}

	_, prov, ok := Devices(context.Background(), deps)
	if ok {
		t.Fatal("expected not ok")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want %q", prov.Source, SourceEmpty)
	}
}

func TestBoxAgentOnlineUsesCatalog(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	catTS := now.Add(-5 * time.Minute).Unix()
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:   catTS,
				Host: "Box",
				Box:  &inventory.Box{Name: "Box", Model: "gold", PublicIP: "1.2.3.4"},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when agent catalog is fresh")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when agent catalog is fresh")
			return nil
		},
	}

	view, prov, ok := Box(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceAgent {
		t.Fatalf("source=%q want %q", prov.Source, SourceAgent)
	}
	if view.Box.Name != "Box" || view.Box.Model != "gold" || view.TS != catTS {
		t.Fatalf("view %+v", view)
	}
}

func TestBoxAgentOfflineWarmInit(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-3 * time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:   now.Add(-time.Minute).Unix(),
				Host: "Stale",
				Box:  &inventory.Box{Name: "StaleBox", Model: "purple"},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				Box: &inventory.Box{Name: "LabBox", Model: "gold", PublicIP: "9.9.9.9", Mode: "router"},
			}, initAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("warm init must not EnsureInit")
			return nil
		},
	}

	view, prov, ok := Box(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q want %q", prov.Source, SourceFWAppInit)
	}
	if !prov.FetchedAt.Equal(initAt) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, initAt)
	}
	if view.Box.Name != "LabBox" || view.Box.Model != "gold" || view.Box.PublicIP != "9.9.9.9" {
		t.Fatalf("box %+v", view.Box)
	}
	if view.Host != "LabBox" {
		t.Fatalf("host=%q", view.Host)
	}
}

func TestBoxUnpairedEmpty(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			return fwapp.ErrNotPaired
		},
	}

	_, prov, ok := Box(context.Background(), deps)
	if ok {
		t.Fatal("expected not ok")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want %q", prov.Source, SourceEmpty)
	}
}

func TestAlarmsAgentOnlineUsesCatalogCount(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	catTS := now.Add(-10 * time.Minute).Unix()
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS:   catTS,
				Host: "Box",
				Dashboard: &inventory.Dashboard{
					AlarmCount: 7,
				},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when agent catalog is fresh")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when agent catalog is fresh")
			return nil
		},
	}

	view, prov, ok := Alarms(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceAgent {
		t.Fatalf("source=%q want %q", prov.Source, SourceAgent)
	}
	if view.ActiveAlarmCount != 7 {
		t.Fatalf("active_alarm_count=%d want 7", view.ActiveAlarmCount)
	}
	if len(view.NewAlarms) != 0 {
		t.Fatalf("agent path has no newAlarms sample: %+v", view.NewAlarms)
	}
}

func TestAlarmsAgentOfflineWarmInit(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-2 * time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS: now.Add(-time.Minute).Unix(),
				Dashboard: &inventory.Dashboard{
					AlarmCount: 999,
				},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				AlarmCount: 4,
				NewAlarms: []fwapp.AlarmSample{
					{AID: 1, Type: "ALARM_LARGE_UPLOAD", Message: "big upload"},
				},
			}, initAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("warm init must not EnsureInit")
			return nil
		},
	}

	view, prov, ok := Alarms(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q want %q", prov.Source, SourceFWAppInit)
	}
	if !prov.FetchedAt.Equal(initAt) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, initAt)
	}
	if view.ActiveAlarmCount != 4 {
		t.Fatalf("active_alarm_count=%d want 4", view.ActiveAlarmCount)
	}
	if len(view.NewAlarms) != 1 || view.NewAlarms[0].AID != 1 || view.NewAlarms[0].Type != "ALARM_LARGE_UPLOAD" {
		t.Fatalf("new_alarms %+v", view.NewAlarms)
	}
}

func TestAlarmsUnpairedEmpty(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	deps := Deps{
		Now:         now,
		AgentOnline: false,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{}, false
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			return fwapp.ErrNotPaired
		},
	}

	_, prov, ok := Alarms(context.Background(), deps)
	if ok {
		t.Fatal("expected not ok")
	}
	if prov.Source != SourceEmpty {
		t.Fatalf("source=%q want %q", prov.Source, SourceEmpty)
	}
}

func TestAlarmsPrefersFWAppGetWhenLANOK(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	catTS := now.Add(-10 * time.Minute).Unix()
	deps := Deps{
		Now:          now,
		AgentOnline:  true,
		ControlLANOK: true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS: catTS,
				Dashboard: &inventory.Dashboard{
					AlarmCount: 999,
				},
			}, true
		},
		GetAlarms: func(ctx context.Context) (int64, []fwapp.AlarmSample, error) {
			return 3, []fwapp.AlarmSample{
				{AID: 10, Type: "ALARM_LARGE_UPLOAD", Message: "from get"},
			}, nil
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when get-alarms succeeds")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when get-alarms succeeds")
			return nil
		},
	}

	view, prov, ok := Alarms(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppGet {
		t.Fatalf("source=%q want %q", prov.Source, SourceFWAppGet)
	}
	if !prov.FetchedAt.Equal(now) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, now)
	}
	if view.ActiveAlarmCount != 3 {
		t.Fatalf("active_alarm_count=%d want 3", view.ActiveAlarmCount)
	}
	if len(view.NewAlarms) != 1 || view.NewAlarms[0].AID != 10 {
		t.Fatalf("new_alarms %+v", view.NewAlarms)
	}
}

func TestAlarmsFallsBackWhenGetFails(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	catTS := now.Add(-10 * time.Minute).Unix()
	deps := Deps{
		Now:          now,
		AgentOnline:  true,
		ControlLANOK: true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS: catTS,
				Dashboard: &inventory.Dashboard{
					AlarmCount: 7,
				},
			}, true
		},
		GetAlarms: func(ctx context.Context) (int64, []fwapp.AlarmSample, error) {
			return 0, nil, errors.New("lan get failed")
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("must not touch init when agent catalog is fresh")
			return fwapp.ObservatorySnapshot{}, time.Time{}, false
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when agent catalog is fresh")
			return nil
		},
	}

	view, prov, ok := Alarms(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceAgent {
		t.Fatalf("source=%q want %q (fall through after get fail)", prov.Source, SourceAgent)
	}
	if view.ActiveAlarmCount != 7 {
		t.Fatalf("active_alarm_count=%d want 7", view.ActiveAlarmCount)
	}
}

func TestAlarmsGetBeatsPreferInitWhenLANOK(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-time.Minute)
	deps := Deps{
		Now:          now,
		AgentOnline:  false,
		PreferInit:   true,
		ControlLANOK: true,
		GetAlarms: func(ctx context.Context) (int64, []fwapp.AlarmSample, error) {
			return 2, []fwapp.AlarmSample{
				{AID: 5, Type: "ALARM_ABNORMAL_BANDWIDTH", Message: "get wins"},
			}, nil
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			t.Fatal("PreferInit must not beat lan-ok get-alarms")
			return fwapp.ObservatorySnapshot{
				AlarmCount: 99,
				NewAlarms:  []fwapp.AlarmSample{{AID: 1}},
			}, initAt, true
		},
		EnsureInit: func(ctx context.Context) error {
			t.Fatal("must not EnsureInit when get-alarms succeeds")
			return nil
		},
	}

	view, prov, ok := Alarms(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppGet {
		t.Fatalf("source=%q want %q", prov.Source, SourceFWAppGet)
	}
	if !prov.FetchedAt.Equal(now) {
		t.Fatalf("fetched_at=%v want %v", prov.FetchedAt, now)
	}
	if view.ActiveAlarmCount != 2 {
		t.Fatalf("active_alarm_count=%d want 2", view.ActiveAlarmCount)
	}
	if len(view.NewAlarms) != 1 || view.NewAlarms[0].AID != 5 {
		t.Fatalf("new_alarms %+v", view.NewAlarms)
	}
}

func TestDashboardInitSkipsStaleCatalogGapFill(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-time.Minute)
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		PreferInit:  true,
		Catalog: func() (inventory.Catalog, bool) {
			return inventory.Catalog{
				TS: now.Add(-2 * time.Hour).Unix(), // past CatalogTTL
				Dashboard: &inventory.Dashboard{
					TopUpload: []inventory.RankedFlow{{ID: "old"}},
				},
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{AlarmCount: 1}, initAt, true
		},
	}
	dash, prov, ok := Dashboard(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if len(dash.TopUpload) != 0 {
		t.Fatalf("stale catalog must not gap-fill: %+v", dash.TopUpload)
	}
	if prov.EnrichedFrom != "" {
		t.Fatalf("enriched_from=%q want empty", prov.EnrichedFrom)
	}
}

func TestMetricsPreferInitGapFillsRates(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	initAt := now.Add(-20 * time.Second)
	rx, tx := 1.5, 0.5
	zero := int64(0)
	deps := Deps{
		Now:         now,
		AgentOnline: true,
		PreferInit:  true,
		Latest: func() (store.LatestView, bool) {
			return store.LatestView{
				Snapshot: snapshot.Snapshot{
					TS:                  now.Add(-30 * time.Second).Unix(),
					DNSRestartsObserved: &zero,
					DNSSvcs:             []snapshot.DNSSvc{{Name: "unbound", OK: true}},
					Ifaces: map[string]snapshot.IfaceStats{
						"eth0": {RxBytes: 100, TxBytes: 50, Carrier: true},
					},
				},
				Rates:    map[string]store.Rates{"eth0": {RxMbps: &rx, TxMbps: &tx}},
				HavePrev: true,
			}, true
		},
		ObservatorySnapshot: func() (fwapp.ObservatorySnapshot, time.Time, bool) {
			return fwapp.ObservatorySnapshot{
				SysMetrics: &fwapp.InitSysMetrics{Load1: 2},
				NICStates:  []fwapp.InitNICState{{Name: "eth0", Carrier: "1", Speed: "1000"}},
			}, initAt, true
		},
	}
	view, prov, ok := MetricsLatest(context.Background(), deps)
	if !ok {
		t.Fatal("expected ok")
	}
	if prov.Source != SourceFWAppInit {
		t.Fatalf("source=%q", prov.Source)
	}
	if view.Snapshot.Load.M1 != 2 {
		t.Fatalf("load should stay from init: %+v", view.Snapshot.Load)
	}
	if view.Rates["eth0"].RxMbps == nil || *view.Rates["eth0"].RxMbps != 1.5 {
		t.Fatalf("want agent rates gap-filled: %+v", view.Rates)
	}
	if len(view.Snapshot.DNSSvcs) != 1 || view.Snapshot.DNSSvcs[0].Name != "unbound" {
		t.Fatalf("want agent dns_svcs: %+v", view.Snapshot.DNSSvcs)
	}
	if view.Snapshot.DNSRestartsObserved == nil || *view.Snapshot.DNSRestartsObserved != 0 {
		t.Fatal("reported zero DNS restarts lost")
	}
	if view.Snapshot.Ifaces["eth0"].RxBytes != 100 {
		t.Fatalf("want agent iface bytes: %+v", view.Snapshot.Ifaces["eth0"])
	}
	if prov.EnrichedFrom != SourceAgent {
		t.Fatalf("enriched_from=%q", prov.EnrichedFrom)
	}
}
