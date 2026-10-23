package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func usagePlanTestService(t *testing.T) (*Service, *map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	config := map[string]any{"total": json.Number("1000000000000"), "date": json.Number("15"), "wanConfs": map[string]any{"wan-a": map[string]any{"total": json.Number("500000000000"), "date": json.Number("20"), "enable": true, "opaque": map[string]any{"counter": json.Number("9007199254740993")}}, "wan-b": map[string]any{"enable": false}}}
	writes := new(int)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "networkProfiles" {
			return json.RawMessage(`{"code":200,"data":{"networkProfiles":{}}}`), nil
		}
		if data["item"] != "dataPlan" {
			t.Fatal("unexpected item")
		}
		if mtype == MTypeGet {
			if data["item"] == "networkProfiles" {
				return json.RawMessage(`{"code":200,"data":{"networkProfiles":{}}}`), nil
			}
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"dataPlan": config, "enable": false}})
			return raw, nil
		}
		if mtype != MTypeSet || target != "0.0.0.0" {
			t.Fatal("unexpected operation")
		}
		value := data["value"].(map[string]any)
		for key := range value {
			if key != "total" && key != "date" && key != "wanConfs" {
				t.Fatal("unsupported top-level passed")
			}
		}
		config = value
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	return svc, &config, writes
}
func TestUsagePlanPreservesNestedFieldsAndExactScopes(t *testing.T) {
	svc, config, writes := usagePlanTestService(t)
	view, err := svc.GetUsagePlan(context.Background())
	if err != nil || !view.Writable || view.FeatureEnabled == nil || *view.FeatureEnabled || len(view.WANs) != 2 {
		t.Fatal("plan read")
	}
	total := int64(750000000000)
	day := 21
	patch := UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", UsagePlanScope: UsagePlanScope{TotalBytes: &total, ResetDay: &day}}}}
	result, err := svc.UpdateUsagePlan(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatalf("update %v %+v", err, result)
	}
	if (*config)["total"] != json.Number("1000000000000") || (*config)["date"] != json.Number("15") {
		t.Fatal("global plan changed")
	}
	wans := (*config)["wanConfs"].(map[string]any)
	wan := wans["wan-a"].(map[string]any)
	if wan["enable"] != true || wans["wan-b"] == nil || wan["opaque"].(map[string]any)["counter"] != json.Number("9007199254740993") {
		t.Fatal("nested configuration lost")
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "opaque") || strings.Contains(string(raw), "9007199254740993") {
		t.Fatal("private plan leaked")
	}
	history, _ := json.Marshal(UsagePlanHistory(result.View, patch))
	if strings.Contains(string(history), "wan-a") || strings.Contains(string(history), "enable") || strings.Contains(string(history), "opaque") {
		t.Fatal("history overexposed")
	}
	patch.Revision = result.View.Revision
	result, err = svc.UpdateUsagePlan(context.Background(), patch)
	if err != nil || result.Changed || *writes != 1 {
		t.Fatal("no-op wrote")
	}
}
func TestUsagePlanBlocksLossyAndUnsupportedSourceShapes(t *testing.T) {
	for _, raw := range []string{`{"dataPlan":{"enable":true,"total":1}}`, `{"dataPlan":{"future":"SECRET","date":2}}`, `{"dataPlan":{"date":0}}`, `{"dataPlan":{"date":32}}`, `{"dataPlan":{"total":9007199254740992}}`, `{"dataPlan":{"total":"10"}}`, `{"dataPlan":{"wanConfs":null}}`, `{"dataPlan":{"wanConfs":{"wan":false}}}`, `{"dataPlan":null}`} {
		state, err := parseUsagePlan(json.RawMessage(`{"code":200,"data":` + raw + `}`))
		if err != nil || state.view.Writable || state.view.BlockedReason == "" {
			t.Fatal("unsafe shape became writable")
		}
		encoded, _ := json.Marshal(state.view)
		if strings.Contains(string(encoded), "SECRET") {
			t.Fatal("blocked shape leaked")
		}
	}
	svc, config, writes := usagePlanTestService(t)
	(*config)["future"] = "SECRET"
	view, _ := svc.GetUsagePlan(context.Background())
	day := 1
	if _, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, UsagePlanScope: UsagePlanScope{ResetDay: &day}}); !errors.Is(err, ErrUsagePlanBlocked) || *writes != 0 {
		t.Fatal("lossy setter accepted")
	}
	state, err := parseUsagePlan(json.RawMessage(`{"code":200,"data":{"dataPlan":{"date":null,"total":0,"wanConfs":{"wan-a":{"enable":true}}}}}`))
	if err != nil || !state.view.Writable || state.view.ResetDay != nil || state.view.TotalBytes == nil || *state.view.TotalBytes != 0 || state.view.WANs[0].TotalBytes != nil {
		t.Fatal("missing values inferred")
	}
}
func TestUsagePlanValidationAndConflictNeverWrite(t *testing.T) {
	svc, config, writes := usagePlanTestService(t)
	view, _ := svc.GetUsagePlan(context.Background())
	zero := int64(0)
	huge := maxPlanBytes + 1
	badDay := 32
	day := 1
	for _, patch := range []UsagePlanPatch{{Revision: view.Revision, UsagePlanScope: UsagePlanScope{TotalBytes: &zero}}, {Revision: view.Revision, UsagePlanScope: UsagePlanScope{TotalBytes: &huge}}, {Revision: view.Revision, UsagePlanScope: UsagePlanScope{ResetDay: &badDay}}, {Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "new-wan", UsagePlanScope: UsagePlanScope{ResetDay: &day}}}}, {Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a"}, {ID: "wan-a"}}}} {
		if _, err := svc.UpdateUsagePlan(context.Background(), patch); !errors.Is(err, ErrUsagePlanInvalid) || *writes != 0 {
			t.Fatalf("invalid patch wrote: %v", err)
		}
	}
	(*config)["date"] = json.Number("16")
	if _, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, UsagePlanScope: UsagePlanScope{ResetDay: &day}}); !errors.Is(err, ErrUsagePlanConflict) || *writes != 0 {
		t.Fatal("stale plan wrote")
	}
}
func TestUsagePlanReadbackRequiredAndNoRetry(t *testing.T) {
	for _, fail := range []bool{false, true} {
		svc, config, writes := usagePlanTestService(t)
		view, _ := svc.GetUsagePlan(context.Background())
		day := 1
		svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
			if mtype == MTypeGet {
				if data["item"] == "networkProfiles" {
					return json.RawMessage(`{"code":200,"data":{"networkProfiles":{}}}`), nil
				}
				raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"dataPlan": *config}})
				return raw, nil
			}
			*writes++
			if fail {
				return nil, errors.New("SECRET")
			}
			return json.RawMessage(`{"code":200}`), nil
		})
		result, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, UsagePlanScope: UsagePlanScope{ResetDay: &day}})
		if !errors.Is(err, ErrUsagePlanUncertain) || result.Changed || *writes != 1 || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("uncertain outcome accepted/retried")
		}
	}
}

