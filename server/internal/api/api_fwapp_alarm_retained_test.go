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

func TestRetainedAlarmAPIStrictPassiveAndNoStore(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, kind string, data map[string]any, _ string) (json.RawMessage, error) {
		calls++
		if kind != fwapp.MTypeGet {
			t.Fatal("capture mutated source")
		}
		if data["item"] == "alarmIDs" {
			return json.RawMessage(`{"code":200,"data":{"activeAlarmIDs":["42"],"archivedAlarmIDs":[]}}`), nil
		}
		if data["item"] != "alarms" {
			t.Fatal("unexpected source item")
		}
		return json.RawMessage(`{"code":200,"data":{"count":1,"alarms":[{"aid":"42","credential":"SECRET"}]}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/alarms/retained?state=active"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || calls != 3 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), `"complete":true`) || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatalf("capture%d %s calls%d", rr.Code, rr.Body.String(), calls)
	}
	for _, bad := range []string{"/v1/fw-app/alarms/retained", path + "&state=archived", path + "&count=9999", "/v1/fw-app/alarms/retained?state=other"} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, bad, nil))
		if rr.Code != 400 || calls != 3 {
			t.Fatalf("invalid request%d %s", rr.Code, rr.Body.String())
		}
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))
	if rr.Code != 405 || calls != 3 {
		t.Fatal("capture exposes write route")
	}
}
