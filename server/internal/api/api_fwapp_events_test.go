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

func TestUpstreamEventsEndpoint(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		return json.RawMessage(`{"code":200,"data":[{"ts":1700000000000,"event_type":"state","labels":{"token":"SECRET"}}]}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	for _, test := range []struct {
		url    string
		status int
	}{
		{"/v1/fw-app/events?source=system&begin=1699999999000&end=1700000001000", 200},
		{"/v1/fw-app/events?source=cmd&begin=1699999999000&end=1700000001000", 400},
		{"/v1/fw-app/events?source=system&begin=0&end=9999999999999", 400},
	} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, test.url, nil))
		if rr.Code != test.status || rr.Header().Get("Cache-Control") != "no-store" || strings.Contains(rr.Body.String(), "SECRET") {
			t.Fatalf("response %d %s", rr.Code, rr.Body.String())
		}
		if rr.Code == http.StatusOK && (!strings.Contains(rr.Body.String(), `"response_rows":1`) || !strings.Contains(rr.Body.String(), `"response_limit_reached":false`) || !strings.Contains(rr.Body.String(), `"read_at":`)) {
			t.Fatal("event response coverage metadata missing")
		}
	}
}
