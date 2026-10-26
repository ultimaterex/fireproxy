package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func scanScheduleFixture() map[string]any {
	return map[string]any{
		"timezone":        "America/New_York",
		"policy":          map[string]any{"weak_password_scan": map[string]any{"cron": "0 3 * * 1", "state": false, "includeVPNNetworks": true, "ts": 1234, "future": map[string]any{"credential": "SECRET", "unknown": []any{true, nil, "value"}}}, "unrelated": "SECRET"},
		"runtimeFeatures": map[string]any{"weak_password_scan": false},
		"hosts":           []any{map[string]any{"mac": "02:00:00:00:00:01", "policy": map[string]any{"weak_password_scan": map[string]any{"state": true}, "tags": []string{"7"}}, "lastActive": 1}},
		"tags":            map[string]any{"7": map[string]any{"uid": "7", "policy": map[string]any{"weak_password_scan": map[string]any{"state": false}}}},
		"networkProfiles": map[string]any{"synthetic-network": map[string]any{"uuid": "synthetic-network", "policy": map[string]any{"weak_password_scan": map[string]any{"state": true}}}},
	}
}
func scanScheduleService(t *testing.T) (*Service, map[string]any) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	root := scanScheduleFixture()
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { raw, _ := json.Marshal(root); return raw, nil })
	return svc, root
}
func scanSchedulePatch(view ScanScheduleView) ScanSchedulePatch {
	weekday, hour, minute := 2, 4, 30
	return ScanSchedulePatch{Revision: view.Revision, Weekday: &weekday, Hour: &hour, Minute: &minute}
}

func TestScanSchedulePreservesRawPolicyAndIndependentInputs(t *testing.T) {
	svc, root := scanScheduleService(t)
	view, err := svc.GetScanSchedule(context.Background())
	if err != nil || !view.Writable || view.Schedule == nil || view.Timezone != "America/New_York" || view.DefaultInclusion == nil || *view.DefaultInclusion || view.IncludeVPNNetworks == nil || !*view.IncludeVPNNetworks || view.RuntimeEnabled == nil || *view.RuntimeEnabled || view.ScopeCoverage != "reported_inputs_only" {
		t.Fatalf("view %+v %v", view, err)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "synthetic-network") {
		t.Fatal("raw input context escaped")
	}
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeSet || target != "0.0.0.0" || data["item"] != "policy" || len(data) != 2 {
			t.Fatalf("wrong schedule-only operation %s %s %+v", mtype, target, data)
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 {
			t.Fatal("changed unrelated global policy")
		}
		policy := value["weak_password_scan"].(map[string]json.RawMessage)
		before := root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)
		expected := map[string]any{}
		for key, value := range before {
			expected[key] = value
		}
		expected["cron"] = "30 4 * * 2"
		if string(scanScheduleCanonical(policy)) != string(scanScheduleCanonical(expected)) {
			t.Fatalf("unknown/default/VPN/ts fields lost: %s", scanScheduleCanonical(policy))
		}
		root["policy"].(map[string]any)["weak_password_scan"] = policy
		return json.RawMessage(`{"code":200}`), nil
	})
	patch := scanSchedulePatch(view)
	result, err := svc.UpdateScanSchedule(context.Background(), patch)
	if err != nil || !result.Changed || !result.Attempted || result.Outcome != "stored_schedule_observed" || result.View == nil || result.View.Cron != "30 4 * * 2" || result.View.Schedule == nil || *result.View.Schedule != (WeeklyScanSchedule{Weekday: 2, Hour: 4, Minute: 30}) || calls != 1 {
		t.Fatalf("result %+v %v calls%d", result, err, calls)
	}
	result, err = svc.UpdateScanSchedule(context.Background(), patch)
	if !errors.Is(err, ErrScanScheduleConflict) || result.Attempted || calls != 1 {
		t.Fatal("stale review repeated a setter")
	}
}

func TestScanScheduleWeeklyNoopAndExplicitReplacementOnly(t *testing.T) {
	for _, cron := range []string{"30 4 * * 2", "0 30 4 * * 2"} {
		t.Run(cron, func(t *testing.T) {
			svc, root := scanScheduleService(t)
			root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)["cron"] = cron
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				t.Fatal("same weekly tuple rewrote formatting")
				return nil, nil
			})
			view, _ := svc.GetScanSchedule(context.Background())
			result, err := svc.UpdateScanSchedule(context.Background(), scanSchedulePatch(view))
			if err != nil || result.Changed || result.Attempted || result.Outcome != "unchanged" || result.View.Cron != cron {
				t.Fatalf("no-op %+v %v", result, err)
			}
		})
	}
	svc, root := scanScheduleService(t)
	root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)["cron"] = "0 0 * * *"
	view, err := svc.GetScanSchedule(context.Background())
	if err != nil || !view.Writable || view.Schedule != nil || view.Cron != "0 0 * * *" {
		t.Fatalf("unrecognized existing cron hidden/guessed %+v %v", view, err)
	}
}

