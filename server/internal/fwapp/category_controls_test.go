package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCategoryControlsExactSelectorsAndReadOnly(t *testing.T) {
	svc, root, _ := regionsTestService(t)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "policies" {
			return completeRuleFixture(t, root["policyRules"]), nil
		}
		t.Fatal("category read sent a control command")
		return nil, nil
	})
	root["timezone"] = "UTC"
	root["policyRules"] = []any{
		map[string]any{"pid": "1", "type": "category", "action": "block", "target": "porn", "disabled": "1", "tag": []string{"intf:lan-one"}, "cronTime": "0 9 * * *", "duration": 3600, "private": "SECRET"},
		map[string]any{"pid": "2", "type": "category", "action": "allow", "target": "lookalike_domain", "scope": []string{"02:00:00:00:00:01"}},
		map[string]any{"pid": "3", "type": "category", "action": "block", "target": "nrd", "tag": []string{"userTag:8"}},
		map[string]any{"pid": "4", "type": "category", "action": "block", "target": "private_category", "tag": []string{"tag:missing"}},
		map[string]any{"pid": "5", "type": "category", "action": "block", "target": "vpn", "guids": []string{"unknown"}},
		map[string]any{"pid": "6", "type": "category", "action": "block", "target": "doh"},
		map[string]any{"pid": "7", "type": "country", "action": "block", "target": "US"},
	}
	view, err := svc.GetCategoryControls(context.Background())
	if err != nil || len(view.Rules) != 6 {
		t.Fatalf("%+v %v", view, err)
	}
	first := view.Rules[0]
	if !first.Rule.Disabled || first.Rule.Direction != "" || first.Rule.CronTime != "0 9 * * *" || first.Rule.ScheduleTimezone != "UTC" || !first.ScopeKnown || first.Scopes[0].Kind != "network" || first.Rule.ScopeLabel != "Synthetic LAN" {
		t.Fatalf("lost independent metadata %+v", first)
	}
	if view.Rules[1].Rule.Action != "allow" || view.Rules[1].Scopes[0].Kind != "device" || view.Rules[2].Scopes[0].TagType != "user" {
		t.Fatal("scoped categories collapsed")
	}
	if view.Rules[3].ScopeKnown || view.Rules[4].ScopeKnown || !view.Rules[5].ScopeKnown || view.Rules[5].Scopes[0].Kind != "system" {
		t.Fatal("unknown selectors became global")
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatal("arbitrary source policy leaked")
	}
	root["policyRules"] = []any{}
	empty, err := svc.GetCategoryControls(context.Background())
	if err != nil || empty.Rules == nil || len(empty.Rules) != 0 {
		t.Fatal("known empty lost")
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		return json.RawMessage(`{"code":200,"data":{"policies":null,"number":0}}`), nil
	})
	if _, err := svc.GetCategoryControls(context.Background()); err == nil {
		t.Fatal("absent rules became empty")
	}
}
func TestCategoryControlsBoundsAndInvalidIdentity(t *testing.T) {
	svc, root, _ := regionsTestService(t)
	rows := []any{}
	for i := 0; i < 514; i++ {
		rows = append(rows, map[string]any{"pid": fmt.Sprint(i + 1), "type": "category", "action": "block", "target": "games"})
	}
	root["policyRules"] = rows
	view, err := svc.GetCategoryControls(context.Background())
	if err != nil || len(view.Rules) != 512 || view.RulesOmitted != 2 {
		t.Fatal("category row bounds lost")
	}
	root["policyRules"] = []any{map[string]any{"pid": "bad/id", "type": "category", "target": "porn"}}
	if _, err := svc.GetCategoryControls(context.Background()); err == nil {
		t.Fatal("unsafe identity accepted")
	}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		_ = svc.Unpair()
		return json.RawMessage(`{"policyRules":[],"policy":{}}`), nil
	})
	if _, err := svc.GetCategoryControls(context.Background()); !errors.Is(err, ErrNotPaired) {
		t.Fatal("pair change leaked snapshot")
	}
}

func TestCategoryControlsUsesUnfilteredIndexIncludingInactiveScopes(t *testing.T) {
	svc, root, _ := regionsTestService(t)
	root["policyRules"] = []any{}
	rows := []any{
		map[string]any{"pid": "42", "type": "category", "action": "block", "target": "porn", "disabled": "1", "scope": []string{"02:00:00:00:00:99"}},
		map[string]any{"pid": "43", "type": "category", "action": "allow", "target": "games"},
		map[string]any{"pid": "44", "type": "dns", "action": "qos", "target": "synthetic.invalid"},
	}
	gets := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype != MTypeGet || data["item"] != "policies" {
			t.Fatal("category read attempted mutation or wrong getter")
		}
		gets++
		return completeRuleFixture(t, rows), nil
	})
	view, err := svc.GetCategoryControls(context.Background())
	if err != nil || gets != 1 || view.InventoryRules != 3 || len(view.Rules) != 2 {
		t.Fatalf("unfiltered category inventory %+v %v", view, err)
	}
	if !view.Rules[0].Rule.Disabled || view.Rules[0].ScopeKnown || view.Rules[0].Rule.ScopeLabel != "Scope not fully identified" || view.Rules[0].Rule.Scope[0] != "02:00:00:00:00:99" {
		t.Fatal("inactive selector was omitted or became global")
	}
}
func TestCategoryControlsRejectsPartialIndexInsteadOfFallingBackToInit(t *testing.T) {
	svc, root, _ := regionsTestService(t)
	root["policyRules"] = []any{map[string]any{"pid": "42", "type": "category", "action": "block", "target": "porn"}}
	for _, reply := range []string{`{"code":200,"data":{"policies":[],"number":1}}`, `{"code":200,"data":{"policies":[],"number":4097}}`, `{"code":200,"data":{"policies":[{"pid":"42"},{"pid":"42"}],"number":2}}`} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(reply), nil
		})
		if _, err := svc.GetCategoryControls(context.Background()); !errors.Is(err, ErrPolicyInventoryUnavailable) {
			t.Fatal("partial index became a full/empty category read", err)
		}
	}
}
