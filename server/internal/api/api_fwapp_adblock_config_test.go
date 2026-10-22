package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdBlockConfigEndpointAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	qos := map[string]any{"fastmode": true, "userconfig": map[string]any{"ads-adv": "off"}, "opaque": "SECRET"}
	writes := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": map[string]any{"adblock_ext": qos}})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype != fwapp.MTypeSet {
			t.Fatal("unexpected write")
		}
		qos = data["value"].(map[string]any)["adblock_ext"].(map[string]any)
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/protection/adblock/config"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	var view fwapp.AdBlockConfigView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("unsafe read")
	}
	body := `{"revision":"` + view.Revision + `","mode":"strict"}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || qos["opaque"] != "SECRET" {
		t.Fatalf("update %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), controlhist.ActionAdBlockConfig) {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale write repeated")
	}
}
