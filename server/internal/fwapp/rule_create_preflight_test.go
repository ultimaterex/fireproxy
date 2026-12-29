package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func createScopeFixture(t *testing.T, raw []byte) []byte {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	hosts, _ := root["hosts"].([]any)
	root["hosts"] = append(hosts, map[string]any{"mac": "50:BA:02:CA:D4:8A", "name": "Synthetic create client", "policy": map[string]any{}})
	tags, _ := root["tags"].(map[string]any)
	if tags == nil {
		tags = map[string]any{}
	}
	tags["9"] = map[string]any{"uid": "9", "name": "Synthetic create group", "policy": map[string]any{}}
	root["tags"] = tags
	encoded, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func ruleInventoryFixture(t *testing.T, raw []byte) json.RawMessage {
	t.Helper()
	var root map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil {
		t.Fatal("bad fixture")
	}
	var rows []json.RawMessage
	if json.Unmarshal(root["policyRules"], &rows) != nil {
		t.Fatal("bad rule fixture")
	}
	return completeRuleFixture(t, rows)
}
func completeRuleFixture(t *testing.T, rows any) json.RawMessage {
	t.Helper()
	raw, _ := json.Marshal(rows)
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		t.Fatal("bad row fixture")
	}
	if list == nil {
		list = []json.RawMessage{}
	}
	encoded, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"policies": list, "number": len(list)}})
	return encoded
}
func TestRuleCreationRejectsPausedAndUnknownScopeDuplicates(t *testing.T) {
	for _, typ := range []string{"dns", "category", "country", "ip", "mac"} {
		for _, scope := range []map[string]any{{"scope": []string{"02:00:00:00:00:01"}}, {"guids": []string{"unknown"}}} {
			svc, _, _ := regionsTestService(t)
			target := map[string]string{"dns": "synthetic.invalid", "category": "porn", "country": "US", "ip": "192.0.2.1", "mac": "02:00:00:00:00:01"}[typ]
			row := map[string]any{"pid": "42", "action": "block", "type": typ, "target": target, "disabled": "1", "method": "auto", "direction": "outbound"}
			for k, v := range scope {
				row[k] = v
			}
			writes := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
				if mtype == MTypeGet {
					if data["item"] != "policies" || data["value"].(map[string]any)["includingDisabled"] != true || data["value"].(map[string]any)["limit"] != 4096 {
						t.Fatal("wrong inventory getter")
					}
					return completeRuleFixture(t, []any{row}), nil
				}
				writes++
				t.Fatal("duplicate was sent to source")
				return nil, nil
			})
			req := CreateRuleRequest{Action: "block", Type: typ, Target: target, Scope: []string{"02:00:00:00:00:01"}, Direction: "outbound"}
			if _, err := svc.CreateRule(context.Background(), req); !errors.Is(err, ErrRuleCreateExists) || writes != 0 || row["disabled"] != "1" {
				t.Fatal("paused/managed duplicate could be resumed", typ, err)
			}
		}
	}
}
func TestRuleCreationPreflightCompleteInventoryAndKnownGroups(t *testing.T) {
	svc, _, _ := regionsTestService(t)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return completeRuleFixture(t, []any{}), nil
		}
		writes++
		return nil, errors.New("no write")
	})
	req := CreateRuleRequest{Action: "block", Type: "dns", Target: "synthetic.invalid", Scope: []string{"tag:missing"}}
	if _, err := svc.CreateRule(context.Background(), req); !errors.Is(err, ErrRuleCreateScope) || writes != 0 {
		t.Fatal("vanished group accepted", err)
	}
	for _, raw := range []string{`{"code":200,"data":{"policies":[],"number":1}}`, `{"code":200,"data":{"policies":[],"number":4097}}`, `{"code":200,"data":{"policies":[]}}`, `{"code":200,"data":{"policies":null,"number":0}}`} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(raw), nil
		})
		if _, err := svc.CreateRule(context.Background(), CreateRuleRequest{Action: "block", Type: "dns", Target: "synthetic.invalid"}); !errors.Is(err, ErrRuleCreateUnavailable) {
			t.Fatal("incomplete inventory accepted", err)
		}
	}
	if _, err := normalizeCreateRule(CreateRuleRequest{Action: "block", Target: "synthetic.invalid", Direction: "upload"}); err == nil {
		t.Fatal("invalid connection direction accepted")
	}
}
func TestRuleCreationPreflightCustomMACAndDistinctScopeAction(t *testing.T) {
	svc, _, _ := regionsTestService(t)
	rows := []any{}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		return completeRuleFixture(t, rows), nil
	})
	req := CreateRuleRequest{Action: "block", Type: "dns", Target: "synthetic.invalid", Scope: []string{"02:00:00:00:00:99"}}
	apply, _ := normalizeCreateRule(req)
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); err != nil {
		t.Fatal("explicit custom MAC should remain supported", err)
	}
	// This paused custom-MAC rule is absent from init's device inventory but is
	// visible to the count-complete getter and must not be resumed by creation.
	rows = []any{map[string]any{"pid": "42", "action": "block", "type": "dns", "target": "synthetic.invalid", "scope": []string{"02:00:00:00:00:99"}, "disabled": "1"}}
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); !errors.Is(err, ErrRuleCreateExists) {
		t.Fatal("hidden paused custom-MAC duplicate missed", err)
	}
	req.Action = "allow"
	apply, _ = normalizeCreateRule(req)
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); err != nil {
		t.Fatal("different action incorrectly duplicate", err)
	}
	req.Action = "block"
	req.Scope = nil
	apply, _ = normalizeCreateRule(req)
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); err != nil {
		t.Fatal("different scope incorrectly duplicate", err)
	}
}
func TestRuleCreationAcknowledgedExistingIDIsUncertain(t *testing.T) {
	svc, _, _ := regionsTestService(t)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return completeRuleFixture(t, []any{map[string]any{"pid": 42, "type": "ip", "action": "block", "target": "192.0.2.22"}}), nil
		}
		writes++
		return json.RawMessage(`{"code":200,"data":{"pid":"42","type":"dns","action":"block","target":"synthetic.invalid"}}`), nil
	})
	if _, err := svc.CreateRule(context.Background(), CreateRuleRequest{Action: "block", Type: "dns", Target: "synthetic.invalid"}); !errors.Is(err, ErrRuleCreateUncertain) || writes != 1 {
		t.Fatal("reused identity was confirmed or retried", err)
	}
}

func TestRuleCreationPreflightKeepsDistinctDirectionAndSchedule(t *testing.T) {
	svc, _, _ := regionsTestService(t)
	row := map[string]any{"pid": "42", "action": "block", "type": "dns", "target": "synthetic.invalid", "direction": "inbound"}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		return completeRuleFixture(t, []any{row}), nil
	})
	req := CreateRuleRequest{Action: "block", Type: "dns", Target: "synthetic.invalid", Direction: "outbound"}
	apply, _ := normalizeCreateRule(req)
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); err != nil {
		t.Fatal("different direction incorrectly duplicate", err)
	}
	row["direction"] = "outbound"
	row["cronTime"] = "0 9 * * *"
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); err != nil {
		t.Fatal("different recurrence incorrectly duplicate", err)
	}
	delete(row, "cronTime")
	row["expire"] = "7200"
	if _, err := svc.preflightRuleCreate(context.Background(), req, apply); err != nil {
		t.Fatal("different expiry incorrectly duplicate", err)
	}
}
