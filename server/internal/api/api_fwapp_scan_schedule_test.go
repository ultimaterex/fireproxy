package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/store"
)

const scanScheduleAPIPath = "/v1/fw-app/protection/scan-schedule"

func scanScheduleAPIFixture(t *testing.T) (*fwapp.Service, map[string]any, *http.ServeMux, *store.Persist) {
	t.Helper()
	svc := fwAppTestPair(t, nil)
	root := map[string]any{
		"timezone":        "America/New_York",
		"policy":          map[string]any{"weak_password_scan": map[string]any{"cron": "0 3 * * 1", "state": false, "includeVPNNetworks": true, "ts": 1234, "opaque": map[string]any{"password": "SECRET"}}, "unrelated": "SECRET"},
		"runtimeFeatures": map[string]any{"weak_password_scan": false},
		"hosts":           []any{map[string]any{"mac": "02:00:00:00:00:01", "policy": map[string]any{"weak_password_scan": map[string]any{"state": true}}}},
	}
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(root)
		return raw, nil
	})
	_, mux, persist := fwAppHistServer(t, svc, nil)
	return svc, root, mux, persist
}

func scanScheduleAPIRead(t *testing.T, mux *http.ServeMux) fwapp.ScanScheduleView {
	t.Helper()
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, scanScheduleAPIPath, nil))
	var view fwapp.ScanScheduleView
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || len(view.Revision) != 64 || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatalf("unsafe/unavailable scan schedule GET %d %s", rr.Code, rr.Body.String())
	}
	return view
}

func TestScanScheduleAPIReviewPreservationReadbackAndHistory(t *testing.T) {
	svc, root, mux, persist := scanScheduleAPIFixture(t)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		writes++
		if mtype != fwapp.MTypeSet || target != "0.0.0.0" || data["item"] != "policy" || len(data) != 2 {
			t.Fatal("schedule request issued wrong operation")
		}
		values := data["value"].(map[string]any)
		if len(values) != 1 {
			t.Fatal("unrelated policy changed")
		}
		policy := values["weak_password_scan"].(map[string]json.RawMessage)
		if string(policy["cron"]) != `"30 4 * * 2"` || string(policy["state"]) != "false" || string(policy["includeVPNNetworks"]) != "true" || string(policy["ts"]) != "1234" || !strings.Contains(string(policy["opaque"]), "SECRET") {
			t.Fatalf("raw independent/opaque fields not preserved %+v", policy)
		}
		root["policy"].(map[string]any)["weak_password_scan"] = policy
		return json.RawMessage(`{"code":200}`), nil
	})
	view := scanScheduleAPIRead(t, mux)
	if !view.Writable || view.Schedule == nil || view.DefaultInclusion == nil || *view.DefaultInclusion || view.IncludeVPNNetworks == nil || !*view.IncludeVPNNetworks || view.RuntimeEnabled == nil || *view.RuntimeEnabled || writes != 0 {
		t.Fatalf("observation conflates independent inputs %+v", view)
	}
	body := fmt.Sprintf(`{"revision":%q,"weekday":2,"hour":4,"minute":30}`, view.Revision)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(body)))
	var result fwapp.ScanScheduleUpdate
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &result) != nil || !result.Changed || !result.Attempted || result.View == nil || result.View.Cron != "30 4 * * 2" || result.Outcome != "stored_schedule_observed" || writes != 1 || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatalf("stored-only confirmation %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale review submitted duplicate setter")
	}
	// A freshly read, identical weekly tuple is a no-op, preserving cron bytes.
	body = fmt.Sprintf(`{"revision":%q,"weekday":2,"hour":4,"minute":30}`, result.View.Revision)
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || !strings.Contains(rr.Body.String(), `"outcome":"unchanged"`) || !strings.Contains(rr.Body.String(), `"attempted":false`) {
		t.Fatalf("no-op wrote schedule %d %s", rr.Code, rr.Body.String())
	}
	events, err := persist.QueryControlEvents(store.ControlEventQuery{Scheme: "firewalla", Action: "protection.scan_schedule", Limit: 10})
	if err != nil || len(events) != 1 || events[0].Target != "existing_global_schedule" {
		t.Fatalf("history %+v %v", events, err)
	}
	encoded, _ := json.Marshal(events)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "02:00:00:00:00:01") || strings.Contains(string(encoded), view.Revision) || !strings.Contains(string(encoded), "30 4 * * 2") {
		t.Fatalf("unsafe schedule history %s", encoded)
	}
}

