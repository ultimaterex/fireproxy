package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
)

func TestRegionsAPIReviewTokenExactScopeAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	rows := []any{}
	writes := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policyRules": rows, "networkProfiles": map[string]any{"lan-one": map[string]any{"name": "Synthetic LAN", "policy": map[string]any{}}}, "policy": map[string]any{"private": "SECRET"}})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == fwapp.MTypeGet && data["item"] == "policies" {
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"policies": rows, "number": len(rows)}})
			return raw, nil
		}
		if mtype == fwapp.MTypeGet {
			if data["item"] != "country:supported" {
				t.Fatal("wrong read")
			}
			return json.RawMessage(`{"code":200,"data":{"supported":["US","GB"]}}`), nil
		}
		if mtype != fwapp.MTypeCmd || data["item"] != "policy:create" || target != "0.0.0.0" {
			t.Fatal("wrong write")
		}
		value := data["value"].(map[string]any)
		if len(value) != 5 || value["target"] != "US" || value["tag"].([]string)[0] != "intf:lan-one" {
			t.Fatal("not the reviewed network rule")
		}
		row := map[string]any{"pid": "100"}
		for key, v := range value {
			row[key] = v
		}
		rows = append(rows, row)
		writes++
		raw, _ := json.Marshal(map[string]any{"code": 200, "data": row})
		return raw, nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/protection/regions"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.RegionsView
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || !view.Writable || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("unsafe/missing read")
	}
	body := `{"country":"US","kind":"network","id":"lan-one","direction":"outbound","revision":"` + view.Revision + `"}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || !strings.Contains(rr.Body.String(), `"direction":"outbound"`) {
		t.Fatalf("create %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if !strings.Contains(rr.Body.String(), "protection.region_rule") || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale create wrote")
	}
	for _, bad := range []string{body + `{}`, strings.TrimSuffix(body, "}") + `,"disabled":true}`} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(bad)))
		if rr.Code != 400 || writes != 1 {
			t.Fatal("unreviewed fields accepted")
		}
	}
}
