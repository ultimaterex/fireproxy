package api

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFlowEndpointValidationAndAllowlist(t *testing.T) {
	vault := &fwapp.CredentialVault{Store: fwapp.NewMemStore(), Key: []byte(strings.Repeat("s", 32))}
	if err := vault.Save(fwapp.Creds{Gid: "synthetic", Eid: "synthetic", BoxIP: "127.0.0.1", SymKey: strings.Repeat("s", 32)}); err != nil {
		t.Fatal(err)
	}
	svc := fwapp.NewServiceWithVault(vault, nil)
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		return json.RawMessage(`{"code":200,"data":{"flows":[{"ts":1700000000,"ltype":"flow","upload":0,"download":25,"privateKey":"SECRET"}]}}`), nil
	})
	server := &Server{FWApp: svc}
	for _, test := range []struct {
		query  string
		status int
	}{
		{"scope=network&outcome=all&begin=1699999999000&end=1700000001000", 200},
		{"scope=cmd&outcome=all&begin=1699999999000&end=1700000001000", 400},
		{"scope=local&outcome=all&device=not-a-mac&begin=1699999999000&end=1700000001000", 400},
		{"scope=network&outcome=all&begin=1&end=9999999999999", 400},
	} {
		rr := httptest.NewRecorder()
		server.getFWAppFlows(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/flows?"+test.query, nil))
		if rr.Code != test.status || rr.Header().Get("Cache-Control") != "no-store" || strings.Contains(rr.Body.String(), "SECRET") {
			t.Fatalf("response %d %s", rr.Code, rr.Body.String())
		}
	}
}
