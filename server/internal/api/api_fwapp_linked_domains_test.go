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

func TestLinkedDomainsHTTPReadOnlyAuthenticated(t *testing.T) {
	svc := mspAPIService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != fwapp.MTypeGet || data["item"] != "linkedDomains" || target != "0.0.0.0" {
			t.Fatal("wrong command")
		}
		return json.RawMessage(`{"code":200,"data":{"domains":["example.test"],"secret":"SECRET"}}`), nil
	})
	mux := http.NewServeMux()
	(&api.Server{FWApp: svc}).Routes(mux)
	for _, tc := range []struct {
		path   string
		status int
	}{{"/v1/fw-app/protection/linked-domains?ip=192.0.2.1", 200}, {"/v1/fw-app/protection/linked-domains?ip=domain.test", 400}, {"/v1/fw-app/protection/linked-domains?ip=192.0.2.1&x=1", 400}, {"/v1/fw-app/protection/linked-domains?ip=192.0.2.1&ip=192.0.2.2", 400}} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("invalid request reached source")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/v1/fw-app/protection/linked-domains", nil))
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	(&auth.Middleware{}).Handler(mux).ServeHTTP(w, httptest.NewRequest("GET", "/v1/fw-app/protection/linked-domains?ip=192.0.2.1", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
