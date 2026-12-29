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

func TestSafeSearchConfigEndpointAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	config := map[string]any{"google": "on", "youtube": "on", "opaque": "SECRET"}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if target != "0.0.0.0" || data["item"] != "safeSearchConfig" {
			t.Fatal("wrong operation")
		}
		if mtype == fwapp.MTypeSet {
			writes++
			config = data["value"].(map[string]any)
			return json.RawMessage(`{"code":200}`), nil
		}
		raw, _ := json.Marshal(map[string]any{"code": 200, "data": config})
		return raw, nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/protection/safe-search/config"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.SafeSearchConfigView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") || rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("read %d %s", rr.Code, rr.Body.String())
	}
	body := `{"revision":"` + view.Revision + `","platforms":{"google":"off"}}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || config["opaque"] != "SECRET" || config["youtube"] != "on" {
		t.Fatalf("update %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), "youtube") || !strings.Contains(rr.Body.String(), "protection.safe_search_config") {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale write repeated")
	}
	for _, invalid := range []string{`{"revision":"` + view.Revision + `","runtime":false}`, body + `{}`} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(invalid)))
		if rr.Code != 400 || writes != 1 {
			t.Fatal("invalid request accepted")
		}
	}
}
