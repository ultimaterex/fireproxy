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

func TestDoHResolverPatchAndSafeHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	selected := []string{"cloudflare", "https://TOKEN@hidden.invalid/dns-query"}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == fwapp.MTypeSet {
			selected = append([]string{}, data["value"].(map[string]any)["servers"].([]string)...)
			writes++
			return json.RawMessage(`{"code":200}`), nil
		}
		raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"selectedServers": selected, "allServers": []string{"cloudflare", "google"}, "customizedServers": []string{"SECRET"}}})
		return raw, nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/services/doh/resolvers"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var before fwapp.DoHResolverView
	if json.Unmarshal(rr.Body.Bytes(), &before) != nil || rr.Code != 200 || strings.Contains(rr.Body.String(), "TOKEN") {
		t.Fatal("unsafe read")
	}
	payload, _ := json.Marshal(fwapp.DoHResolverPatch{Revision: before.Revision, Add: []string{"google"}})
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(string(payload))))
	if rr.Code != 200 || writes != 1 || rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("patch %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "TOKEN") || strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), "service.doh_resolvers") {
		t.Fatal("history missing or unsafe")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(string(payload))))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("conflicting revision applied")
	}
}
