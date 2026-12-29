package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
)

// These direct-handler tests avoid requiring route edits owned by the parent.
func TestNetworkSettingsHandlersWithoutService(t *testing.T) {
	s := &Server{}
	for _, handler := range []http.HandlerFunc{s.getFWAppNetworkServices, s.getFWAppDDNS} {
		rr := httptest.NewRecorder()
		handler(rr, httptest.NewRequest(http.MethodGet, "/", nil))
		if rr.Code != http.StatusServiceUnavailable || rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status %d", rr.Code)
		}
	}
}

func TestNetworkSettingsHandlersAllowlist(t *testing.T) {
	vault := &fwapp.CredentialVault{Store: fwapp.NewMemStore(), Key: make([]byte, 32)}
	if err := vault.Save(fwapp.Creds{SymKey: strings.Repeat("s", 32), Eid: "synthetic", Gid: "synthetic", BoxIP: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	svc := fwapp.NewServiceWithVault(vault, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"ddns":"synthetic.example.invalid","ddnsToken":"SECRET","dohConfig":{"selectedServers":["https://TOKEN@private.example/path"],"customizedServers":[{"stamp":"SECRET"}]},"policy":{"ddns":{"wanUUID":"wan-one","wanIP":"SECRET_ADDRESS"},"freeradius_server":{"radius":{"clients":[{"secret":"SECRET"}]}}},"networkProfiles":{"wan-one":{"type":"wan","intf":"eth0"}}}`), nil
	})
	s := &Server{FWApp: svc}
	for _, handler := range []http.HandlerFunc{s.getFWAppNetworkServices, s.getFWAppDDNS} {
		rr := httptest.NewRecorder()
		handler(rr, httptest.NewRequest(http.MethodGet, "/", nil))
		if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status %d", rr.Code)
		}
		if strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), "TOKEN") {
			t.Fatal("handler exposed secret")
		}
		if strings.Contains(rr.Body.String(), "synthetic.example.invalid") && (!strings.Contains(rr.Body.String(), `"wan_binding":{"mode":"wan"`) || !strings.Contains(rr.Body.String(), `"address_override":true`)) {
			t.Fatal("DDNS configured binding missing from passive API")
		}
	}
}

func TestNetworkSettingsHandlersHideSourceErrors(t *testing.T) {
	vault := &fwapp.CredentialVault{Store: fwapp.NewMemStore(), Key: make([]byte, 32)}
	if err := vault.Save(fwapp.Creds{SymKey: strings.Repeat("s", 32), Eid: "synthetic", Gid: "synthetic", BoxIP: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	svc := fwapp.NewServiceWithVault(vault, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) { return nil, errors.New("SECRET") })
	s := &Server{FWApp: svc}
	for _, handler := range []http.HandlerFunc{s.getFWAppNetworkServices, s.getFWAppDDNS} {
		rr := httptest.NewRecorder()
		handler(rr, httptest.NewRequest(http.MethodGet, "/", nil))
		if rr.Code != 502 || strings.Contains(rr.Body.String(), "SECRET") {
			t.Fatal("unsafe source error")
		}
	}
}
