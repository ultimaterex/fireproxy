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

func TestCategoryRuleConfigEndpointAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	config := map[string]any{"pid": "42", "action": "block", "type": "category", "target": "synthetic.invalid", "trafficDirection": "download", "priority": 2, "rateLimit": "20", "opaque": "SECRET"}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == fwapp.MTypeCmd {
			if data["item"] != "policy:update" {
				t.Fatal("wrong command")
			}
			value := data["value"].(map[string]any)
			if len(value) != 2 || value["pid"] != "42" {
				t.Fatal("not narrow")
			}
			for key, v := range value {
				config[key] = v
			}
			writes++
			return json.RawMessage(`{"code":200}`), nil
		}
		raw, _ := json.Marshal(map[string]any{"code": 200, "data": config})
		return raw, nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/protection/categories/rules/42/config"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.CategoryRuleConfigView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") || !view.Writable {
		t.Fatalf("get %d %s", rr.Code, rr.Body.String())
	}
	body := `{"revision":"` + view.Revision + `","notes":"SENSITIVE_NOTE"}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || config["opaque"] != "SECRET" {
		t.Fatalf("patch %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), "synthetic.invalid") || strings.Contains(rr.Body.String(), "SENSITIVE_NOTE") || !strings.Contains(rr.Body.String(), "category.rule_config") {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale draft wrote")
	}
	for _, invalid := range []string{`{"revision":"` + view.Revision + `","disabled":false}`, body + `{}`} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(invalid)))
		if rr.Code != 400 || writes != 1 {
			t.Fatal("invalid patch accepted")
		}
	}
}
