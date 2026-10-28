package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestScanOverrideStatesKeepNullDistinctFromMissing(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		present  bool
		want     string
		writable bool
	}{
		{"", false, "unset", true},
		{`{"state":true}`, true, "include", true},
		{`{"state":false}`, true, "inherit", true},
		{`{"state":null}`, true, "exclude", true},
		{`null`, true, "unknown", false},
		{`{}`, true, "unknown", false},
		{`{"state":"false"}`, true, "unknown", false},
	} {
		got, writable, _ := scanOverrideState(json.RawMessage(tc.raw), tc.present)
		if got != tc.want || writable != tc.writable {
			t.Fatalf("raw %q: got %q, writable %v", tc.raw, got, writable)
		}
	}
}

func TestScanOverrideReadbackAndReplay(t *testing.T) {
	s, root := scanScheduleService(t)
	host := root["hosts"].([]any)[0].(map[string]any)
	policy := host["policy"].(map[string]any)
	policy["weak_password_scan"].(map[string]any)["future"] = "preserve"
	view, err := s.GetScanPolicyControls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if kind != MTypeSet || target != "02:00:00:00:00:01" || data["item"] != "policy" {
			t.Fatalf("unexpected command %s %s %v", kind, target, data)
		}
		override := data["value"].(map[string]any)["weak_password_scan"].(map[string]json.RawMessage)
		if string(override["state"]) != "null" || string(override["future"]) != `"preserve"` {
			t.Fatalf("override not preserved: %v", override)
		}
		policy["weak_password_scan"] = override
		return json.RawMessage(`{"code":200}`), nil
	})
	patch := ScanTargetOverridePatch{Revision: view.Revision, Kind: "device", ID: "02:00:00:00:00:01", State: "exclude"}
	result, err := s.UpdateScanTargetOverride(context.Background(), patch)
	if err != nil || !result.Attempted || !result.Changed || result.Outcome != "stored_override_observed" || calls != 1 {
		t.Fatalf("result %+v %v, calls %d", result, err, calls)
	}
	if _, err = s.UpdateScanTargetOverride(context.Background(), patch); !errors.Is(err, ErrScanControlsConflict) || calls != 1 {
		t.Fatalf("stale replay: %v calls %d", err, calls)
	}
}

func TestScanOverrideUncertainInvalidatesOtherEditors(t *testing.T) {
	for _, mode := range []string{"transport", "missing-readback", "unrelated-drift"} {
		t.Run(mode, func(t *testing.T) {
			s, root := scanScheduleService(t)
			view, err := s.GetScanPolicyControls(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			schedule, err := s.GetScanSchedule(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			s.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				calls++
				if mode == "transport" {
					return nil, errors.New("private transport error")
				}
				if mode == "unrelated-drift" {
					policy := root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)
					policy["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
					root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
				}
				return json.RawMessage(`{"code":200}`), nil
			})
			patch := ScanTargetOverridePatch{Revision: view.Revision, Kind: "device", ID: "02:00:00:00:00:01", State: "exclude"}
			result, err := s.UpdateScanTargetOverride(context.Background(), patch)
			if !errors.Is(err, ErrScanControlsUncertain) || !result.Attempted || result.Changed || result.View != nil {
				t.Fatalf("uncertainty lost: %+v %v", result, err)
			}
			if _, err = s.UpdateScanTargetOverride(context.Background(), patch); !errors.Is(err, ErrScanControlsConflict) || calls != 1 {
				t.Fatal("stale override repeated", err, calls)
			}
			if _, err = s.UpdateScanSchedule(context.Background(), scanSchedulePatch(schedule)); !errors.Is(err, ErrScanScheduleConflict) || calls != 1 {
				t.Fatal("stale schedule repeated", err, calls)
			}
		})
	}
}

func TestScanRuntimeReadbackAndStaleReplay(t *testing.T) {
	s, root := scanScheduleService(t)
	view, err := s.GetScanPolicyControls(context.Background())
	if err != nil || !view.RuntimeWritable {
		t.Fatalf("view %+v %v", view, err)
	}
	calls := 0
	s.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if kind != MTypeCmd || target != "0.0.0.0" || data["item"] != "enableFeature" || data["value"].(map[string]any)["featureName"] != "weak_password_scan" {
			t.Fatalf("unexpected operation %s %s %v", kind, target, data)
		}
		root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
		root["runtimeDynamicFeatures"] = map[string]any{"weak_password_scan": "1"}
		return json.RawMessage(`{"code":200}`), nil
	})
	enabled := true
	patch := ScanRuntimePatch{Revision: view.Revision, Enabled: &enabled}
	result, err := s.UpdateScanRuntime(context.Background(), patch)
	if err != nil || !result.Attempted || !result.Changed || result.Outcome != "reported_runtime_observed" || result.View == nil || calls != 1 {
		t.Fatalf("result %+v %v calls %d", result, err, calls)
	}
	if _, err = s.UpdateScanRuntime(context.Background(), patch); !errors.Is(err, ErrScanControlsConflict) || calls != 1 {
		t.Fatal("stale runtime request repeated", err, calls)
	}
}

