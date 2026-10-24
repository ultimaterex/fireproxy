package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCategoryAppCapabilitiesExplicitFlagsAndAllowlist(t *testing.T) {
	raw := json.RawMessage(`{"youtube":{"features":{"acl":true,"timeUsage":false,"token":"SECRET_TOKEN"},"includedDomains":["SECRET_DOMAIN"],"displayName":"SECRET_LABEL"},"netflix":{"features":{"acl":false,"timeUsage":true}},"unknown":{"features":{"acl":"true","timeUsage":1}},"missing":{},"bad/id":{"features":{"acl":true}},"invalid":null}`)
	view := parseCategoryAppCapabilities(raw)
	if view == nil || len(view.Apps) != 4 || view.Invalid != 2 || view.Apps[0].ID != "missing" || view.Apps[1].ID != "netflix" {
		t.Fatalf("invalid capability rows: %+v", view)
	}
	if view.Apps[0].ACL != nil || view.Apps[0].TimeUsage != nil || view.Apps[2].ACL != nil || view.Apps[2].TimeUsage != nil {
		t.Fatal("unknown/string/numeric flags became booleans")
	}
	if view.Apps[1].ACL == nil || *view.Apps[1].ACL || view.Apps[1].TimeUsage == nil || !*view.Apps[1].TimeUsage || view.Apps[3].ACL == nil || !*view.Apps[3].ACL || view.Apps[3].TimeUsage == nil || *view.Apps[3].TimeUsage {
		t.Fatal("explicit true and false lost")
	}
	encoded, _ := json.Marshal(view)
	for _, forbidden := range []string{"SECRET", "includedDomains", "displayName", "token", "bad/id"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("unallowlisted capability data retained: %s", forbidden)
		}
	}
}

func TestCategoryAppCapabilitiesUnknownEmptyAndBounded(t *testing.T) {
	for _, raw := range []string{"", `null`, `[]`, `"invalid"`} {
		if parseCategoryAppCapabilities(json.RawMessage(raw)) != nil {
			t.Fatalf("missing/malformed metadata became an empty catalog: %s", raw)
		}
	}
	empty := parseCategoryAppCapabilities(json.RawMessage(`{}`))
	if empty == nil || empty.Apps == nil || len(empty.Apps) != 0 {
		t.Fatal("known empty metadata lost")
	}
	apps := map[string]any{}
	for i := 0; i < maxCategoryAppCapabilities+3; i++ {
		apps[fmt.Sprintf("app-%04d", i)] = map[string]any{"features": map[string]any{"acl": true}}
	}
	raw, _ := json.Marshal(apps)
	view := parseCategoryAppCapabilities(raw)
	if len(view.Apps) != maxCategoryAppCapabilities || view.Omitted != 3 || view.Apps[0].ID != "app-0000" || view.Apps[len(view.Apps)-1].ID != "app-0511" {
		t.Fatal("capability bounds/order lost")
	}
}

func TestCategoryControlsIncludesNormalInitAppCapabilitiesWithoutExtraGetter(t *testing.T) {
	svc, root, _ := regionsTestService(t)
	root["appConfs"] = map[string]any{"youtube": map[string]any{"features": map[string]any{"acl": true, "timeUsage": false}}}
	gets := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype != MTypeGet || data["item"] != "policies" {
			t.Fatal("capability read invoked a new getter or mutation")
		}
		gets++
		return completeRuleFixture(t, root["policyRules"]), nil
	})
	view, err := svc.GetCategoryControls(context.Background())
	if err != nil || gets != 1 || view.AppCapabilities == nil || len(view.AppCapabilities.Apps) != 1 || view.AppCapabilities.Apps[0].ACL == nil || !*view.AppCapabilities.Apps[0].ACL {
		t.Fatalf("normal init metadata was not preserved: %+v %v", view, err)
	}
}
