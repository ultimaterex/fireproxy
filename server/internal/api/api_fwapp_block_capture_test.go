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

func TestBlockCaptureHTTPReadOnlyAuthenticated(t *testing.T) {
	svc := mspAPIService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != fwapp.MTypeGet || data["item"] != "blockStats" || target != "0.0.0.0" {
			t.Fatal("wrong command")
		}
		return json.RawMessage(`{"code":200,"data":{"blockStats":[],"secret":"SECRET"}}`), nil
	})
	mux := http.NewServeMux()
	(&api.Server{FWApp: svc}).Routes(mux)
	for _, tc := range []struct {
		path   string
		status int
	}{{"/v1/fw-app/protection/block-capture", 200}, {"/v1/fw-app/protection/block-capture?begin=0", 400}} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("invalid query reached source")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/v1/fw-app/protection/block-capture", nil))
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	(&auth.Middleware{}).Handler(mux).ServeHTTP(w, httptest.NewRequest("GET", "/v1/fw-app/protection/block-capture", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
