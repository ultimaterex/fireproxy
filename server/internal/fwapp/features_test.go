package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestFeatureUnknownVersusExplicitFalse(t *testing.T) {
	for _, test := range []struct {
		raw            string
		known, enabled bool
		source         string
	}{
		{`{}`, false, false, ""},
		{`{"runtimeFeatures":{"adblock":false}}`, true, false, "runtime"},
		{`{"runtimeFeatures":{"adblock":true},"runtimeDynamicFeatures":{"adblock":"0"}}`, true, true, "runtime"},
		{`{"runtimeFeatures":{"adblock":"false"}}`, false, false, ""},
		{`{"runtimeDynamicFeatures":{"adblock":"0"}}`, true, false, "dynamic"},
		{`{"runtimeDynamicFeatures":{"adblock":"1"}}`, true, true, "dynamic"},
		{`{"runtimeDynamicFeatures":{"adblock":true}}`, false, false, ""},
		{`{"runtimeDynamicFeatures":{"adblock":"other"}}`, false, false, ""},
	} {
		view, err := ParseInitFeatures([]byte(test.raw))
		if err != nil || view.Features[0].Known != test.known || view.Features[0].Enabled != test.enabled || view.Features[0].Source != test.source {
			t.Fatalf("%s => %+v %v", test.raw, view, err)
		}
		if view.DNS.DoHKnown || view.DNS.UnboundKnown || view.DNS.UnboundSummary != "unknown" {
			t.Fatalf("unknown DNS fabricated: %+v", view.DNS)
		}
	}
}

func TestFeatureWriteFreshUnknownPreflightAndExactReadback(t *testing.T) {
	svc, sent := pairedMutateService(t)
	raw := `{"runtimeFeatures":{"adblock":true}}`
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(raw), nil })
	if view, err := svc.ListFeatures(context.Background()); err != nil || !view.Features[0].Known || !view.Features[0].Writable {
		t.Fatalf("known view %+v %v", view, err)
	}
	raw = `{}`
	if _, err := svc.SetFeature(context.Background(), "adblock", false, true); !errors.Is(err, ErrFeatureUnknown) || len(*sent) != 0 {
		t.Fatalf("cached known state bypassed fresh unknown: %v (%d writes)", err, len(*sent))
	}
	raw = `{"runtimeFeatures":{"adblock":true}}`
	writes := 0
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	if _, err := svc.SetFeature(context.Background(), "adblock", false, true); !errors.Is(err, ErrFeatureUncertain) || writes != 1 {
		t.Fatalf("wrong readback confirmed/retried: %v writes %d", err, writes)
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		writes++
		raw = `{}`
		return json.RawMessage(`{"code":200}`), nil
	})
	if _, err := svc.SetFeature(context.Background(), "adblock", false, true); !errors.Is(err, ErrFeatureUncertain) || writes != 2 {
		t.Fatalf("missing readback confirmed/retried: %v writes %d", err, writes)
	}
}

func TestFeaturePreflightCannotCrossPairingGeneration(t *testing.T) {
	svc, sent := pairedMutateService(t)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		svc.mu.Lock()
		svc.pairGeneration++
		svc.mu.Unlock()
		return json.RawMessage(`{"runtimeFeatures":{"adblock":true}}`), nil
	})
	if _, err := svc.SetFeature(context.Background(), "adblock", false, true); err == nil || len(*sent) != 0 {
		t.Fatalf("pair change reached feature write: %v", err)
	}
}

func TestFeaturePreflightComparesDisplayedBaseline(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      string
		baseline bool
		wantErr  error
	}{
		{"changed selected state", `{"runtimeFeatures":{"adblock":false}}`, true, ErrFeatureConflict},
		{"unknown selected state", `{"runtimeFeatures":{"safe_search":true}}`, true, ErrFeatureUnknown},
		{"unrelated feature changed", `{"runtimeFeatures":{"adblock":true,"safe_search":false}}`, true, nil},
		{"explicit false baseline", `{"runtimeFeatures":{"adblock":false}}`, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			reads, writes := 0, 0
			svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
				reads++
				if writes > 0 {
					return json.RawMessage(`{"runtimeFeatures":{"adblock":false}}`), nil
				}
				return json.RawMessage(tc.raw), nil
			})
			svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				writes++
				value := data["value"].(map[string]any)
				if len(value) != 1 || value["featureName"] != "adblock" {
					t.Fatalf("unexpected upstream data: %+v", data)
				}
				return json.RawMessage(`{"code":200}`), nil
			})
			_, err := svc.SetFeature(context.Background(), "adblock", false, tc.baseline)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v want=%v", err, tc.wantErr)
			}
			if tc.wantErr != nil && (writes != 0 || reads != 1) || tc.wantErr == nil && (writes != 1 || reads != 2) {
				t.Fatalf("reads=%d writes=%d", reads, writes)
			}
		})
	}
}

