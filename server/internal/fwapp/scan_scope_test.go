package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func scopePatch(v ScanScopeView) ScanScopePatch {
	yes, no := true, false
	return ScanScopePatch{Revision: v.Revision, DefaultInclusion: &yes, IncludeVPNNetworks: &no}
}
func TestScanScopePreservesRecurrenceRawFieldsAndScopedRuntimeInputs(t *testing.T) {
	s, root := scanScheduleService(t)
	view, e := s.GetScanScope(context.Background())
	if e != nil || !view.Writable {
		t.Fatal(view, e)
	}
	calls := 0
	s.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if kind != MTypeSet || target != "0.0.0.0" || data["item"] != "policy" || len(data) != 2 {
			t.Fatal("not narrow existing-policy setter")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 {
			t.Fatal(value)
		}
		policy := value["weak_password_scan"].(map[string]json.RawMessage)
		if string(policy["state"]) != "true" || string(policy["includeVPNNetworks"]) != "false" || string(policy["cron"]) != `"0 3 * * 1"` || !strings.Contains(string(policy["future"]), "SECRET") {
			t.Fatal("raw policy not preserved", policy)
		}
		root["policy"].(map[string]any)["weak_password_scan"] = policy
		return json.RawMessage(`{"code":200}`), nil
	})
	result, e := s.UpdateScanScope(context.Background(), scopePatch(view))
	if e != nil || calls != 1 || !result.Attempted || !result.Changed || result.Outcome != "stored_scope_observed" || result.View == nil || *result.View.DefaultInclusion != true || *result.View.IncludeVPNNetworks != false || result.View.Cron != view.Cron || *result.View.RuntimeEnabled != false {
		t.Fatal(result, e, calls)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "synthetic-network") {
		t.Fatal("private context escaped")
	}
}
func TestScanScopeMissingInputsAndCustomCadenceReadOnly(t *testing.T) {
	for _, mode := range []string{"missing-policy", "missing-default", "missing-vpn", "missing-timezone", "custom-cron"} {
		t.Run(mode, func(t *testing.T) {
			s, root := scanScheduleService(t)
			policy := root["policy"].(map[string]any)["weak_password_scan"].(map[string]any)
			switch mode {
			case "missing-policy":
				delete(root["policy"].(map[string]any), "weak_password_scan")
			case "missing-default":
				delete(policy, "state")
			case "missing-vpn":
				delete(policy, "includeVPNNetworks")
			case "missing-timezone":
				delete(root, "timezone")
			case "custom-cron":
				policy["cron"] = "0 0 * * *"
			}
			v, e := s.GetScanScope(context.Background())
			if e != nil || v.Writable {
				t.Fatal(v, e)
			}
			s.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				t.Fatal("readonly setter invoked")
				return nil, nil
			})
			r, e := s.UpdateScanScope(context.Background(), scopePatch(v))
			if !errors.Is(e, ErrScanScopeConflict) || r.Attempted {
				t.Fatal(r, e)
			}
		})
	}
}
func TestScanScopeStaleScopeAndRequiredBooleansNeverWrite(t *testing.T) {
	s, root := scanScheduleService(t)
	v, _ := s.GetScanScope(context.Background())
	s.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid/stale setter")
		return nil, nil
	})
	for _, patch := range []ScanScopePatch{{Revision: v.Revision}, {Revision: v.Revision, DefaultInclusion: scopePatch(v).DefaultInclusion}} {
		if r, e := s.UpdateScanScope(context.Background(), patch); !errors.Is(e, ErrScanScopeInvalid) || r.Attempted {
			t.Fatal(r, e)
		}
	}
	root["networkProfiles"].(map[string]any)["synthetic-network"].(map[string]any)["policy"].(map[string]any)["weak_password_scan"].(map[string]any)["state"] = false
	if r, e := s.UpdateScanScope(context.Background(), scopePatch(v)); !errors.Is(e, ErrScanScopeConflict) || r.Attempted {
		t.Fatal(r, e)
	}
}
func TestScanScopeUncertaintyInvalidatesRevisionAndScheduleReplay(t *testing.T) {
	for _, mode := range []string{"transport", "ack", "no-readback", "other-field", "runtime", "scoped"} {
		t.Run(mode, func(t *testing.T) {
			s, root := scanScheduleService(t)
			v, _ := s.GetScanScope(context.Background())
			schedule, _ := s.GetScanSchedule(context.Background())
			calls := 0
			s.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				calls++
				if mode == "transport" {
					return nil, errors.New("private error")
				}
				if mode == "ack" {
					return json.RawMessage(`{"code":201}`), nil
				}
				if mode != "no-readback" {
					policy := data["value"].(map[string]any)["weak_password_scan"].(map[string]json.RawMessage)
					root["policy"].(map[string]any)["weak_password_scan"] = policy
					if mode == "other-field" {
						delete(policy, "future")
					}
					if mode == "runtime" {
						root["runtimeFeatures"].(map[string]any)["weak_password_scan"] = true
					}
					if mode == "scoped" {
						root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["weak_password_scan"].(map[string]any)["state"] = false
					}
				}
				return json.RawMessage(`{"code":200}`), nil
			})
			r, e := s.UpdateScanScope(context.Background(), scopePatch(v))
			if !errors.Is(e, ErrScanScopeUncertain) || !r.Attempted || r.View != nil || r.Changed || r.Outcome != "uncertain" {
				t.Fatal(r, e)
			}
			if _, e = s.UpdateScanScope(context.Background(), scopePatch(v)); !errors.Is(e, ErrScanScopeConflict) || calls != 1 {
				t.Fatal("scope replay submitted", e, calls)
			}
			if _, e = s.UpdateScanSchedule(context.Background(), scanSchedulePatch(schedule)); !errors.Is(e, ErrScanScheduleConflict) || calls != 1 {
				t.Fatal("schedule replay submitted", e, calls)
			}
		})
	}
}
func TestScanScopeUnchangedExplicitFalseDoesNotSubmit(t *testing.T) {
	s, _ := scanScheduleService(t)
	v, _ := s.GetScanScope(context.Background())
	s.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("unchanged write")
		return nil, nil
	})
	r, e := s.UpdateScanScope(context.Background(), ScanScopePatch{Revision: v.Revision, DefaultInclusion: v.DefaultInclusion, IncludeVPNNetworks: v.IncludeVPNNetworks})
	if e != nil || r.Attempted || r.Changed || r.Outcome != "unchanged" {
		t.Fatal(r, e)
	}
}
func TestScanScopeAndScheduleShareRevisionAndSerializeWrites(t *testing.T) {
	s, root := scanScheduleService(t)
	scope, _ := s.GetScanScope(context.Background())
	schedule, _ := s.GetScanSchedule(context.Background())
	calls := 0
	s.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		calls++
		root["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
		return json.RawMessage(`{"code":200}`), nil
	})
	errs := make(chan error, 2)
	start := make(chan struct{})
	go func() { <-start; _, e := s.UpdateScanScope(context.Background(), scopePatch(scope)); errs <- e }()
	go func() {
		<-start
		_, e := s.UpdateScanSchedule(context.Background(), scanSchedulePatch(schedule))
		errs <- e
	}()
	close(start)
	first, second := <-errs, <-errs
	if calls != 1 || !(first == nil && second != nil || first != nil && second == nil) {
		t.Fatal("concurrent editors wrote twice", calls, first, second)
	}
}
func TestScanScopePairingChangeNeverConfirmsOldInputs(t *testing.T) {
	for _, phase := range []string{"preflight", "readback"} {
		t.Run(phase, func(t *testing.T) {
			s, root := scanScheduleService(t)
			view, _ := s.GetScanScope(context.Background())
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
				root["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
				return json.RawMessage(`{"code":200}`), nil
			})
			r, e := s.UpdateScanScope(context.Background(), scopePatch(view))
			if e == nil || r.Changed || phase == "preflight" && writes != 0 || phase == "readback" && (!r.Attempted || r.View != nil) {
				t.Fatal(r, e, reads, writes)
			}
		})
	}
}
