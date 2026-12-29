package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func queueCreationFixture(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, root, _ := regionsTestService(t)
	writes := new(int)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "policies" {
			return completeRuleFixture(t, root["policyRules"]), nil
		}
		if mtype != MTypeCmd || data["item"] != "policy:create" || target != "0.0.0.0" {
			t.Fatal("unexpected queue operation")
		}
		value := data["value"].(map[string]any)
		for key := range value {
			switch key {
			case "action", "type", "target", "direction", "trafficDirection", "priority", "rateLimit", "qdisc", "scope", "tag":
			default:
				t.Fatal("unreviewed field", key)
			}
		}
		row := map[string]any{"pid": "100"}
		for key, v := range value {
			row[key] = v
		}
		root["policyRules"] = append(root["policyRules"].([]any), row)
		*writes++
		return queueRuleFixture(row), nil
	})
	return svc, root, writes
}
func queueCreationRequest(view QueueCreationView) QueueCreateRequest {
	return QueueCreateRequest{Revision: view.Revision, Type: "dns", Target: "synthetic.invalid", Kind: "network", ID: "lan-one", TrafficDirection: "upload", Priority: 2, RateLimitMbps: 12.5, Discipline: "fq_codel"}
}
func TestQueueCreationExactScopesAndReadback(t *testing.T) {
	for _, scope := range []struct{ kind, id, selector string }{{"system", "0.0.0.0", ""}, {"device", "02:00:00:00:00:01", "scope"}, {"network", "lan-one", "tag"}, {"tag", "7", "tag"}, {"tag", "8", "tag"}} {
		t.Run(scope.kind+scope.id, func(t *testing.T) {
			svc, root, writes := queueCreationFixture(t)
			view, err := svc.GetQueueCreation(context.Background())
			if err != nil || !view.Writable {
				t.Fatal(err)
			}
			req := queueCreationRequest(view)
			req.Kind, req.ID = scope.kind, scope.id
			result, err := svc.CreateQueueRule(context.Background(), req)
			if err != nil || result.Rule == nil || *writes != 1 || !result.Attempted || result.Rule.Rule.TrafficDirection != "upload" || *result.Rule.Rule.RateLimitMbps != 12.5 {
				t.Fatalf("create %+v %v", result, err)
			}
			row := root["policyRules"].([]any)[0].(map[string]any)
			if row["action"] != "qos" || row["direction"] != "bidirection" || row["qdisc"] != "fq_codel" {
				t.Fatal("wrong action/matching direction")
			}
			if scope.kind == "network" && row["tag"].([]string)[0] != "intf:lan-one" {
				t.Fatal("wrong network selector")
			}
			if scope.id == "8" && row["tag"].([]string)[0] != "userTag:8" {
				t.Fatal("wrong user selector")
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "SECRET") {
				t.Fatal("private source config exposed")
			}
			if root["policy"].(map[string]any)["private"] != "SECRET" {
				t.Fatal("unrelated system settings changed")
			}
		})
	}
}
func TestQueueCreationRejectsDuplicatePausedUnknownManaged(t *testing.T) {
	for _, selector := range []map[string]any{{"tag": []string{"intf:lan-one"}}, {"guids": []string{"unknown"}}, {"tag": []string{"unsupported:missing"}}} {
		svc, root, writes := queueCreationFixture(t)
		row := map[string]any{"pid": "42", "action": "qos", "type": "dns", "target": "synthetic.invalid", "trafficDirection": "upload", "disabled": "1", "priority": 6, "rateLimit": 99, "qdisc": "cake", "method": "auto", "cronTime": "0 9 * * *"}
		for k, v := range selector {
			row[k] = v
		}
		root["policyRules"] = []any{row}
		view, err := svc.GetQueueCreation(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		result, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view))
		if !errors.Is(err, ErrQueueCreateExists) || *writes != 0 || result.Attempted || row["disabled"] != "1" {
			t.Fatal("duplicate create could resume paused rule", err)
		}
	}
}
func TestQueueCreationInvalidConflictAndBoundedInventory(t *testing.T) {
	svc, root, writes := queueCreationFixture(t)
	view, _ := svc.GetQueueCreation(context.Background())
	for _, change := range []func(*QueueCreateRequest){func(r *QueueCreateRequest) { r.Type = "category" }, func(r *QueueCreateRequest) { r.Target = "*.synthetic.invalid" }, func(r *QueueCreateRequest) { r.Target = "192.0.2.10" }, func(r *QueueCreateRequest) { r.Priority = 3 }, func(r *QueueCreateRequest) { r.RateLimitMbps = 0 }, func(r *QueueCreateRequest) { r.Discipline = "netem" }, func(r *QueueCreateRequest) { r.TrafficDirection = "bidirection" }, func(r *QueueCreateRequest) { r.ID = "missing" }} {
		req := queueCreationRequest(view)
		change(&req)
		if _, err := svc.CreateQueueRule(context.Background(), req); !errors.Is(err, ErrQueueCreateInvalid) {
			t.Fatal("invalid accepted", err)
		}
	}
	root["policyRules"] = []any{map[string]any{"pid": "42", "action": "qos", "type": "ip", "target": "192.0.2.1"}}
	if _, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view)); !errors.Is(err, ErrQueueCreateConflict) {
		t.Fatal("stale inventory accepted", err)
	}
	rows := []any{}
	for i := 0; i < 513; i++ {
		rows = append(rows, map[string]any{"pid": fmt.Sprint(i + 1), "action": "qos", "type": "ip", "target": "192.0.2.1"})
	}
	root["policyRules"] = rows[:512]
	atLimit, limitErr := svc.GetQueueCreation(context.Background())
	if limitErr != nil || atLimit.Writable || len(atLimit.Rules) != 512 {
		t.Fatal("creation must leave room for verified new row")
	}
	if _, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(atLimit)); !errors.Is(err, ErrQueueCreateConflict) || *writes != 0 {
		t.Fatal("full inventory wrote")
	}
	root["policyRules"] = rows
	view, err := svc.GetQueueCreation(context.Background())
	if err != nil || view.Writable || view.RulesOmitted != 1 {
		t.Fatal("truncation not explicit")
	}
	if _, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view)); !errors.Is(err, ErrQueueCreateConflict) || *writes != 0 {
		t.Fatal("truncated inventory wrote")
	}
}
func TestQueueCreationUncertainNeverRetries(t *testing.T) {
	for _, mode := range []string{"transport", "ack-only", "existing-id", "wrong-readback"} {
		t.Run(mode, func(t *testing.T) {
			svc, root, _ := queueCreationFixture(t)
			root["policyRules"] = []any{map[string]any{"pid": "42", "action": "qos", "type": "ip", "target": "192.0.2.10"}}
			calls := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
				if mtype == MTypeGet && data["item"] == "policies" {
					return completeRuleFixture(t, root["policyRules"]), nil
				}
				calls++
				if mode == "transport" {
					return nil, errors.New("PRIVATE")
				}
				if mode == "ack-only" {
					return json.RawMessage(`{"code":200}`), nil
				}
				pid := "100"
				if mode == "existing-id" {
					pid = "42"
				}
				return queueRuleFixture(map[string]any{"pid": pid, "action": "qos"}), nil
			})
			view, _ := svc.GetQueueCreation(context.Background())
			result, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view))
			if !errors.Is(err, ErrQueueCreateUncertain) || !result.Attempted || calls != 1 {
				t.Fatal("uncertain create retried or confirmed", err)
			}
		})
	}
}
func TestQueueCreationRevisionTelemetryAndTargets(t *testing.T) {
	svc, root, _ := queueCreationFixture(t)
	row := map[string]any{"pid": "42", "action": "qos", "type": "ip", "target": "192.0.2.1", "hitCount": 1}
	root["policyRules"] = []any{row}
	first, _ := svc.GetQueueCreation(context.Background())
	row["hitCount"] = 2
	row["activatedTime"] = "1700000000"
	second, _ := svc.GetQueueCreation(context.Background())
	if first.Revision != second.Revision {
		t.Fatal("telemetry invalidates draft")
	}
	row["priority"] = 6
	third, _ := svc.GetQueueCreation(context.Background())
	if first.Revision == third.Revision {
		t.Fatal("config omitted from revision")
	}
	for _, target := range []string{"192.0.2.10", "192.0.2.0/24", "2001:db8::1", "2001:db8::/64"} {
		value, ok := queueCreateTarget("ip", target)
		if !ok || value != target {
			t.Fatal("valid IP match rejected", target)
		}
	}
}

