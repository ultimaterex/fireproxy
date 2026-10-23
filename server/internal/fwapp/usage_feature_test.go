package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type usageFeatureFixture struct {
	svc        *Service
	config     *map[string]any
	dynamic    map[string]string
	enabled    bool
	writes     int
	apply      bool
	lag        bool
	afterWrite func()
}

func usageFeatureTestService(t *testing.T) *usageFeatureFixture {
	svc, config, _, profiles := usagePlanCatalogFixture(t)
	profiles["wan-a"] = map[string]any{"uuid": "wan-a", "type": "wan", "intf": "eth0"}
	f := &usageFeatureFixture{svc: svc, config: config, dynamic: map[string]string{"data_plan_alarm": "1", "future": "SECRET"}, apply: true}
	prior := svc.sendFn
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"runtimeDynamicFeatures": f.dynamic, "runtimeFeatures": map[string]any{"data_plan_alarm": true, "data_plan": f.enabled}, "policy": map[string]any{"secret": "SECRET"}})
		return raw, nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "dataPlan" {
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"dataPlan": *config, "enable": f.enabled}})
			return raw, nil
		}
		if mtype == MTypeGet {
			return prior(ctx, creds, mtype, data, target)
		}
		if mtype != MTypeCmd || len(data) != 2 || target != "0.0.0.0" {
			t.Fatal("unexpected mutation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 || value["featureName"] != "data_plan" || (data["item"] != "enableFeature" && data["item"] != "disableFeature") {
			t.Fatal("wrong feature")
		}
		f.writes++
		if f.apply {
			f.dynamic["data_plan"] = "0"
			if data["item"] == "enableFeature" {
				f.dynamic["data_plan"] = "1"
			}
			if !f.lag {
				f.enabled = data["item"] == "enableFeature"
			}
		}
		if f.afterWrite != nil {
			f.afterWrite()
		}
		return json.RawMessage(`{"code":200}`), nil
	})
	return f
}
func TestUsageFeaturePreservingSingleCommandAndExplicitOverride(t *testing.T) {
	f := usageFeatureTestService(t)
	before, _ := json.Marshal(*f.config)
	view, err := f.svc.GetUsageFeature(context.Background())
	if err != nil || !view.CanEnable || view.Override != nil || view.Enabled == nil || *view.Enabled || view.AlarmFeatureEnabled == nil || !*view.AlarmFeatureEnabled {
		t.Fatalf("view %+v %v", view, err)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatal("private fields exposed")
	}
	on := true
	result, err := f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: view.Revision, Enabled: &on})
	if err != nil || !result.Changed || !result.Attempted || f.writes != 1 || result.View.Override == nil || !*result.View.Override {
		t.Fatalf("update %+v %v", result, err)
	}
	after, _ := json.Marshal(*f.config)
	if string(before) != string(after) || f.dynamic["data_plan_alarm"] != "1" || f.dynamic["future"] != "SECRET" {
		t.Fatal("unrelated changes")
	}
	result, err = f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: result.View.Revision, Enabled: &on})
	if err != nil || result.Changed || result.Attempted || f.writes != 1 {
		t.Fatal("no-op wrote")
	}
}
func TestUsageFeatureRejectsStaleInvalidAndAmbiguousActivation(t *testing.T) {
	f := usageFeatureTestService(t)
	view, _ := f.svc.GetUsageFeature(context.Background())
	on := true
	(*f.config)["date"] = json.Number("16")
	if _, err := f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: view.Revision, Enabled: &on}); !errors.Is(err, ErrUsageFeatureConflict) || f.writes != 0 {
		t.Fatal("stale plan activated")
	}
	(*f.config)["future"] = "SECRET"
	view, _ = f.svc.GetUsageFeature(context.Background())
	if view.CanEnable {
		t.Fatal("ambiguous plan enabled")
	}
	if _, err := f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: view.Revision, Enabled: &on}); !errors.Is(err, ErrUsageFeatureInvalid) || f.writes != 0 {
		t.Fatal("ambiguous plan activated")
	}
	off := false
	if _, err := f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: view.Revision, Enabled: &off}); err != nil || f.writes != 1 {
		t.Fatal("safe disable blocked", err)
	}
	if _, err := f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: view.Revision}); !errors.Is(err, ErrUsageFeatureInvalid) {
		t.Fatal("missing explicit state accepted")
	}
}
func TestUsageFeatureUncertainAckLagPlanRaceAndPairChange(t *testing.T) {
	for _, kind := range []string{"ack", "lag", "plan", "pair"} {
		f := usageFeatureTestService(t)
		view, _ := f.svc.GetUsageFeature(context.Background())
		switch kind {
		case "ack":
			f.apply = false
		case "lag":
			f.lag = true
		case "plan":
			f.afterWrite = func() { (*f.config)["date"] = json.Number("16") }
		case "pair":
			f.afterWrite = func() { f.svc.pairGeneration++ }
		}
		on := true
		result, err := f.svc.UpdateUsageFeature(context.Background(), UsageFeaturePatch{Revision: view.Revision, Enabled: &on})
		if !errors.Is(err, ErrUsageFeatureUncertain) || result.Changed || !result.Attempted || f.writes != 1 {
			t.Fatalf("%s unverified %+v %v", kind, result, err)
		}
	}
}
func TestUsageFeatureRequiresExplicitDynamicInventory(t *testing.T) {
	for _, raw := range []string{`{}`, `{"runtimeDynamicFeatures":null}`, `{"runtimeDynamicFeatures":{"data_plan":true}}`, `{"runtimeDynamicFeatures":{"data_plan":"unexpected"}}`} {
		f := usageFeatureTestService(t)
		f.svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(raw), nil })
		if _, err := f.svc.GetUsageFeature(context.Background()); !errors.Is(err, ErrUsageFeatureUnavailable) {
			t.Fatal("unproven override writable")
		}
	}
}

func TestUsageFeatureRequiresExplicitConsistentRuntimeFeature(t *testing.T) {
	for _, raw := range []string{`{"runtimeDynamicFeatures":{},"runtimeFeatures":{}}`, `{"runtimeDynamicFeatures":{},"runtimeFeatures":{"data_plan":null}}`, `{"runtimeDynamicFeatures":{},"runtimeFeatures":{"data_plan":true}}`} {
		f := usageFeatureTestService(t)
		f.svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(raw), nil })
		if _, err := f.svc.GetUsageFeature(context.Background()); !errors.Is(err, ErrUsageFeatureUnavailable) {
			t.Fatal("unsupported or contradictory runtime feature accepted")
		}
	}
}
