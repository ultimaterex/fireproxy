package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
)

func TestAlarmArchiveAPIPassiveNoStoreAndNoMutationRoute(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	reads := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		t.Fatal("archive must not fetch normal init or active alarms")
		return nil, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, kind string, data map[string]any, _ string) (json.RawMessage, error) {
		if kind != fwapp.MTypeGet || data["item"] != "archivedAlarms" {
			t.Fatal("unexpected archive operation")
		}
		reads++
		return json.RawMessage(`{"code":200,"data":{"count":1,"alarms":[{"aid":"42","type":"ALARM_VIDEO","timestamp":1700000000,"credential":"SECRET"}]}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/alarms/archived", nil))
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), `"aid":42`) || strings.Contains(rr.Body.String(), "SECRET") || reads != 1 {
		t.Fatalf("archive %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/alarms/archived", nil))
	if rr.Code != 405 || reads != 1 {
		t.Fatal("archive exposed a mutation")
	}
}