func TestScanControlsDoNotRequireWeeklySchedule(t *testing.T) {
	for _, mode := range []string{"missing-policy", "custom-cadence", "missing-timezone"} {
		t.Run(mode, func(t *testing.T) {
			s, root := scanScheduleService(t)
			switch mode {
			case "missing-policy":
				delete(root["policy"].(map[string]any), "weak_password_scan")
			case "custom-cadence":
				root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)["cron"] = "0 0 * * *"
			case "missing-timezone":
				delete(root, "timezone")
			}
			view, err := s.GetScanPolicyControls(context.Background())
			if err != nil || view.Context.Writable || !view.RuntimeWritable {
				t.Fatalf("view %+v %v", view, err)
			}
			var selected *ScanTargetOverride
			for i := range view.Scopes {
				if view.Scopes[i].Kind == "device" {
					selected = &view.Scopes[i]
				}
			}
			if selected == nil || !selected.Writable {
				t.Fatal("valid scoped input incorrectly depends on weekly schedule")
			}
			calls := 0
			s.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				calls++
				root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
				return json.RawMessage(`{"code":200}`), nil
			})
			result, err := s.UpdateScanTargetOverride(context.Background(), ScanTargetOverridePatch{Revision: view.Revision, Kind: "device", ID: selected.ID, State: "exclude"})
			if err != nil || !result.Changed || calls != 1 {
				t.Fatalf("result %+v %v calls %d", result, err, calls)
			}
			view, err = s.GetScanPolicyControls(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			s.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
				calls++
				if kind != MTypeCmd || target != "0.0.0.0" || data["item"] != "enableFeature" {
					t.Fatal("unexpected runtime command", kind, data, target)
				}
				root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
				root["runtimeDynamicFeatures"] = map[string]any{"weak_password_scan": "1"}
				return json.RawMessage(`{"code":200}`), nil
			})
			enabled := true
			result, err = s.UpdateScanRuntime(context.Background(), ScanRuntimePatch{Revision: view.Revision, Enabled: &enabled})
			if err != nil || !result.Changed || calls != 2 {
				t.Fatalf("runtime result %+v %v calls %d", result, err, calls)
			}
		})
	}
}

func TestScanRuntimeAmbiguousResultDoesNotConfirmOrRetry(t *testing.T) {
	for _, mode := range []string{"transport", "ack", "no-readback", "scope-drift"} {
		t.Run(mode, func(t *testing.T) {
			s, root := scanScheduleService(t)
			view, err := s.GetScanPolicyControls(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			s.SetSendFn(func(_ context.Context, _ Creds, _ string, _ map[string]any, _ string) (json.RawMessage, error) {
				calls++
				if mode == "transport" {
					return nil, errors.New("private error")
				}
				if mode == "ack" {
					return json.RawMessage(`{"code":500}`), nil
				}
				if mode == "scope-drift" {
					root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
					root["runtimeDynamicFeatures"] = map[string]any{"weak_password_scan": "1"}
					root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["weak_password_scan"] = map[string]any{"state": false}
				}
				return json.RawMessage(`{"code":200}`), nil
			})
			enabled := true
			patch := ScanRuntimePatch{Revision: view.Revision, Enabled: &enabled}
			result, err := s.UpdateScanRuntime(context.Background(), patch)
			if !errors.Is(err, ErrScanControlsUncertain) || !result.Attempted || result.Changed || result.View != nil {
				t.Fatalf("unconfirmed result %+v %v", result, err)
			}
			if _, err = s.UpdateScanRuntime(context.Background(), patch); !errors.Is(err, ErrScanControlsConflict) || calls != 1 {
				t.Fatalf("replayed %v calls %d", err, calls)
			}
		})
	}
}

func TestScanOverrideUsesExactNetworkAndTagTargets(t *testing.T) {
	for _, tc := range []struct{ kind, id, collection, state, target string }{
		{"network", "synthetic-network", "networkProfiles", "inherit", "network:synthetic-network"},
		{"tag", "7", "tags", "include", "tag:7"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s, root := scanScheduleService(t)
			view, err := s.GetScanPolicyControls(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			s.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
				calls++
				if kind != MTypeSet || target != tc.target {
					t.Fatalf("unexpected target %s %s", kind, target)
				}
				root[tc.collection].(map[string]any)[tc.id].(map[string]any)["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
				return json.RawMessage(`{"code":200}`), nil
			})
			result, err := s.UpdateScanTargetOverride(context.Background(), ScanTargetOverridePatch{Revision: view.Revision, Kind: tc.kind, ID: tc.id, State: tc.state})
			if err != nil || !result.Changed || calls != 1 {
				t.Fatalf("result %+v %v calls %d", result, err, calls)
			}
		})
	}
}

func TestScanOverridePairingChangeDoesNotConfirm(t *testing.T) {
	for _, phase := range []string{"preflight", "readback"} {
		t.Run(phase, func(t *testing.T) {
			s, root := scanScheduleService(t)
			view, err := s.GetScanPolicyControls(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			reads, writes := 0, 0
			s.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
				reads++
				if phase == "preflight" && reads == 1 || phase == "readback" && reads == 2 {
					s.Unpair()
				}
				raw, _ := json.Marshal(root)
				return raw, nil
			})
			s.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				writes++
				root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
				return json.RawMessage(`{"code":200}`), nil
			})
			result, err := s.UpdateScanTargetOverride(context.Background(), ScanTargetOverridePatch{Revision: view.Revision, Kind: "device", ID: "02:00:00:00:00:01", State: "exclude"})
			if err == nil || result.Changed || phase == "preflight" && writes != 0 || phase == "readback" && (!result.Attempted || result.View != nil) {
				t.Fatalf("result %+v %v reads %d writes %d", result, err, reads, writes)
			}
		})
	}
}

func TestScanTargetsRejectDuplicateDeviceIdentity(t *testing.T) {
	root := map[string]json.RawMessage{
		"hosts":           json.RawMessage(`[{"mac":"aa:bb:cc:dd:ee:ff","policy":{}},{"mac":"AA:BB:CC:DD:EE:FF","policy":{}}]`),
		"networkProfiles": json.RawMessage(`{}`), "tags": json.RawMessage(`{}`),
	}
	if _, _, _, _, err := parseScanTargets(root); err == nil {
		t.Fatal("duplicate normalized identity accepted")
	}
}