func TestScanScheduleAPIStrictRequiredFieldsAndBodyBounds(t *testing.T) {
	svc, _, mux, _ := scanScheduleAPIFixture(t)
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid request reached setter")
		return nil, nil
	})
	view := scanScheduleAPIRead(t, mux)
	body := fmt.Sprintf(`{"revision":%q,"weekday":0,"hour":0,"minute":0}`, view.Revision)
	malformed := []string{
		`{}`, fmt.Sprintf(`{"revision":%q}`, view.Revision),
		strings.Replace(body, `,"weekday":0`, "", 1), strings.Replace(body, `,"hour":0`, "", 1), strings.Replace(body, `,"minute":0`, "", 1),
		strings.Replace(body, `"weekday":0`, `"weekday":null`, 1), strings.Replace(body, `"hour":0`, `"hour":null`, 1), strings.Replace(body, `"minute":0`, `"minute":null`, 1),
		strings.Replace(body, `"weekday":0`, `"weekday":7`, 1), strings.Replace(body, `"hour":0`, `"hour":24`, 1), strings.Replace(body, `"minute":0`, `"minute":60`, 1), strings.Replace(body, `"minute":0`, `"minute":-1`, 1), strings.Replace(body, `"minute":0`, `"minute":"0"`, 1), strings.Replace(body, `"minute":0`, `"minute":0.5`, 1),
		strings.TrimSuffix(body, "}") + `,"cron":"0 * * * *"}`,
		strings.TrimSuffix(body, "}") + `,"enabled":true}`,
		body + ` {}`, body + strings.Repeat(" ", 4096) + `{}`, `null`,
	}
	for _, bad := range malformed {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(bad)))
		if rr.Code != 400 {
			t.Fatalf("malformed patch accepted %d %s body%s", rr.Code, rr.Body.String(), bad)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(method, scanScheduleAPIPath+"?cron=arbitrary", strings.NewReader(body)))
		if rr.Code != 400 {
			t.Fatalf("query parameter accepted method%s status%d", method, rr.Code)
		}
	}
}

func TestScanScheduleAPIZeroTupleRequiresExplicitFields(t *testing.T) {
	svc, root, mux, _ := scanScheduleAPIFixture(t)
	view := scanScheduleAPIRead(t, mux)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		writes++
		next := data["value"].(map[string]any)["weak_password_scan"].(map[string]json.RawMessage)
		if string(next["cron"]) != `"0 0 * * 0"` {
			t.Fatal("zero tuple not preserved")
		}
		root["policy"].(map[string]any)["weak_password_scan"] = next
		return json.RawMessage(`{"code":200}`), nil
	})
	body := fmt.Sprintf(`{"revision":%q,"weekday":0,"hour":0,"minute":0}`, view.Revision)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 {
		t.Fatalf("explicit Sunday midnight rejected %d %s", rr.Code, rr.Body.String())
	}
}

func TestScanScheduleAPIReadonlyAndUncertainOutcomes(t *testing.T) {
	for _, mode := range []string{"missing_policy", "missing_cron", "missing_timezone", "invalid_timezone", "transport", "rollback"} {
		t.Run(mode, func(t *testing.T) {
			svc, root, mux, persist := scanScheduleAPIFixture(t)
			switch mode {
			case "missing_policy":
				delete(root, "policy")
			case "missing_cron":
				delete(root["policy"].(map[string]any)["weak_password_scan"].(map[string]any), "cron")
			case "missing_timezone":
				delete(root, "timezone")
			case "invalid_timezone":
				root["timezone"] = "not-a-timezone"
			}
			view := scanScheduleAPIRead(t, mux)
			writes := 0
			svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
				writes++
				if mode == "transport" {
					return nil, errors.New("SECRET internal error")
				}
				return json.RawMessage(`{"code":200}`), nil
			})
			body := fmt.Sprintf(`{"revision":%q,"weekday":2,"hour":4,"minute":30}`, view.Revision)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(body)))
			if mode == "transport" || mode == "rollback" {
				if rr.Code != 502 || writes != 1 || strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), `"view"`) || !strings.Contains(rr.Body.String(), `"outcome":"uncertain"`) {
					t.Fatalf("ambiguous response falsely confirmed %d %s", rr.Code, rr.Body.String())
				}
				events, err := persist.QueryControlEvents(store.ControlEventQuery{Action: "protection.scan_schedule", Limit: 10})
				if err != nil || len(events) != 1 || events[0].AfterJSON != "" || strings.Contains(events[0].Error, "SECRET") {
					t.Fatalf("uncertain history %+v %v", events, err)
				}
				rr = httptest.NewRecorder()
				mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, scanScheduleAPIPath, strings.NewReader(body)))
				if rr.Code != 409 || writes != 1 {
					t.Fatal("uncertain revision replayed")
				}
			} else if view.Writable || rr.Code != 409 || writes != 0 {
				t.Fatalf("readonly policy creation %d %+v writes%d", rr.Code, view, writes)
			}
		})
	}
}