func TestScanScheduleReadonlyMissingPolicyCronAndSourceTimezone(t *testing.T) {
	for _, kind := range []string{"policy", "cron", "timezone", "invalid_timezone", "local_timezone", "malformed_policy"} {
		t.Run(kind, func(t *testing.T) {
			svc, root := scanScheduleService(t)
			switch kind {
			case "policy":
				delete(root, "policy")
			case "cron":
				delete(root["policy"].(map[string]any)["weak_password_scan"].(map[string]any), "cron")
			case "timezone":
				delete(root, "timezone")
			case "invalid_timezone":
				root["timezone"] = "not/a-zone"
			case "local_timezone":
				root["timezone"] = "Local"
			case "malformed_policy":
				root["policy"].(map[string]any)["weak_password_scan"] = false
			}
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				t.Fatal("created schedule from missing/unknown source")
				return nil, nil
			})
			view, err := svc.GetScanSchedule(context.Background())
			if err != nil || view.Writable || len(view.Revision) != 64 {
				t.Fatalf("readonly %+v %v", view, err)
			}
			result, err := svc.UpdateScanSchedule(context.Background(), scanSchedulePatch(view))
			if !errors.Is(err, ErrScanScheduleConflict) || result.Attempted {
				t.Fatal("readonly config was mutated")
			}
		})
	}
}

func TestScanScheduleRequiredFieldsAndBoundsNeverSend(t *testing.T) {
	svc, _ := scanScheduleService(t)
	view, _ := svc.GetScanSchedule(context.Background())
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid patch reached setter")
		return nil, nil
	})
	for _, edit := range []func(*ScanSchedulePatch){func(p *ScanSchedulePatch) { p.Weekday = nil }, func(p *ScanSchedulePatch) { p.Hour = nil }, func(p *ScanSchedulePatch) { p.Minute = nil }, func(p *ScanSchedulePatch) { v := 7; p.Weekday = &v }, func(p *ScanSchedulePatch) { v := 24; p.Hour = &v }, func(p *ScanSchedulePatch) { v := -1; p.Minute = &v }, func(p *ScanSchedulePatch) { p.Revision = "bad" }} {
		patch := scanSchedulePatch(view)
		edit(&patch)
		if _, err := svc.UpdateScanSchedule(context.Background(), patch); !errors.Is(err, ErrScanScheduleInvalid) {
			t.Fatalf("bad patch %+v %v", patch, err)
		}
	}
}

func TestScanSchedulePreflightBindsScopeRuntimeAndPolicyButNotTelemetry(t *testing.T) {
	for _, kind := range []string{"membership", "scope_policy", "runtime", "timezone", "opaque_policy"} {
		t.Run(kind, func(t *testing.T) {
			svc, root := scanScheduleService(t)
			view, _ := svc.GetScanSchedule(context.Background())
			switch kind {
			case "membership":
				root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["tags"] = []string{"8"}
			case "scope_policy":
				root["tags"].(map[string]any)["7"].(map[string]any)["policy"].(map[string]any)["weak_password_scan"] = map[string]any{"state": true}
			case "runtime":
				root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
			case "timezone":
				root["timezone"] = "UTC"
			case "opaque_policy":
				root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)["extra"] = "SECRET"
			}
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				t.Fatal("stale input revision overwrote source")
				return nil, nil
			})
			result, err := svc.UpdateScanSchedule(context.Background(), scanSchedulePatch(view))
			if !errors.Is(err, ErrScanScheduleConflict) || result.Attempted {
				t.Fatalf("stale %s %+v %v", kind, result, err)
			}
		})
	}
	svc, root := scanScheduleService(t)
	before, _ := svc.GetScanSchedule(context.Background())
	root["hosts"].([]any)[0].(map[string]any)["lastActive"] = 12345
	after, _ := svc.GetScanSchedule(context.Background())
	if before.Revision != after.Revision {
		t.Fatal("unrelated telemetry invalidates review")
	}
}

