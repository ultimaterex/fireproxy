package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
)

func TestScanManagementAPIReviewStartAndHistoryPrivacy(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","name":"Synthetic device","password":"SECRET"}],"weakPasswordScanResult":{"tasks":{"old":{"ts":100,"state":"complete","results":[]}}}}`), nil
	})
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		writes++
		if mtype != fwapp.MTypeCmd || data["item"] != "scheduleWeakPasswordScanTask" {
			t.Fatal("wrong operation")
		}
		return json.RawMessage(`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"ts":101,"state":"queued","password":"SECRET","results":[]}}}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	const path = "/v1/fw-app/protection/scan-management"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.ScanManagementView
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || view.ReviewToken == "" || strings.Contains(rr.Body.String(), "SECRET") || writes != 0 {
		t.Fatalf("review %d %s", rr.Code, rr.Body.String())
	}
	body := fmt.Sprintf(`{"action":"start","target":"02:00:00:00:00:01","review_token":%q}`, view.ReviewToken)
	for _, bad := range []string{body + ` {}`, strings.TrimSuffix(body, "}") + `,"password":"SECRET"}`, body + strings.Repeat(" ", 4096) + `{}`, `{"action":"arbitrary","review_token":"` + view.ReviewToken + `"}`} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(bad)))
		if rr.Code != 400 || writes != 0 {
			t.Fatalf("bad request %d writes%d", rr.Code, writes)
		}
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), "new_matching_task_observed") {
		t.Fatalf("start %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("replay attempted another command")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if !strings.Contains(rr.Body.String(), "protection.scan_start") || !strings.Contains(rr.Body.String(), "single_host") || strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), view.ReviewToken) || strings.Contains(rr.Body.String(), "02:00:00:00:00:01") {
		t.Fatalf("unsafe/missing history %s", rr.Body.String())
	}
}

func TestScanManagementAPIGlobalStopIsUncertain(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"hosts":[],"weakPasswordScanResult":{"tasks":{"old":{"ts":100,"state":"scanning"}}}}`), nil
	})
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		writes++
		if data["item"] != "stopWeakPasswordScanTask" {
			t.Fatal("wrong global operation")
		}
		return json.RawMessage(`{"code":200,"data":{"tasks":{"old":{"ts":100,"state":"stopped"}}}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	const path = "/v1/fw-app/protection/scan-management"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.ScanManagementView
	if json.Unmarshal(rr.Body.Bytes(), &view) != nil {
		t.Fatal(rr.Body.String())
	}
	body := fmt.Sprintf(`{"action":"stop_all","review_token":%q}`, view.ReviewToken)
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	if rr.Code != 502 || writes != 1 || !strings.Contains(rr.Body.String(), `"outcome":"uncertain"`) || !strings.Contains(rr.Body.String(), "all_queued_and_scanning_tasks") {
		t.Fatalf("global stop overclaimed %d %s", rr.Code, rr.Body.String())
	}
}