func TestUsagePlanWANInheritancePreservesAlarmAndUnknownFields(t *testing.T) {
	svc, config, writes := usagePlanTestService(t)
	view, _ := svc.GetUsagePlan(context.Background())
	patch := UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", InheritTotal: true, InheritResetDay: true}}}
	result, err := svc.UpdateUsagePlan(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatalf("inherit %+v %v", result, err)
	}
	wans := (*config)["wanConfs"].(map[string]any)
	wan := wans["wan-a"].(map[string]any)
	if _, exists := wan["total"]; exists {
		t.Fatal("limit retained")
	}
	if _, exists := wan["date"]; exists {
		t.Fatal("reset retained")
	}
	if wan["enable"] != true || wan["opaque"].(map[string]any)["counter"] != json.Number("9007199254740993") || wans["wan-b"].(map[string]any)["enable"] != false {
		t.Fatal("alarm or unknown values lost")
	}
	if (*config)["date"] != json.Number("15") || (*config)["total"] != json.Number("1000000000000") || result.View.WANs[0].TotalBytes != nil || result.View.WANs[0].ResetDay != nil {
		t.Fatal("global changed or inheritance fabricated")
	}
	history, _ := json.Marshal(UsagePlanHistory(result.View, patch))
	if string(history) != `{"wan_overrides":[{"reset_day":null,"total_bytes":null}]}` {
		t.Fatalf("history %s", history)
	}
	patch.Revision = result.View.Revision
	result, err = svc.UpdateUsagePlan(context.Background(), patch)
	if err != nil || result.Changed || *writes != 1 {
		t.Fatal("redundant inheritance wrote")
	}
}
func TestUsagePlanWANInheritanceRejectsAmbiguousAndUnverifiedWrites(t *testing.T) {
	svc, config, writes := usagePlanTestService(t)
	view, _ := svc.GetUsagePlan(context.Background())
	n := int64(500)
	day := 20
	for _, wan := range []UsagePlanWANPatch{{ID: "wan-a", InheritTotal: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n}}, {ID: "wan-a", InheritResetDay: true, UsagePlanScope: UsagePlanScope{ResetDay: &day}}, {ID: "missing", InheritTotal: true}} {
		if _, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{wan}}); !errors.Is(err, ErrUsagePlanInvalid) || *writes != 0 {
			t.Fatal("ambiguous or missing WAN wrote")
		}
	}
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			if data["item"] == "networkProfiles" {
				return json.RawMessage(`{"code":200,"data":{"networkProfiles":{}}}`), nil
			}
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"dataPlan": *config}})
			return raw, nil
		}
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	result, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", InheritTotal: true}}})
	if !errors.Is(err, ErrUsagePlanUncertain) || result.Changed || *writes != 1 {
		t.Fatal("inheritance acknowledged without readback")
	}
}