func queueCountryFixture(t *testing.T) (*Service, map[string]any, *int, *[]string) {
	svc, root, writes := queueCreationFixture(t)
	original := svc.sendFn
	codes := []string{"US", "CA"}
	svc.SetSendFn(func(ctx context.Context, c Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "country:supported" {
			if target != "0.0.0.0" {
				t.Fatal("non-global vocabulary read")
			}
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"supported": codes}})
			return raw, nil
		}
		return original(ctx, c, mtype, data, target)
	})
	return svc, root, writes, &codes
}
func TestQueueCountryCreationVocabularyRevisionAndExactWrite(t *testing.T) {
	svc, root, writes, codes := queueCountryFixture(t)
	ctx := context.Background()
	base, _ := svc.GetQueueCreation(ctx)
	view, err := svc.GetQueueCountryCreation(ctx)
	if err != nil || !view.Writable || !view.CountryVocabulary || view.MatchType != "country" || len(view.Countries) != 2 || base.Revision == view.Revision {
		t.Fatal("country inventory missing", view, err)
	}
	req := queueCreationRequest(view)
	req.Type = "country"
	req.Target = "US"
	for _, target := range []string{"us", "ZZ", "USA", "../US"} {
		bad := req
		bad.Target = target
		if _, err := svc.CreateQueueRule(ctx, bad); !errors.Is(err, ErrQueueCreateInvalid) || *writes != 0 {
			t.Fatal("unsupported country wrote", target, err)
		}
	}
	*codes = []string{"US"}
	if _, err := svc.CreateQueueRule(ctx, req); !errors.Is(err, ErrQueueCreateConflict) || *writes != 0 {
		t.Fatal("changed vocabulary not revision-bound", err)
	}
	view, _ = svc.GetQueueCountryCreation(ctx)
	req.Revision = view.Revision
	result, err := svc.CreateQueueRule(ctx, req)
	if err != nil || result.Rule == nil || !result.Attempted || *writes != 1 {
		t.Fatal("country create", result, err)
	}
	row := root["policyRules"].([]any)[0].(map[string]any)
	if row["type"] != "country" || row["target"] != "US" || row["action"] != "qos" || len(row) != 10 {
		t.Fatal("unexpected country payload", row)
	}
}
func TestQueueCountryCreationUnavailableAndAdvancedMatches(t *testing.T) {
	for _, mode := range []string{"missing", "empty", "targets", "negated", "paused"} {
		t.Run(mode, func(t *testing.T) {
			svc, root, writes, codes := queueCountryFixture(t)
			switch mode {
			case "missing":
				*codes = nil
			case "empty":
				*codes = []string{}
			default:
				row := map[string]any{"pid": "42", "type": "country", "target": "US", "action": "qos", "trafficDirection": "upload", "disabled": "1", "tag": []string{"intf:lan-one"}}
				if mode == "targets" {
					row["targets"] = []string{"CA", "US"}
					row["target"] = "CA"
				}
				if mode == "negated" {
					row["remoteNegate"] = true
					row["target"] = "CA"
				}
				root["policyRules"] = []any{row}
			}
			view, err := svc.GetQueueCountryCreation(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			req := queueCreationRequest(view)
			req.Type = "country"
			req.Target = "US"
			_, err = svc.CreateQueueRule(context.Background(), req)
			if *writes != 0 || err == nil {
				t.Fatal("unsafe country create", mode, err)
			}
			base, err := svc.GetQueueCreation(context.Background())
			if err != nil || !base.Writable {
				t.Fatal("country-only restriction disabled DNS/IP", err)
			}
		})
	}
}
func TestQueueCountryCreationReadbackRequiresSupportedTarget(t *testing.T) {
	svc, _, writes, codes := queueCountryFixture(t)
	original := svc.sendFn
	svc.SetSendFn(func(ctx context.Context, c Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		raw, err := original(ctx, c, mtype, data, target)
		if mtype == MTypeCmd {
			*codes = []string{"CA"}
		}
		return raw, err
	})
	view, _ := svc.GetQueueCountryCreation(context.Background())
	req := queueCreationRequest(view)
	req.Type = "country"
	req.Target = "US"
	result, err := svc.CreateQueueRule(context.Background(), req)
	if !errors.Is(err, ErrQueueCreateUncertain) || !result.Attempted || *writes != 1 {
		t.Fatal("disappeared supported country confirmed", err)
	}
}

func TestQueueCountryCreationRejectsPairChangeDuringVocabularyRead(t *testing.T) {
	svc, _, writes, _ := queueCountryFixture(t)
	original := svc.sendFn
	svc.SetSendFn(func(ctx context.Context, c Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		raw, err := original(ctx, c, mtype, data, target)
		if mtype == MTypeGet && data["item"] == "country:supported" {
			svc.mu.Lock()
			svc.pairGeneration++
			svc.mu.Unlock()
		}
		return raw, err
	})
	if _, err := svc.GetQueueCountryCreation(context.Background()); !errors.Is(err, ErrNotPaired) || *writes != 0 {
		t.Fatal("mixed pair vocabulary returned", err)
	}
}
