package store

import (
	"path/filepath"
	"testing"

	"fireproxy/pkg/snapshot"
)

func TestDeriveRates(t *testing.T) {
	prev := snapshot.Snapshot{
		TS: 100,
		Ifaces: map[string]snapshot.IfaceStats{
			"eth1": {RxBytes: 1_000_000, TxBytes: 2_000_000},
		},
	}
	cur := snapshot.Snapshot{
		TS: 110, // 10s
		Ifaces: map[string]snapshot.IfaceStats{
			"eth1": {RxBytes: 1_000_000 + 1_250_000, TxBytes: 2_000_000 + 2_500_000},
		},
	}
	rates := DeriveRates(prev, cur)
	r := rates["eth1"]
	// 8 * 1250000 / 10 / 1e6 = 1.0
	if r.RxMbps == nil || *r.RxMbps != 1.0 {
		t.Fatalf("rx: %v", r.RxMbps)
	}
	// 8 * 2500000 / 10 / 1e6 = 2.0
	if r.TxMbps == nil || *r.TxMbps != 2.0 {
		t.Fatalf("tx: %v", r.TxMbps)
	}
}

func TestDeriveRatesCounterReset(t *testing.T) {
	prev := snapshot.Snapshot{
		TS: 100,
		Ifaces: map[string]snapshot.IfaceStats{
			"eth1": {RxBytes: 9_000_000, TxBytes: 9_000_000},
		},
	}
	cur := snapshot.Snapshot{
		TS: 160,
		Ifaces: map[string]snapshot.IfaceStats{
			"eth1": {RxBytes: 100, TxBytes: 100},
		},
	}
	rates := DeriveRates(prev, cur)
	r := rates["eth1"]
	if r.RxMbps != nil || r.TxMbps != nil {
		t.Fatalf("expected nil rates on reset, got %+v", r)
	}
}

func TestMemoryStoreLatest(t *testing.T) {
	s := NewMemoryStore(8)
	s.Add(snapshot.Snapshot{TS: 1, Host: "a", Ifaces: map[string]snapshot.IfaceStats{
		"eth1": {RxBytes: 0, TxBytes: 0},
	}})
	view := s.Add(snapshot.Snapshot{TS: 61, Host: "a", Ifaces: map[string]snapshot.IfaceStats{
		"eth1": {RxBytes: 7_500_000, TxBytes: 0},
	}})
	if !view.HavePrev {
		t.Fatal("want HavePrev")
	}
	if view.Rates["eth1"].RxMbps == nil {
		t.Fatal("want rx_mbps")
	}
	got, ok := s.Latest()
	if !ok || got.Snapshot.TS != 61 {
		t.Fatalf("latest: %+v ok=%v", got, ok)
	}
}

func TestAttachPersistNoDriftAndHasRates(t *testing.T) {
	p, err := OpenPersist(filepath.Join(t.TempDir(), "fp.db"), 7)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	// Seed persisted snapshot.
	if err := p.SaveSnapshot(snapshot.Snapshot{
		TS:   100,
		Host: "fw",
		Ifaces: map[string]snapshot.IfaceStats{
			"eth1": {RxBytes: 1_000_000, TxBytes: 2_000_000},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Hydrate a fresh MemoryStore: Latest must have HavePrev == false (no rates yet).
	s := NewMemoryStore(4)
	s.AttachPersist(p)
	v, ok := s.Latest()
	if !ok || v.HavePrev || len(v.Rates) != 0 {
		t.Fatalf("after AttachPersist: ok=%v havePrev=%v rates=%+v", ok, v.HavePrev, v.Rates)
	}

	// First live Add after hydration derives rates from persisted snapshot.
	v2 := s.Add(snapshot.Snapshot{
		TS:   110,
		Host: "fw",
		Ifaces: map[string]snapshot.IfaceStats{
			"eth1": {RxBytes: 2_250_000, TxBytes: 4_500_000},
		},
	})
	if !v2.HavePrev || v2.Rates["eth1"].RxMbps == nil || *v2.Rates["eth1"].RxMbps != 1.0 {
		t.Fatalf("after Add: %+v", v2)
	}
	latest, ok := s.Latest()
	if !ok || !latest.HavePrev || latest.Rates["eth1"].RxMbps == nil || *latest.Rates["eth1"].RxMbps != 1.0 {
		t.Fatalf("latest after Add: %+v ok=%v", latest, ok)
	}

	// Calling AttachPersist on an already-populated store must not overwrite ring or drift HavePrev.
	s2 := NewMemoryStore(4)
	s2.Add(snapshot.Snapshot{TS: 200, Host: "fw"})
	s2.AttachPersist(p)
	latest2, ok := s2.Latest()
	if !ok || latest2.Snapshot.TS != 200 || latest2.HavePrev {
		t.Fatalf("AttachPersist on non-empty store drifted: %+v ok=%v", latest2, ok)
	}
}