func usagePlanCatalogFixture(t *testing.T) (*Service, *map[string]any, *int, map[string]any) {
	svc, config, writes := usagePlanTestService(t)
	profiles := map[string]any{"wan-c": map[string]any{"uuid": "wan-c", "type": "wan", "intf": "eth9", "policy": map[string]any{"secret": "SECRET"}}, "lan": map[string]any{"uuid": "lan", "type": "lan", "intf": "br0"}}
	prior := svc.sendFn
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "networkProfiles" {
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"networkProfiles": profiles}})
			return raw, nil
		}
		return prior(ctx, creds, mtype, data, target)
	})
	return svc, config, writes, profiles
}
func TestUsagePlanCreatesOnlyReportedWANWithAlarmsOff(t *testing.T) {
	svc, config, writes, _ := usagePlanCatalogFixture(t)
	view, err := svc.GetUsagePlan(context.Background())
	if err != nil || !view.WANInventoryAvailable || len(view.ReportedWANs) != 1 || view.ReportedWANs[0].ID != "wan-c" {
		t.Fatalf("catalog %+v %v", view, err)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatal("catalog secret exposed")
	}
	n := int64(600000000000)
	day := 5
	patch := UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-c", Create: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n, ResetDay: &day}}}}
	result, err := svc.UpdateUsagePlan(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 || len(result.View.WANs) != 3 {
		t.Fatalf("create %+v %v", result, err)
	}
	wans := (*config)["wanConfs"].(map[string]any)
	wan := wans["wan-c"].(map[string]any)
	if len(wan) != 3 || wan["enable"] != false || wan["total"] != n || wan["date"] != day || wans["wan-a"].(map[string]any)["enable"] != true || wans["wan-a"].(map[string]any)["opaque"] == nil {
		t.Fatal("new payload or preservation")
	}
	history, _ := json.Marshal(UsagePlanHistory(result.View, patch))
	if strings.Contains(string(history), "wan-c") || !strings.Contains(string(history), `"alarm_enabled":false`) {
		t.Fatal("history scope")
	}
}
func TestUsagePlanNewWANRejectsStaleMissingIncompleteAndExisting(t *testing.T) {
	svc, _, writes, profiles := usagePlanCatalogFixture(t)
	view, _ := svc.GetUsagePlan(context.Background())
	n := int64(500)
	day := 5
	for _, wan := range []UsagePlanWANPatch{{ID: "wan-c", Create: true}, {ID: "wan-c", Create: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n}}, {ID: "lan", Create: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n, ResetDay: &day}}, {ID: "wan-a", Create: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n, ResetDay: &day}}, {ID: "wan-c", Create: true, InheritTotal: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n, ResetDay: &day}}} {
		if _, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{wan}}); !errors.Is(err, ErrUsagePlanInvalid) || *writes != 0 {
			t.Fatalf("invalid addition %+v %v", wan, err)
		}
	}
	delete(profiles, "wan-c")
	if _, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-c", Create: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n, ResetDay: &day}}}}); !errors.Is(err, ErrUsagePlanConflict) || *writes != 0 {
		t.Fatal("disappeared WAN did not conflict")
	}
}
func TestUsagePlanNewWANRequiresFreshIdentityAfterWrite(t *testing.T) {
	svc, _, writes, profiles := usagePlanCatalogFixture(t)
	view, _ := svc.GetUsagePlan(context.Background())
	prior := svc.sendFn
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		raw, err := prior(ctx, creds, mtype, data, target)
		if mtype == MTypeSet {
			delete(profiles, "wan-c")
		}
		return raw, err
	})
	n := int64(500)
	day := 5
	result, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-c", Create: true, UsagePlanScope: UsagePlanScope{TotalBytes: &n, ResetDay: &day}}}})
	if !errors.Is(err, ErrUsagePlanUncertain) || result.Changed || *writes != 1 {
		t.Fatal("identity loss confirmed or retried")
	}
}
func TestUsagePlanUnavailableWANInventoryStillAllowsExistingEdits(t *testing.T) {
	svc, _, writes, _ := usagePlanCatalogFixture(t)
	prior := svc.sendFn
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if data["item"] == "networkProfiles" {
			return nil, errors.New("SECRET inventory failure")
		}
		return prior(ctx, creds, mtype, data, target)
	})
	view, err := svc.GetUsagePlan(context.Background())
	if err != nil || view.WANInventoryAvailable || len(view.ReportedWANs) != 0 || !view.Writable {
		t.Fatal("existing edit withheld")
	}
	day := 21
	result, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", UsagePlanScope: UsagePlanScope{ResetDay: &day}}}})
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatal("unrelated existing edit blocked", err)
	}
}

