package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"testing"

	"fireproxy/server/internal/dnsauthority"
	"golang.org/x/net/dns/dnsmessage"
)

type fakeAuthorityResolver struct {
	lookups int
	onQuery func()
}

func (f *fakeAuthorityResolver) LookupNS(_ context.Context, n string) ([]*net.NS, error) {
	f.lookups++
	if n != "synthetic.example.test." {
		panic("arbitrary name lookup")
	}
	return []*net.NS{{Host: "ns.example.test."}}, nil
}
func (f *fakeAuthorityResolver) LookupIP(_ context.Context, network, n string) ([]net.IP, error) {
	if network != "ip" || n != "ns.example.test." {
		panic("arbitrary NS endpoint")
	}
	return []net.IP{net.ParseIP("192.0.2.53")}, nil
}
func (f *fakeAuthorityResolver) Exchange(_ context.Context, _ netip.Addr, n string, typ dnsmessage.Type) (dnsmessage.Message, error) {
	if f.onQuery != nil {
		f.onQuery()
	}
	name, _ := dnsmessage.NewName(n)
	return dnsmessage.Message{Header: dnsmessage.Header{Response: true, Authoritative: true}, Questions: []dnsmessage.Question{{Name: name, Type: typ, Class: dnsmessage.ClassINET}}}, nil
}

func TestDDNSAuthorityFreshIdentityFakeOnlyAndNoRouterOperation(t *testing.T) {
	svc := ddnsDNSService(t)
	fake := &fakeAuthorityResolver{}
	svc.SetDDNSAuthorityResolver(fake)
	view, err := svc.GetDDNSAuthority(context.Background())
	if err != nil || fake.lookups != 1 || view.Hostname != "synthetic.example.test" || len(view.Authorities) != 1 || view.DNSSECValidated || view.Authorities[0].A.Status != "unverified_empty" {
		t.Fatalf("view %+v %v", view, err)
	}
}
func TestDDNSAuthorityDiscardsChangedHostnameOrPairing(t *testing.T) {
	for _, pair := range []bool{false, true} {
		svc := ddnsDNSService(t)
		reads := 0
		svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
			reads++
			name := "synthetic.example.test"
			if reads > 1 && !pair {
				name = "changed.example.test"
			}
			return json.RawMessage(`{"ddns":"` + name + `"}`), nil
		})
		fake := &fakeAuthorityResolver{onQuery: func() {
			if pair {
				svc.mu.Lock()
				svc.pairGeneration++
				svc.mu.Unlock()
			}
		}}
		svc.SetDDNSAuthorityResolver(fake)
		view, err := svc.GetDDNSAuthority(context.Background())
		want := ErrDDNSDNSObservationChanged
		if pair {
			want = ErrNotPaired
		}
		if !errors.Is(err, want) || view.Hostname != "" || len(view.Authorities) != 0 {
			t.Fatalf("old identity escaped %+v %v", view, err)
		}
	}
}
func TestDDNSAuthorityMissingIdentityNeverStartsDiscovery(t *testing.T) {
	svc := ddnsDNSService(t)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(`{}`), nil })
	fake := &fakeAuthorityResolver{}
	svc.SetDDNSAuthorityResolver(fake)
	if _, err := svc.GetDDNSAuthority(context.Background()); err == nil || fake.lookups != 0 {
		t.Fatal("unreported hostname queried")
	}
	// Keep the concrete production resolver contract compiled without invoking it.
	var _ dnsauthority.Resolver = dnsauthority.SystemResolver{}
}
