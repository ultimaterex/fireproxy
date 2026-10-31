package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/api"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemoteNeighborsHTTP(t *testing.T) {
	svc := mspAPIService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != fwapp.MTypeGet || data["item"] != "neighbors" || target != "02:00:00:00:00:01" {
			t.Fatal("unexpected request")
		}
		return json.RawMessage(`{"code":200,"data":{"192.0.2.1":{"name":"SECRET"}}}`), nil
	})
	mux := http.NewServeMux()
	(&api.Server{FWApp: svc}).Routes(mux)
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/v1/fw-app/devices/02:00:00:00:00:01/remote-neighbors", 200},
		{"/v1/fw-app/devices/bad/remote-neighbors", 400},
		{"/v1/fw-app/devices/02:00:00:00:00:01/remote-neighbors?x=1", 400},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("invalid request reached source")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/v1/fw-app/devices/02:00:00:00:00:01/remote-neighbors", nil))
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	(&auth.Middleware{}).Handler(mux).ServeHTTP(w, httptest.NewRequest("GET", "/v1/fw-app/devices/02:00:00:00:00:01/remote-neighbors", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