func TestUsagePlanWANAlarmStateAndPreservingToggle(t *testing.T) {
	svc, config, writes, profiles := usagePlanCatalogFixture(t)
	profiles["wan-a"] = map[string]any{"uuid": "wan-a", "type": "wan", "intf": "eth0"}
	view, _ := svc.GetUsagePlan(context.Background())
	if view.WANs[0].AlarmEnabled == nil || !*view.WANs[0].AlarmEnabled || view.WANs[1].AlarmEnabled == nil || *view.WANs[1].AlarmEnabled {
		t.Fatal("explicit alarm flag lost")
	}
	for _, enabled := range []bool{false, true} {
		result, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", AlarmEnabled: &enabled}}})
		if err != nil || !result.Changed || result.View.WANs[0].AlarmEnabled == nil || *result.View.WANs[0].AlarmEnabled != enabled {
			t.Fatalf("toggle %+v %v", result, err)
		}
		view = result.View
	}
	wan := (*config)["wanConfs"].(map[string]any)["wan-a"].(map[string]any)
	if *writes != 2 || wan["total"] != json.Number("500000000000") || wan["date"] != json.Number("20") || wan["opaque"] == nil || view.FeatureEnabled == nil || *view.FeatureEnabled {
		t.Fatal("unrelated configuration changed")
	}
	for _, raw := range []string{`{}`, `{"enable":null}`, `{"enable":"false"}`, `{"enable":{"state":true}}`} {
		state, err := parseUsagePlan(json.RawMessage(`{"code":200,"data":{"dataPlan":{"wanConfs":{"wan":` + raw + `}}}}`))
		if err != nil || state.view.WANs[0].AlarmEnabled != nil {
			t.Fatal("unknown alarm state defaulted")
		}
	}
}
func TestUsagePlanWANAlarmActivationNeedsIdentityAndValidProspectiveQuota(t *testing.T) {
	svc, config, writes, profiles := usagePlanCatalogFixture(t)
	view, _ := svc.GetUsagePlan(context.Background())
	on := true
	if _, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", AlarmEnabled: &on}}}); !errors.Is(err, ErrUsagePlanInvalid) || *writes != 0 {
		t.Fatal("unreported WAN activated")
	}
	profiles["wan-a"] = map[string]any{"uuid": "wan-a", "type": "wan", "intf": "eth0"}
	(*config)["total"] = json.Number("0")
	delete(*config, "date")
	wan := (*config)["wanConfs"].(map[string]any)["wan-a"].(map[string]any)
	wan["total"] = json.Number("0")
	delete(wan, "date")
	wan["enable"] = false
	view, _ = svc.GetUsagePlan(context.Background())
	patch := UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", AlarmEnabled: &on}}}
	if _, err := svc.UpdateUsagePlan(context.Background(), patch); !errors.Is(err, ErrUsagePlanInvalid) || *writes != 0 {
		t.Fatal("undefined or zero quota activated")
	}
	n := int64(500)
	day := 5
	patch.UsagePlanScope = UsagePlanScope{TotalBytes: &n, ResetDay: &day}
	result, err := svc.UpdateUsagePlan(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatal("prospective global quota ignored", err)
	}
}
func TestUsagePlanWANAlarmIdentityLossAfterWriteIsUncertain(t *testing.T) {
	svc, config, writes, profiles := usagePlanCatalogFixture(t)
	profiles["wan-a"] = map[string]any{"uuid": "wan-a", "type": "wan", "intf": "eth0"}
	(*config)["wanConfs"].(map[string]any)["wan-a"].(map[string]any)["enable"] = false
	view, _ := svc.GetUsagePlan(context.Background())
	prior := svc.sendFn
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		raw, err := prior(ctx, creds, mtype, data, target)
		if mtype == MTypeSet {
			delete(profiles, "wan-a")
		}
		return raw, err
	})
	on := true
	result, err := svc.UpdateUsagePlan(context.Background(), UsagePlanPatch{Revision: view.Revision, WANs: []UsagePlanWANPatch{{ID: "wan-a", AlarmEnabled: &on}}})
	if !errors.Is(err, ErrUsagePlanUncertain) || result.Changed || *writes != 1 {
		t.Fatal("unverified activation confirmed/retried")
	}
}
