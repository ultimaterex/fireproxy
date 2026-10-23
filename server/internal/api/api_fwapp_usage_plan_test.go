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

func TestUsagePlanEndpointPreservesScopesAndBlocksLossyWrites(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	config := map[string]any{"total": 1000000000, "date": 15, "wanConfs": map[string]any{"synthetic-wan": map[string]any{"date": 20, "enable": true, "opaque": "SECRET"}}}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == fwapp.MTypeGet && data["item"] == "networkProfiles" {
			return json.RawMessage(`{"code":200,"data":{"networkProfiles":{"wan-new":{"uuid":"wan-new","type":"wan","intf":"eth9","policy":{"private":"SECRET"}}}}}`), nil
		}
		if data["item"] != "dataPlan" {
			t.Fatal("unexpected item")
		}
		if mtype == fwapp.MTypeGet {
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"dataPlan": config, "enable": true}})
			return raw, nil
		}
		if mtype != fwapp.MTypeSet || target != "0.0.0.0" {
			t.Fatal("wrong scope")
		}
		writes++
		config = data["value"].(map[string]any)
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/usage/plan"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.UsagePlanView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") || rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unsafe read %d %s", rr.Code, rr.Body.String())
	}
	body := `{"revision":"` + view.Revision + `","wans":[{"id":"synthetic-wan","reset_day":21}]}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || config["total"] == nil || config["wanConfs"].(map[string]any)["synthetic-wan"].(map[string]any)["opaque"] != "SECRET" {
		t.Fatalf("patch %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), "synthetic-wan") || !strings.Contains(rr.Body.String(), "usage.plan") {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale retry wrote")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || !view.WANInventoryAvailable {
		t.Fatal("new WAN catalog unavailable")
	}
	addition := `{"revision":"` + view.Revision + `","wans":[{"id":"wan-new","create":true,"total_bytes":500000000,"reset_day":5}]}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(addition)))
	if rr.Code != 200 || writes != 2 || config["wanConfs"].(map[string]any)["wan-new"].(map[string]any)["enable"] != false || config["wanConfs"].(map[string]any)["synthetic-wan"].(map[string]any)["opaque"] != "SECRET" {
		t.Fatalf("new WAN %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "wan-new") || strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), `"alarm_enabled":false`) {
		t.Fatal("new WAN history unsafe or incomplete")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil {
		t.Fatal("alarm read failed")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"revision":"`+view.Revision+`","wans":[{"id":"wan-new","alarm_enabled":true}]}`)))
	if rr.Code != 200 || writes != 3 || config["wanConfs"].(map[string]any)["wan-new"].(map[string]any)["enable"] != true {
		t.Fatalf("alarm patch %d %s", rr.Code, rr.Body.String())
	}
	config["future"] = "SECRET"
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || view.Writable || view.BlockedReason == "" || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("lossy read was writable")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"revision":"`+view.Revision+`","reset_day":1}`)))
	if rr.Code != 409 || writes != 3 {
		t.Fatal("lossy setter used")
	}
	for _, bad := range []string{`{"revision":"` + view.Revision + `","enable":true}`, `{"revision":"` + view.Revision + `","reset_day":1.5}`, `{"revision":"` + view.Revision + `","total_bytes":9007199254740992}`, `{"revision":"` + view.Revision + `"} {}`} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(bad)))
		if rr.Code != 400 || writes != 3 {
			t.Fatal("invalid patch accepted")
		}
	}
}
