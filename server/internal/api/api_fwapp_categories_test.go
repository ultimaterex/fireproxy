package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCategoryControlsAPIPassiveNoStore(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"policyRules":[{"pid":"42","type":"category","action":"block","target":"lookalike_domain","private":"SECRET"}],"policy":{},"customizedCategories":{"cc_1":{"name":"Synthetic list","elements":["SECRET.invalid"],"password":"SECRET"}},"appConfs":{"synthetic-video":{"features":{"acl":true,"timeUsage":false,"token":"SECRET"},"includedDomains":["SECRET"]}}}`), nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == fwapp.MTypeGet && data["item"] == "policies" {
			return json.RawMessage(`{"code":200,"data":{"policies":[{"pid":"42","type":"category","action":"block","target":"lookalike_domain","private":"SECRET"}],"number":1}}`), nil
		}
		t.Fatal("passive category API sent control")
		return nil, nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/protection/categories", nil))
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), "lookalike_domain") || !strings.Contains(rr.Body.String(), `"inventory_rules":1`) || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatalf("unsafe category read %d %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"app_capabilities":{"apps":[{"id":"synthetic-video","acl":true,"time_usage":false}]}`) || strings.Contains(rr.Body.String(), "includedDomains") {
		t.Fatal("passive app flags missing or raw metadata exposed")
	}
	if !strings.Contains(rr.Body.String(), `"custom_definitions":{"categories":[{"id":"cc_1","name":"Synthetic list","element_count":1}]}`) || strings.Contains(rr.Body.String(), `"elements"`) {
		t.Fatal("custom definition allowlist lost")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/protection/categories", nil))
	if rr.Code != 405 {
		t.Fatal("read route accepted write")
	}
}
