package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func appBlockTestService(t *testing.T) (*Service, map[string]any, *int, *func(map[string]any)) {
	t.Helper()
	svc, root, _ := regionsTestService(t)
	root["appConfs"] = map[string]any{"video": map[string]any{"features": map[string]any{"acl": true, "timeUsage": false}}, "usage-only": map[string]any{"features": map[string]any{"timeUsage": true}}, "disabled": map[string]any{"features": map[string]any{"acl": false}}, "internet": map[string]any{"features": map[string]any{"acl": true}}}
	writes := new(int)
	hook := new(func(map[string]any))
	svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		if kind == MTypeGet && data["item"] == "policies" {
			return completeRuleFixture(t, root["policyRules"]), nil
		}
		if kind != MTypeCmd || data["item"] != "policy:create" || target != "0.0.0.0" {
			t.Fatal("unexpected getter or operation")
		}
		value := data["value"].(map[string]any)
		if value["action"] != "block" || value["type"] != "category" || value["target"] != "TLX-fw-video" {
			t.Fatal("unsupported target or action sent")
		}
		for key := range value {
			if key != "action" && key != "type" && key != "target" && key != "direction" && key != "scope" && key != "tag" {
				t.Fatal("unexpected create field")
			}
		}
		row := map[string]any{"pid": "100", "disabled": "0"}
		for key, v := range value {
			row[key] = v
		}
		*writes++
		if *hook != nil {
			(*hook)(row)
		}
		root["policyRules"] = append(root["policyRules"].([]any), row)
		raw, _ := json.Marshal(map[string]any{"code": 200, "data": row})
		return raw, nil
	})
	return svc, root, writes, hook
}
func appBlockRequest(view AppBlockCreationView, kind, id string) AppBlockCreateRequest {
	return AppBlockCreateRequest{App: "video", Kind: kind, ID: id, Direction: "outbound", Revision: view.Revision}
}

func TestAppBlockIncompleteInventoryAndPairChangePreventWrites(t *testing.T) {
	for _, pairingChanged := range []bool{false, true} {
		svc, _, _, _ := appBlockTestService(t)
		view, err := svc.GetAppBlockCreation(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		writes := 0
		svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, _ string) (json.RawMessage, error) {
			if kind != MTypeGet || data["item"] != "policies" {
				writes++
				return nil, errors.New("unexpected write")
			}
			if pairingChanged {
				svc.mu.Lock()
				svc.pairGeneration++
				svc.mu.Unlock()
				return json.RawMessage(`{"code":200,"data":{"policies":[],"number":0}}`), nil
			}
			return json.RawMessage(`{"code":200,"data":{"policies":[],"number":1}}`), nil
		})
		result, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0"))
		if err == nil || writes != 0 || result.Attempted || result.Rule != nil {
			t.Fatalf("incomplete or changed inventory reached write: %+v %v", result, err)
		}
	}
}

