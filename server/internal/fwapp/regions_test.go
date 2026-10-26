package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

func regionsTestService(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	root := map[string]any{"policy": map[string]any{"private": "SECRET"}, "policyRules": []any{}, "hosts": []any{map[string]any{"mac": "02:00:00:00:00:01", "name": "Synthetic client", "policy": map[string]any{}}}, "tags": map[string]any{"7": map[string]any{"name": "Synthetic group", "policy": map[string]any{}}}, "userTags": map[string]any{"8": map[string]any{"name": "Synthetic user", "policy": map[string]any{}}}, "networkProfiles": map[string]any{"lan-one": map[string]any{"name": "Synthetic LAN", "policy": map[string]any{}}}}
	writes := new(int)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { raw, _ := json.Marshal(root); return raw, nil })
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			if data["item"] == "policies" {
				return completeRuleFixture(t, root["policyRules"]), nil
			}
			if data["item"] != "country:supported" {
				t.Fatal("wrong discovery getter")
			}
			return json.RawMessage(`{"code":200,"data":{"supported":["US","gb","XK","US","SECRET"]}}`), nil
		}
		if mtype != MTypeCmd || data["item"] != "policy:create" || target != "0.0.0.0" {
			t.Fatal("wrong create operation")
		}
		value := data["value"].(map[string]any)
		if value["action"] != "block" || value["type"] != "country" || value["target"] != "US" || value["direction"] != "bidirection" {
			t.Fatal("unreviewed create payload")
		}
		for key := range value {
			if key != "action" && key != "type" && key != "target" && key != "direction" && key != "scope" && key != "tag" {
				t.Fatal("unreviewed fields")
			}
		}
		row := map[string]any{"pid": "100", "disabled": "0"}
		for key, v := range value {
			row[key] = v
		}
		root["policyRules"] = append(root["policyRules"].([]any), row)
		*writes++
		raw, _ := json.Marshal(map[string]any{"code": 200, "data": row})
		return raw, nil
	})
	return svc, root, writes
}
func TestRegionCreateExactScopesAndSupportedVocabulary(t *testing.T) {
	for _, scope := range []struct{ kind, id, selector string }{{"system", "0.0.0.0", ""}, {"device", "02:00:00:00:00:01", "scope"}, {"tag", "7", "tag"}, {"tag", "8", "tag"}, {"network", "lan-one", "tag"}} {
		t.Run(scope.kind+scope.id, func(t *testing.T) {
			svc, root, writes := regionsTestService(t)
			view, err := svc.GetRegions(context.Background())
			if err != nil || !view.Writable || strings.Join(view.Countries, ",") != "GB,US,XK" {
				t.Fatalf("read %+v %v", view, err)
			}
			result, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: scope.kind, ID: scope.id, Direction: "bidirection", Revision: view.Revision})
			if err != nil || result.Rule == nil || result.Rule.Rule.ID != "100" || *writes != 1 || !result.Attempted || !sameRegionScope(*result.Rule, RegionScope{Kind: scope.kind, ID: scope.id}) {
				t.Fatalf("create %+v %v", result, err)
			}
			row := root["policyRules"].([]any)[0].(map[string]any)
			if scope.kind == "network" && row["tag"].([]string)[0] != "intf:lan-one" {
				t.Fatal("network selector not explicit")
			}
			if scope.id == "8" && row["tag"].([]string)[0] != "userTag:8" {
				t.Fatal("user tag mapped as a group")
			}
			if root["policy"].(map[string]any)["private"] != "SECRET" {
				t.Fatal("unrelated policy changed")
			}
			raw, _ := json.Marshal(result.View)
			if strings.Contains(string(raw), "SECRET") {
				t.Fatal("raw init data escaped")
			}
		})
	}
}
func TestRegionCreateRejectsPausedDuplicateBeforeAnyWrite(t *testing.T) {
	for _, extra := range []map[string]any{{"scope": []string{"02:00:00:00:00:01"}}, {"scope": []string{"UNKNOWN_SELECTOR"}}} {
		svc, root, writes := regionsTestService(t)
		row := map[string]any{"pid": "42", "type": "country", "action": "block", "target": "US", "disabled": "1", "direction": "outbound", "method": "auto"}
		for key, value := range extra {
			row[key] = value
		}
		root["policyRules"] = []any{row}
		view, _ := svc.GetRegions(context.Background())
		_, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "device", ID: "02:00:00:00:00:01", Direction: "bidirection", Revision: view.Revision})
		if !errors.Is(err, ErrRegionExists) || *writes != 0 || row["disabled"] != "1" {
			t.Fatal("paused duplicate reached auto-enabling create")
		}
	}
}
func TestRegionCreateConflictAndValidationNeverWrite(t *testing.T) {
	svc, root, writes := regionsTestService(t)
	view, _ := svc.GetRegions(context.Background())
	request := CreateRegionRequest{Country: "US", Kind: "system", ID: "0.0.0.0", Direction: "bidirection", Revision: view.Revision}
	for _, bad := range []CreateRegionRequest{{Country: "ZZ", Kind: request.Kind, ID: request.ID, Direction: request.Direction, Revision: request.Revision}, {Country: "US", Kind: "device", ID: "02:00:00:00:00:02", Direction: request.Direction, Revision: request.Revision}, {Country: "US", Kind: request.Kind, ID: request.ID, Direction: "upload", Revision: request.Revision}} {
		if _, err := svc.CreateRegionRule(context.Background(), bad); !errors.Is(err, ErrRegionInvalid) || *writes != 0 {
			t.Fatal("invalid region/scope/direction wrote")
		}
	}
	root["policyRules"] = []any{map[string]any{"pid": "42", "type": "country", "target": "GB", "action": "block"}}
	if _, err := svc.CreateRegionRule(context.Background(), request); !errors.Is(err, ErrRegionConflict) || *writes != 0 {
		t.Fatal("stale region configuration wrote")
	}
}
func TestRegionCreateRequiresStoredReadbackAndNeverRetries(t *testing.T) {
	for _, fail := range []bool{false, true} {
		svc, root, writes := regionsTestService(t)
		view, _ := svc.GetRegions(context.Background())
		svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
			if mtype == MTypeGet && data["item"] == "policies" {
				return completeRuleFixture(t, root["policyRules"]), nil
			}
			if mtype == MTypeGet {
				return json.RawMessage(`{"code":200,"data":{"supported":["US","gb","XK"]}}`), nil
			}
			*writes++
			if fail {
				return nil, errors.New("SECRET upstream")
			}
			return json.RawMessage(`{"code":200,"data":{"pid":"100","type":"country","target":"US","action":"block"}}`), nil
		})
		result, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "system", ID: "0.0.0.0", Direction: "bidirection", Revision: view.Revision})
		if !errors.Is(err, ErrRegionUncertain) || result.Rule != nil || *writes != 1 || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("unconfirmed create accepted/retried")
		}
	}
}
func TestRegionVocabularyUnavailableIsNotEmptyOrDefaultISO(t *testing.T) {
	for _, raw := range []string{`{"code":200,"data":{}}`, `{"code":200,"data":{"supported":null}}`, `{"code":200,"data":{"supported":"US"}}`} {
		if _, ok := parseRegionVocabulary(json.RawMessage(raw)); ok {
			t.Fatal("unsupported vocabulary claimed available")
		}
	}
	if list, ok := parseRegionVocabulary(json.RawMessage(`{"code":200,"data":{"supported":[]}}`)); !ok || len(list) != 0 {
		t.Fatal("known empty vocabulary conflated")
	}
	svc, root, writes := regionsTestService(t)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "policies" {
			return completeRuleFixture(t, root["policyRules"]), nil
		}
		return nil, errors.New("SECRET")
	})
	view, err := svc.GetRegions(context.Background())
	if err != nil || view.VocabularyAvailable || view.Writable || len(view.Countries) != 0 || *writes != 0 {
		t.Fatal("vocabulary failure fabricated support")
	}
}

