package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/store"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const scopeAPIPath = "/v1/fw-app/protection/scan-scope"

func scanScopeAPIRead(t *testing.T, mux *http.ServeMux) fwapp.ScanScopeView {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", scopeAPIPath, nil))
	var v fwapp.ScanScopeView
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &v) != nil || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal(w.Code, w.Body.String())
	}
	return v
}
func TestScanScopeAPIRegisteredReadWritePreservationAndHistory(t *testing.T) {
	s, root, mux, persist := scanScheduleAPIFixture(t)
	calls := 0
	s.SetSendFn(func(_ context.Context, _ fwapp.Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if kind != fwapp.MTypeSet || target != "0.0.0.0" {
			t.Fatal("wrong operation")
		}
		policy := data["value"].(map[string]any)["weak_password_scan"].(map[string]json.RawMessage)
		if string(policy["state"]) != "true" || string(policy["includeVPNNetworks"]) != "false" || string(policy["cron"]) != `"0 3 * * 1"` || !strings.Contains(string(policy["opaque"]), "SECRET") {
			t.Fatal(policy)
		}
		root["policy"].(map[string]any)["weak_password_scan"] = policy
		return json.RawMessage(`{"code":200}`), nil
	})
	v := scanScopeAPIRead(t, mux)
	if !v.Writable || calls != 0 {
		t.Fatal(v, calls)
	}
	body := fmt.Sprintf(`{"revision":%q,"default_inclusion":true,"include_vpn_networks":false}`, v.Revision)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PATCH", scopeAPIPath, strings.NewReader(body)))
	if w.Code != 200 || calls != 1 || !strings.Contains(w.Body.String(), `"outcome":"stored_scope_observed"`) || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PATCH", scopeAPIPath, strings.NewReader(body)))
	if w.Code != 409 || calls != 1 {
		t.Fatal("revision replay", w.Code, calls)
	}
	events, e := persist.QueryControlEvents(store.ControlEventQuery{Scheme: "firewalla", Action: "protection.scan_scope", Limit: 10})
	if e != nil || len(events) != 1 || events[0].Target != "existing_global_selection" {
		t.Fatal(events, e)
	}
}
func TestScanScopeAPIRejectsMissingNullAndUnrelatedFieldsWithoutSubmission(t *testing.T) {
	s, _, mux, _ := scanScheduleAPIFixture(t)
	s.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid PATCH reached source")
		return nil, nil
	})
	v := scanScopeAPIRead(t, mux)
	for _, tail := range []string{``, `,"default_inclusion":null,"include_vpn_networks":false`, `,"default_inclusion":false,"include_vpn_networks":null`, `,"default_inclusion":false,"include_vpn_networks":false,"runtime_enabled":true`, `,"default_inclusion":false,"include_vpn_networks":false,"cron":"* * * * *"`} {
		body := fmt.Sprintf(`{"revision":%q%s}`, v.Revision, tail)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("PATCH", scopeAPIPath, strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatal(body, w.Code, w.Body.String())
		}
	}
	for _, method := range []string{"GET", "PATCH"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, scopeAPIPath+"?target=other", strings.NewReader(`{}`)))
		if w.Code != 400 {
			t.Fatal("arbitrary query", w.Code)
		}
	}
}

func TestScanScopeAPIAuthTrailingAndOversizeRejected(t *testing.T) {
	_, _, mux, _ := scanScheduleAPIFixture(t)
	middleware := (&auth.Middleware{}).Handler(mux)
	for _, method := range []string{"GET", "PATCH"} {
		w := httptest.NewRecorder()
		middleware.ServeHTTP(w, httptest.NewRequest(method, scopeAPIPath, strings.NewReader(`{}`)))
		if w.Code != 401 {
			t.Fatal(method, w.Code)
		}
	}
	v := scanScopeAPIRead(t, mux)
	body := fmt.Sprintf(`{"revision":%q,"default_inclusion":true,"include_vpn_networks":false}`, v.Revision)
	for _, raw := range []string{body + ` {}`, `{"padding":"` + strings.Repeat("x", 5000) + `"}`, fmt.Sprintf(`{"revision":%q,"default_inclusion":"false","include_vpn_networks":false}`, v.Revision)} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("PATCH", scopeAPIPath, strings.NewReader(raw)))
		if w.Code != 400 {
			t.Fatal("non-strict body accepted", w.Code, w.Body.String())
		}
	}
}