func TestScanScheduleAmbiguityAndAsyncRollbackDoNotConfirmApply(t *testing.T) {
	for _, kind := range []string{"transport", "reverted", "opaque_lost", "runtime_changed", "response_error", "pair_changed"} {
		t.Run(kind, func(t *testing.T) {
			svc, root := scanScheduleService(t)
			view, _ := svc.GetScanSchedule(context.Background())
			calls := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				calls++
				if kind == "transport" {
					return nil, errors.New("SECRET")
				}
				if kind == "response_error" {
					return json.RawMessage(`{"code":500,"message":"SECRET"}`), nil
				}
				if kind == "pair_changed" {
					svc.pairGeneration++
				}
				policy := data["value"].(map[string]any)["weak_password_scan"].(map[string]json.RawMessage)
				if kind == "opaque_lost" {
					delete(policy, "future")
				}
				if kind != "reverted" {
					root["policy"].(map[string]any)["weak_password_scan"] = policy
				}
				if kind == "runtime_changed" {
					root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
				}
				return json.RawMessage(`{"code":200}`), nil
			})
			patch := scanSchedulePatch(view)
			result, err := svc.UpdateScanSchedule(context.Background(), patch)
			if err == nil || result.Changed || !result.Attempted || result.Outcome != "uncertain" || result.View != nil || calls != 1 {
				t.Fatalf("false confirmation %s %+v %v", kind, result, err)
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "SECRET") {
				t.Fatal("private payload escaped")
			}
			_, _ = svc.UpdateScanSchedule(context.Background(), patch)
			if calls != 1 {
				t.Fatal("ambiguous review automatically retried")
			}
		})
	}
}

func TestScanScheduleConcurrentAmbiguousSameReviewSendsOnce(t *testing.T) {
	svc, _ := scanScheduleService(t)
	view, _ := svc.GetScanSchedule(context.Background())
	patch := scanSchedulePatch(view)
	var calls atomic.Int32
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		calls.Add(1)
		return nil, fmt.Errorf("ambiguous")
	})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = svc.UpdateScanSchedule(context.Background(), patch) }()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("duplicate setters %d", calls.Load())
	}
}

func TestScanScheduleWeeklyGrammarRejectsSignedAndCustomFields(t *testing.T) {
	for _, cron := range []string{"+0 0 * * 0", "-0 0 * * 0", "0 +0 * * 0", "0 -0 * * 0", "0 0 * * +1", "0 0 * * -0", "０ 0 * * 0", "0 0 * * 1,2", "0 0 * * MON", "0 0 1 * 0", "*/5 0 * * 0", "1 0 0 * * 0"} {
		if schedule := parseWeeklyScanSchedule(cron); schedule != nil {
			t.Fatalf("unsupported existing cron mislabelled weekly: %q %+v", cron, schedule)
		}
	}
	for _, cron := range []string{"0 0 * * 0", "00 03 * * 01", "0 30 4 * * 2"} {
		if schedule := parseWeeklyScanSchedule(cron); schedule == nil {
			t.Fatalf("supported weekly cron rejected: %q", cron)
		}
	}
}

func TestScanScheduleUnknownIndependentStatesStayUnknownAndUnchanged(t *testing.T) {
	svc, root := scanScheduleService(t)
	policy := root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)
	policy["state"] = "future-state"
	delete(policy, "includeVPNNetworks")
	delete(root, "runtimeFeatures")
	view, err := svc.GetScanSchedule(context.Background())
	if err != nil || !view.Writable || view.DefaultInclusion != nil || view.IncludeVPNNetworks != nil || view.RuntimeEnabled != nil {
		t.Fatalf("unknown source inputs inferred %+v %v", view, err)
	}
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		next := data["value"].(map[string]any)["weak_password_scan"].(map[string]json.RawMessage)
		if string(next["state"]) != `"future-state"` {
			t.Fatal("unknown default inclusion replaced")
		}
		if _, exists := next["includeVPNNetworks"]; exists {
			t.Fatal("missing VPN field synthesized")
		}
		root["policy"].(map[string]any)["weak_password_scan"] = next
		return json.RawMessage(`{"code":200}`), nil
	})
	result, err := svc.UpdateScanSchedule(context.Background(), scanSchedulePatch(view))
	if err != nil || result.View == nil || result.View.DefaultInclusion != nil || result.View.IncludeVPNNetworks != nil || result.View.RuntimeEnabled != nil {
		t.Fatalf("unknown inputs not preserved %+v %v", result, err)
	}
}

func TestScanScheduleReadbackMembershipChangeIsUncertain(t *testing.T) {
	svc, root := scanScheduleService(t)
	view, _ := svc.GetScanSchedule(context.Background())
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		root["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
		root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["tags"] = []string{"8"}
		return json.RawMessage(`{"code":200}`), nil
	})
	result, err := svc.UpdateScanSchedule(context.Background(), scanSchedulePatch(view))
	if !errors.Is(err, ErrScanScheduleUncertain) || !result.Attempted || result.Changed || result.View != nil {
		t.Fatalf("changed target inputs confirmed %+v %v", result, err)
	}
}