func TestFeatureFreshResponseCannotBeSubstitutedBySharedCache(t *testing.T) {
	for _, scenario := range []string{"refresh", "unknown preflight", "wrong confirmation", "confirmed response"} {
		t.Run(scenario, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			reads, writes := 0, 0
			// Replace the cache after parsing and caching the source response.
			// Neither a known preflight nor a matching confirmation may come
			// from this unrelated observation.
			svc.vault.Store = &hostPolicyCacheRaceStore{Store: svc.vault.Store, onRules: func() {
				svc.features.Set(FeaturesView{Features: []Feature{{ID: "adblock", Known: true, Enabled: false}}}, time.Now())
			}}
			svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
				reads++
				if scenario == "unknown preflight" {
					return json.RawMessage(`{}`), nil
				}
				if scenario == "confirmed response" && writes > 0 {
					return json.RawMessage(`{"runtimeFeatures":{"adblock":false,"safe_search":true}}`), nil
				}
				return json.RawMessage(`{"runtimeFeatures":{"adblock":true}}`), nil
			})
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				writes++
				return json.RawMessage(`{"code":200}`), nil
			})
			if scenario == "refresh" {
				view, err := svc.RefreshFeatures(context.Background())
				if err != nil || !view.Features[0].Enabled || reads != 1 || writes != 0 {
					t.Fatalf("refresh substituted: %+v %v reads=%d writes=%d", view, err, reads, writes)
				}
				return
			}
			view, err := svc.SetFeature(context.Background(), "adblock", false, true)
			switch scenario {
			case "unknown preflight":
				if !errors.Is(err, ErrFeatureUnknown) || reads != 1 || writes != 0 {
					t.Fatalf("unknown source bypassed: %v reads=%d writes=%d", err, reads, writes)
				}
			case "wrong confirmation":
				if !errors.Is(err, ErrFeatureUncertain) || reads != 2 || writes != 1 {
					t.Fatalf("unrelated cache confirmed: %v reads=%d writes=%d", err, reads, writes)
				}
			case "confirmed response":
				if err != nil || len(view.Features) != 5 || !view.Features[1].Enabled || reads != 2 || writes != 1 {
					t.Fatalf("owned confirmation lost: %+v %v reads=%d writes=%d", view, err, reads, writes)
				}
			}
		})
	}
}

func TestFeatureUnknownRowsReadOnlyAndUnpairedUnknown(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(`{}`), nil })
	view, err := svc.ListFeatures(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range view.Features {
		if feature.Known || feature.Writable {
			t.Fatalf("unknown writable: %+v", feature)
		}
	}
	if err := svc.Unpair(); err != nil {
		t.Fatal(err)
	}
	view, err = svc.ListFeatures(context.Background())
	if err != nil || view.DNS.UnboundSummary != "unknown" || view.DNS.DoHKnown {
		t.Fatalf("unpaired off invented: %+v %v", view, err)
	}
}

func TestListFeaturesWithWarmObservatoryOnly(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.obsCache.Set(ObservatorySnapshot{}, time.Now())
	fetched := 0
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		fetched++
		return json.RawMessage(`{"runtimeFeatures":{"adblock":true}}`), nil
	})
	view, err := svc.ListFeatures(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if fetched != 1 || len(view.Features) == 0 || !view.Features[0].Enabled {
		t.Fatalf("features not loaded: fetched=%d view=%+v", fetched, view)
	}
}

