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

func TestDDNSConfigEndpointAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	ddns := map[string]any{"state": true, "opaque": "SECRET"}
	writes := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": map[string]any{"ddns": ddns}})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype != fwapp.MTypeSet {
			t.Fatal("unexpected write")
		}
		ddns = data["value"].(map[string]any)["ddns"].(map[string]any)
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/ddns/config"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.DDNSConfigView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("unsafe read")
	}
	body := `{"revision":"` + view.Revision + `","enabled":false}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || ddns["opaque"] != "SECRET" {
		t.Fatalf("update %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), "network.ddns_config") {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale write repeated")
	}
}

func TestDDNSWANEndpointConsentAndPrivateHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	ddns := map[string]any{"state": true, "wanUUID": "UNREPORTED_PRIVATE_WAN", "wanIP": "PRIVATE_ADDRESS", "opaque": "SECRET"}
	profiles := map[string]any{"wan-one": map[string]any{"uuid": "wan-one", "type": "wan", "intf": "eth0"}}
	writes := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": map[string]any{"ddns": ddns}, "networkProfiles": profiles})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		ddns = data["value"].(map[string]any)["ddns"].(map[string]any)
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/ddns/config"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.DDNSConfigView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "PRIVATE") {
		t.Fatal("selector leak")
	}
	body := `{"revision":"` + view.Revision + `","wan_selection":{"mode":"wan","id":"wan-one"}}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 400 || writes != 0 {
		t.Fatal("override cleared without consent")
	}
	body = strings.TrimSuffix(body, "}") + `,"clear_address_override":true}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || ddns["wanUUID"] != "wan-one" || ddns["opaque"] != "SECRET" {
		t.Fatalf("write %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	for _, private := range []string{"PRIVATE", "SECRET", "wan-one"} {
		if strings.Contains(rr.Body.String(), private) {
			t.Fatal("private selector/history leaked")
		}
	}
	if !strings.Contains(rr.Body.String(), "wan_mode") || !strings.Contains(rr.Body.String(), "address_override") {
		t.Fatal("selector mode history missing")
	}
}
