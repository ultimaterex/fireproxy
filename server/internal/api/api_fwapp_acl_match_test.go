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

func TestACLMatchAPIQueryAndFailureBoundary(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		calls++
		if mtype != fwapp.MTypeCmd || data["item"] != "acl:check" {
			t.Fatal("unexpected operation")
		}
		return json.RawMessage(`{"code":200,"data":{"matchedRule":null,"token":"SECRET"}}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/protection/acl-match?local_mac=02:00:00:00:00:01&local_port=12345&remote_type=ip&remote_value=192.0.2.1&remote_port=443&protocol=tcp&direction=outbound"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || calls != 1 || rr.Header().Get("Cache-Control") != "no-store" || strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), `"matched_rule":null`) {
		t.Fatalf("view %d %s", rr.Code, rr.Body.String())
	}
	for _, bad := range []string{path + "&raw=anything", path + "&protocol=udp", strings.Replace(path, "local_port=12345", "local_port=0", 1), strings.Replace(path, "direction=outbound", "direction=anything", 1)} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, bad, nil))
		if rr.Code != 400 || calls != 1 {
			t.Fatalf("invalid tuple read %d %d", rr.Code, calls)
		}
	}
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		return json.RawMessage(`{"code":200,"data":{}}`), nil
	})
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 502 {
		t.Fatal("missing match treated as empty")
	}
}
