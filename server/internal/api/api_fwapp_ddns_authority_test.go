package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
	"golang.org/x/net/dns/dnsmessage"
)

type authorityAPIFake struct {
	calls int
	fail  bool
}

func (f *authorityAPIFake) LookupNS(_ context.Context, host string) ([]*net.NS, error) {
	f.calls++
	if host != "synthetic.example.test." {
		panic("arbitrary hostname")
	}
	return []*net.NS{{Host: "ns.example.test."}}, nil
}
func (f *authorityAPIFake) LookupIP(context.Context, string, string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("192.0.2.53")}, nil
}
func (f *authorityAPIFake) Exchange(_ context.Context, ip netip.Addr, host string, typ dnsmessage.Type) (dnsmessage.Message, error) {
	if ip.String() != "192.0.2.53" || host != "synthetic.example.test." {
		panic("wrong exact target")
	}
	if f.fail {
		return dnsmessage.Message{}, errors.New("SECRET")
	}
	name := dnsmessage.MustNewName(host)
	m := dnsmessage.Message{Header: dnsmessage.Header{Response: true, Authoritative: true}, Questions: []dnsmessage.Question{{Name: name, Type: typ, Class: dnsmessage.ClassINET}}}
	if typ == dnsmessage.TypeA {
		m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: name, Type: typ, Class: dnsmessage.ClassINET, TTL: 60}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}}}
	}
	return m, nil
}

func TestDDNSAuthorityAPIConfiguredNameOnlyAndSanitizedFailures(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"ddns":"synthetic.example.test"}`), nil
	})
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("router operation attempted")
		return nil, nil
	})
	fake := &authorityAPIFake{}
	svc.SetDDNSAuthorityResolver(fake)
	_, mux, _ := fwAppHistServer(t, svc, nil)
	const path = "/v1/fw-app/ddns/authoritative-observation"
	for _, bad := range []string{path + "?hostname=arbitrary.example.test", path + "?raw=1"} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, bad, nil))
		if rr.Code != 400 || fake.calls != 0 {
			t.Fatal("arbitrary observation accepted")
		}
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || fake.calls != 1 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), `"ttl":60`) || !strings.Contains(rr.Body.String(), `"dnssec_validated":false`) {
		t.Fatalf("observation%d %s", rr.Code, rr.Body.String())
	}
	fake.fail = true
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 200 || strings.Contains(rr.Body.String(), "SECRET") || !strings.Contains(rr.Body.String(), `"status":"failed"`) {
		t.Fatal("raw failure or fake records")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))
	if rr.Code != 405 || fake.calls != 2 {
		t.Fatal("write route exposed")
	}
	reads := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		reads++
		host := "synthetic.example.test"
		if reads > 1 {
			host = "changed.example.test"
		}
		return json.RawMessage(`{"ddns":"` + host + `"}`), nil
	})
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	if rr.Code != 409 || strings.Contains(rr.Body.String(), "synthetic") {
		t.Fatalf("changed identity escaped%d %s", rr.Code, rr.Body.String())
	}
}