func TestRegionRevisionAndTruncationGuard(t *testing.T) {
	svc, root, writes := regionsTestService(t)
	row := map[string]any{"pid": "42", "type": "country", "target": "GB", "action": "block", "hitCount": "1"}
	root["policyRules"] = []any{row}
	before, _ := svc.GetRegions(context.Background())
	row["hitCount"] = "2"
	row["updatedTime"] = 123
	after, _ := svc.GetRegions(context.Background())
	if before.Revision != after.Revision {
		t.Fatal("telemetry churn invalidated config")
	}
	row["target"] = "XK"
	changed, _ := svc.GetRegions(context.Background())
	if changed.Revision == after.Revision {
		t.Fatal("country change missed")
	}
	rows := []any{}
	for i := 0; i < 513; i++ {
		rows = append(rows, map[string]any{"pid": strconv.Itoa(i + 1), "type": "country", "target": "GB", "action": "block"})
	}
	root["policyRules"] = rows
	bounded, _ := svc.GetRegions(context.Background())
	if bounded.Writable || len(bounded.Rules) != 512 || bounded.RulesOmitted != 1 {
		t.Fatal("truncated inventory writable")
	}
	_, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "system", ID: "0.0.0.0", Direction: "bidirection", Revision: bounded.Revision})
	if !errors.Is(err, ErrRegionConflict) || *writes != 0 {
		t.Fatal("truncated preflight wrote")
	}
}

func TestRegionCreateRejectsUnreviewedLifetimeAndReadOnly(t *testing.T) {
	for _, test := range []struct {
		name, field string
		value       any
	}{
		{"schedule", "cronTime", "0 0 * * *"},
		{"duration", "duration", 60},
		{"expiry", "expire", 2000000000},
		{"read only", "method", "auto"},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, root, writes := regionsTestService(t)
			view, err := svc.GetRegions(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			original := svc.sendFn
			svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				raw, err := original(ctx, creds, mtype, data, target)
				if mtype == MTypeCmd {
					root["policyRules"].([]any)[0].(map[string]any)[test.field] = test.value
				}
				return raw, err
			})
			result, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "system", ID: "0.0.0.0", Direction: "bidirection", Revision: view.Revision})
			if !errors.Is(err, ErrRegionUncertain) || result.Rule != nil || !result.Attempted || *writes != 1 {
				t.Fatalf("unreviewed readback accepted or retried: result=%+v err=%v writes=%d", result, err, *writes)
			}
		})
	}
}
