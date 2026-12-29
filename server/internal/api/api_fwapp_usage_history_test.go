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

func TestStoredUsageHistoryEndpoint(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		return json.RawMessage(`{"code":200,"data":{"wan":[{"ts":1698796800,"stats":{"totalUpload":0,"secret":"SECRET"}}]}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/usage/history", nil))
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatalf("response %d %s", rr.Code, rr.Body.String())
	}
}
