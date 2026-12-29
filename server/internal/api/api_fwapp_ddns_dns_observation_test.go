package api_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
)

func TestDDNSDNSObservationAPIOnlyReportedNameAndNoStore(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"ddns":"synthetic.example.test"}`), nil
	})
	calls := 0
	svc.SetDDNSLookupIP(func(_ context.Context, network, hostname string) ([]net.IP, error) {
		calls++
		if hostname != "synthetic.example.test." {
			t.Fatal("wrong hostname")
		}
		if network == "ip4" {
			return []net.IP{net.ParseIP("192.0.2.1")}, nil
		}
		return nil, &net.DNSError{Err: "SECRET", Name: "SECRET", Server: "SECRET", IsNotFound: true}
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	const path = "/v1/fw-app/ddns/dns-observation"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path+"?hostname=arbitrary.example.test", nil))
	if rr.Code != 400 || calls != 0 {
		t.Fatal("arbitrary hostname accepted")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || calls != 2 || rr.Header().Get("Cache-Control") != "no-store" || strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), "server_resolver_answer_observation") {
		t.Fatalf("observation %d %s", rr.Code, rr.Body.String())
	}
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) { return json.RawMessage(`{}`), nil })
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 502 || calls != 2 {
		t.Fatal("missing hostname looked up")
	}
}
