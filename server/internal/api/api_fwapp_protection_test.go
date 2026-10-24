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

func TestProtectionReadEndpoint(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"policy":{"qos":{"state":true,"password":"SECRET"}},"weakPasswordScanResult":{"tasks":{"latest":{"state":"complete","ts":1700000000,"results":[{"host":"SECRET","result":[{"password":"SECRET"}]}]}}}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/protection", nil))
	if rr.Code != http.StatusOK || rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d %s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), "password") {
		t.Fatal("unsafe payload")
	}
	var view fwapp.ProtectionEnvelope
	if err := json.Unmarshal(rr.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Snapshot == nil || view.Snapshot.Queue == nil || view.Snapshot.Queue.Enabled == nil || !*view.Snapshot.Queue.Enabled {
		t.Fatal("missing reported queue state")
	}
	if view.Snapshot.Scan == nil || view.Snapshot.Scan.Latest.ResultRows == nil {
		t.Fatal("missing passive result rows")
	}
	rows := *view.Snapshot.Scan.Latest.ResultRows
	if len(rows) != 1 || len(rows[0].ID) != 64 || rows[0].Device != "" || rows[0].FindingRecords == nil || *rows[0].FindingRecords != 1 {
		t.Fatal("passive result identity or unknown target lost")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/protection", nil))
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected operational route %d", rr.Code)
	}
}
