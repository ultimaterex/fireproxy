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

func TestUsageFeatureAPIStrictNarrowCommandAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	enabled := false
	dynamic := map[string]string{"data_plan_alarm": "1", "private": "SECRET"}
	writes := 0
	apply := true
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"runtimeDynamicFeatures": dynamic, "runtimeFeatures": map[string]any{"data_plan_alarm": true, "data_plan": enabled}})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == fwapp.MTypeGet {
			if data["item"] == "networkProfiles" {
				return json.RawMessage(`{"code":200,"data":{"networkProfiles":{}}}`), nil
			}
			if data["item"] != "dataPlan" {
				t.Fatal("unexpected read")
			}
			raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"enable": enabled, "dataPlan": map[string]any{"total": 1000000000, "date": 15}}})
			return raw, nil
		}
		if mtype != fwapp.MTypeCmd || target != "0.0.0.0" || len(data) != 2 || data["value"].(map[string]any)["featureName"] != "data_plan" || len(data["value"].(map[string]any)) != 1 {
			t.Fatal("not narrow feature mutation")
		}
		writes++
		if apply {
			enabled = data["item"] == "enableFeature"
			dynamic["data_plan"] = "0"
			if enabled {
				dynamic["data_plan"] = "1"
			}
		}
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/usage/feature"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.UsageFeatureView
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") || view.Override != nil || !view.CanEnable {
		t.Fatal("unsafe feature read")
	}
	body := `{"revision":"` + view.Revision + `","enabled":true}`
	for _, bad := range []string{body + ` {}`, strings.TrimSuffix(body, "}") + `,"featureName":"ssh"}`, `{"revision":"` + view.Revision + `"}`, `{"revision":"` + view.Revision + `","enabled":null}`} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(bad)))
		if rr.Code != 400 || writes != 0 {
			t.Fatal("invalid feature patch accepted")
		}
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || dynamic["data_plan_alarm"] != "1" || json.Unmarshal(rr.Body.Bytes(), new(fwapp.UsageFeatureUpdate)) != nil {
		t.Fatalf("feature update %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale feature retried")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	_ = json.Unmarshal(rr.Body.Bytes(), &view)
	apply = false
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"revision":"`+view.Revision+`","enabled":false}`)))
	if rr.Code != 502 || writes != 2 {
		t.Fatal("uncertain feature accepted")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if !strings.Contains(rr.Body.String(), "usage.feature") || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("feature history missing or private")
	}
}
