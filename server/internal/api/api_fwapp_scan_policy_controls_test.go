package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/store"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScanPolicyControlsAPIStrictBoundaries(t *testing.T) {
	s, _, mux, _ := scanScheduleAPIFixture(t)
	s.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid request reached source")
		return nil, nil
	})
	const path = "/v1/fw-app/protection/scan-policy-controls"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, suffix := range []string{"", "/override", "/runtime"} {
		method := "PATCH"
		if suffix == "" {
			method = "GET"
		}
		w = httptest.NewRecorder()
		(&auth.Middleware{}).Handler(mux).ServeHTTP(w, httptest.NewRequest(method, path+suffix, strings.NewReader(`{}`)))
		if w.Code != 401 {
			t.Fatal(method, suffix, w.Code)
		}
	}
	for _, suffix := range []string{"/override", "/runtime"} {
		for _, body := range []string{`{}`, `{"revision":"x","unknown":true}`, `{} {}`, `{"padding":"` + strings.Repeat("x", 5000) + `"}`} {
			w = httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("PATCH", path+suffix, strings.NewReader(body)))
			if w.Code != 400 {
				t.Fatal(suffix, w.Code, w.Body.String())
			}
		}
	}
}

func TestScanPolicyControlsAPIOverrideReadbackAndHistory(t *testing.T) {
	s, root, mux, persist := scanScheduleAPIFixture(t)
	calls := 0
	s.SetSendFn(func(_ context.Context, _ fwapp.Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if kind != fwapp.MTypeSet || target != "02:00:00:00:00:01" {
			t.Fatalf("unexpected command %s %s", kind, target)
		}
		root["hosts"].([]any)[0].(map[string]any)["policy"].(map[string]any)["weak_password_scan"] = data["value"].(map[string]any)["weak_password_scan"]
		return json.RawMessage(`{"code":200}`), nil
	})
	const path = "/v1/fw-app/protection/scan-policy-controls"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	var view fwapp.ScanPolicyControlsView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Scopes) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	body := fmt.Sprintf(`{"revision":%q,"kind":"device","id":"02:00:00:00:00:01","state":"exclude"}`, view.Revision)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PATCH", path+"/override", strings.NewReader(body)))
	if w.Code != 200 || calls != 1 || !strings.Contains(w.Body.String(), `"outcome":"stored_override_observed"`) || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal(w.Code, w.Body.String(), calls)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PATCH", path+"/override", strings.NewReader(body)))
	if w.Code != 409 || calls != 1 {
		t.Fatal("replayed", w.Code, calls)
	}
	events, err := persist.QueryControlEvents(store.ControlEventQuery{Scheme: "firewalla", Action: "protection.scan_override", Limit: 10})
	if err != nil || len(events) != 1 || events[0].Target != "device:02:00:00:00:00:01" {
		t.Fatal(events, err)
	}
}