func TestParseInitFeatures_curated(t *testing.T) {
	raw := []byte(`{"mtype":"init","data":{
		"runtimeFeatures":{"adblock":true,"unbound":false,"family_protect":false,"doh":false,"game":true},
		"runtimeDynamicFeatures":{"safe_search":"1","doh":"1"},
		"dohConfig":{"allServers":["cloudflare","google"],"selectedServers":["cloudflare"],"customizedServers":[]},
		"unboundConfig":{"vpnClient":{"state":false}}
	}}`)

	view, err := ParseInitFeatures(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Features) != 5 {
		t.Fatalf("want 5 curated features, got %d: %+v", len(view.Features), view.Features)
	}

	byID := make(map[string]Feature, len(view.Features))
	for _, feature := range view.Features {
		byID[feature.ID] = feature
	}
	if byID["adblock"].Label != "Ad block" || !byID["adblock"].Enabled || byID["adblock"].Confirm {
		t.Fatalf("adblock = %+v", byID["adblock"])
	}
	if byID["safe_search"].Label != "Safe search" || !byID["safe_search"].Enabled || byID["safe_search"].Confirm {
		t.Fatalf("safe_search = %+v", byID["safe_search"])
	}
	if byID["family_protect"].Label != "Family protect" || byID["family_protect"].Enabled || !byID["family_protect"].Confirm {
		t.Fatalf("family_protect = %+v", byID["family_protect"])
	}
	if byID["unbound"].Label != "Unbound" || byID["unbound"].Enabled || !byID["unbound"].Confirm {
		t.Fatalf("unbound = %+v", byID["unbound"])
	}
	if byID["doh"].Label != "DNS over HTTPS" || byID["doh"].Enabled || !byID["doh"].Confirm {
		t.Fatalf("doh = %+v", byID["doh"])
	}
	if _, ok := byID["game"]; ok {
		t.Fatal("non-curated game feature was returned")
	}

	if view.DNS.UnboundEnabled || view.DNS.DoHEnabled {
		t.Fatalf("dns enabled flags = %+v", view.DNS)
	}
	if got := strings.Join(view.DNS.DoHSelected, ","); got != "cloudflare" {
		t.Fatalf("doh selected = %q", got)
	}
	if got := strings.Join(view.DNS.DoHAll, ","); got != "cloudflare,google" {
		t.Fatalf("doh all = %q", got)
	}
	if view.DNS.UnboundSummary != "off · vpnClient off" {
		t.Fatalf("unbound summary = %q", view.DNS.UnboundSummary)
	}
	if view.DNS.ConfigWritable {
		t.Fatal("dns config must remain read-only")
	}
}

func TestParseInitFeatures_nonBoolFallsBackToDynamic(t *testing.T) {
	raw := []byte(`{"mtype":"init","data":{
		"runtimeFeatures":{"adblock":null,"safe_search":"0"},
		"runtimeDynamicFeatures":{"adblock":"1","safe_search":"1"}
	}}`)

	view, err := ParseInitFeatures(raw)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]Feature, len(view.Features))
	for _, feature := range view.Features {
		byID[feature.ID] = feature
	}
	if !byID["adblock"].Enabled || !byID["safe_search"].Enabled {
		t.Fatalf("non-bool runtime values did not fall back: %+v", byID)
	}
}

func TestSetFeature_sendShape(t *testing.T) {
	svc, sent := pairedMutateService(t)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"mtype":"init","data":{"runtimeFeatures":{"adblock":false}}}`), nil
	})
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeCmd {
			t.Fatalf("mtype = %q, want %q", mtype, MTypeCmd)
		}
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})

	view, err := svc.SetFeature(context.Background(), "adblock", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(*sent))
	}
	got := (*sent)[0]
	if got.item != "disableFeature" || got.target != "0.0.0.0" {
		t.Fatalf("sent = %+v", got)
	}
	value, ok := got.data["value"].(map[string]any)
	if !ok || value["featureName"] != "adblock" {
		t.Fatalf("value = %#v", got.data["value"])
	}
	if len(view.Features) != 5 {
		t.Fatalf("returned features = %d", len(view.Features))
	}

	if _, err := svc.SetFeature(context.Background(), "game", true, false); err == nil {
		t.Fatal("unknown feature id should fail")
	}
	if len(*sent) != 1 {
		t.Fatalf("unknown id sent a command: %d", len(*sent))
	}
}