func TestAppBlockTransportFailureIsUncertainAndNeverRetried(t *testing.T) {
	svc, _, _, _ := appBlockTestService(t)
	view, err := svc.GetAppBlockCreation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, _ string) (json.RawMessage, error) {
		if kind == MTypeGet && data["item"] == "policies" {
			return json.RawMessage(`{"code":200,"data":{"policies":[],"number":0}}`), nil
		}
		writes++
		return nil, errors.New("transport interrupted after send")
	})
	result, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0"))
	if !errors.Is(err, ErrAppBlockUncertain) || writes != 1 || !result.Attempted || result.Rule != nil {
		t.Fatalf("uncertain write retried or confirmed: %+v %v, writes %d", result, err, writes)
	}
}
func TestAppBlockCreateReportedCapabilityAndExactScopes(t *testing.T) {
	for _, scope := range []struct{ kind, id string }{{"system", "0.0.0.0"}, {"device", "02:00:00:00:00:01"}, {"network", "lan-one"}, {"tag", "7"}, {"tag", "8"}} {
		t.Run(scope.kind+scope.id, func(t *testing.T) {
			svc, root, writes, _ := appBlockTestService(t)
			view, err := svc.GetAppBlockCreation(context.Background())
			if err != nil || !view.Writable || strings.Join(view.Apps, ",") != "video" {
				t.Fatalf("capability view %+v %v", view, err)
			}
			result, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, scope.kind, scope.id))
			if err != nil || result.Rule == nil || result.Rule.Rule.ID != "100" || *writes != 1 || !result.Attempted || !sameRegionScope(*result.Rule, RegionScope{Kind: scope.kind, ID: scope.id}) {
				t.Fatalf("create %+v %v", result, err)
			}
			row := root["policyRules"].([]any)[0].(map[string]any)
			if scope.id == "8" && row["tag"].([]string)[0] != "userTag:8" {
				t.Fatal("user scope became a group")
			}
			if scope.kind == "network" && row["tag"].([]string)[0] != "intf:lan-one" {
				t.Fatal("network scope lost")
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "SECRET") {
				t.Fatal("raw policy escaped")
			}
		})
	}
}
func TestAppBlockRejectsUnreportedAppsStaleFlagsAndMalformedMetadata(t *testing.T) {
	for _, app := range []string{"usage-only", "disabled", "unknown", "internet", "../invalid"} {
		svc, _, writes, _ := appBlockTestService(t)
		view, _ := svc.GetAppBlockCreation(context.Background())
		req := appBlockRequest(view, "system", "0.0.0.0")
		req.App = app
		if _, err := svc.CreateAppBlock(context.Background(), req); !errors.Is(err, ErrAppBlockInvalid) || *writes != 0 {
			t.Fatalf("app %s wrote: %v", app, err)
		}
	}
	svc, root, writes, _ := appBlockTestService(t)
	view, _ := svc.GetAppBlockCreation(context.Background())
	root["appConfs"].(map[string]any)["video"].(map[string]any)["features"].(map[string]any)["acl"] = false
	if _, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0")); !errors.Is(err, ErrAppBlockConflict) || *writes != 0 {
		t.Fatal("stale capability wrote")
	}
	for _, metadata := range []any{nil, []any{}, map[string]any{"video": map[string]any{"features": map[string]any{"acl": "true"}}}, map[string]any{"bad/id": map[string]any{"features": map[string]any{"acl": true}}}} {
		root["appConfs"] = metadata
		view, err := svc.GetAppBlockCreation(context.Background())
		if err != nil || view.Writable {
			t.Fatal("unknown metadata became writable")
		}
	}
}
func TestAppBlockPreflightIncludesPausedManagedAndMultiTargetRules(t *testing.T) {
	for _, extra := range []map[string]any{{"disabled": "1"}, {"targets": []string{"other", "TLX-fw-video"}, "target": "other"}, {"scope": []string{"UNKNOWN"}}, {"method": "auto"}} {
		svc, root, writes, _ := appBlockTestService(t)
		row := map[string]any{"pid": "42", "type": "category", "action": "block", "target": "TLX-fw-video"}
		for key, value := range extra {
			row[key] = value
		}
		root["policyRules"] = []any{row}
		view, _ := svc.GetAppBlockCreation(context.Background())
		if _, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0")); !errors.Is(err, ErrAppBlockExists) || *writes != 0 {
			t.Fatalf("existing configuration reached create: %v", err)
		}
	}
	svc, root, writes, _ := appBlockTestService(t)
	root["policyRules"] = []any{map[string]any{"pid": "42", "type": "category", "action": "block", "target": "other", "targets": "unknown"}}
	view, _ := svc.GetAppBlockCreation(context.Background())
	if view.Writable || !view.MatchUnknown {
		t.Fatal("ambiguous match inventory advertised writable")
	}
	if _, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0")); !errors.Is(err, ErrAppBlockConflict) || *writes != 0 {
		t.Fatal("ambiguous match wrote")
	}
}
func TestAppBlockReadbackRequiresNewIDCapabilityAndExactStoredConfiguration(t *testing.T) {
	for _, change := range []func(map[string]any){func(row map[string]any) { row["target"] = "other" }, func(row map[string]any) { row["cronTime"] = "0 9 * * *" }, func(row map[string]any) { row["disabled"] = "1" }, func(row map[string]any) { row["scope"] = []string{"02:00:00:00:00:99"} }, func(row map[string]any) { row["pid"] = "42" }} {
		svc, root, writes, hook := appBlockTestService(t)
		root["policyRules"] = []any{map[string]any{"pid": "42", "type": "dns", "action": "allow", "target": "synthetic.invalid"}}
		view, _ := svc.GetAppBlockCreation(context.Background())
		*hook = change
		result, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0"))
		if !errors.Is(err, ErrAppBlockUncertain) || *writes != 1 || !result.Attempted || result.Rule != nil {
			t.Fatalf("unexpected confirmation %+v %v", result, err)
		}
	}
	svc, root, writes, hook := appBlockTestService(t)
	view, _ := svc.GetAppBlockCreation(context.Background())
	*hook = func(map[string]any) { root["appConfs"] = map[string]any{} }
	if _, err := svc.CreateAppBlock(context.Background(), appBlockRequest(view, "system", "0.0.0.0")); !errors.Is(err, ErrAppBlockUncertain) || *writes != 1 {
		t.Fatal("vanished capability confirmed")
	}
}
