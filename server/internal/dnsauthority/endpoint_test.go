package dnsauthority

import (
	"context"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"net/netip"
	"testing"
)

func TestAuthorityEndpointPolicy(t *testing.T) {
	for _, raw := range []string{"0.1.2.3", "10.0.0.1", "100.64.0.1", "100.127.255.254", "127.0.0.1", "169.254.1.1", "172.16.0.1", "192.0.0.8", "192.0.2.53", "192.88.99.2", "192.168.0.1", "198.18.0.1", "198.19.255.254", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "::", "::1", "::ffff:100.64.1.1", "64:ff9b::a00:1", "64:ff9b:1::1", "100::1", "100:0:0:1::1", "2001::1", "2001:2::1", "2001:db8::1", "2002:a00:1::1", "3fff::1", "5f00::1", "fc00::1", "fe80::1", "fec0::1", "ff00::1", "2606:4700:4700::1111%invalid"} {
		t.Run(raw, func(t *testing.T) {
			if publicAuthorityEndpoint(netip.MustParseAddr(raw)) {
				t.Fatal("non-public endpoint accepted")
			}
		})
	}
	for _, raw := range []string{"1.1.1.1", "8.8.8.8", "100.63.255.254", "100.128.0.1", "198.17.255.254", "198.20.0.1", "::ffff:8.8.8.8", "2606:4700:4700::1111", "2001:4860:4860::8888"} {
		if !publicAuthorityEndpoint(netip.MustParseAddr(raw)) {
			t.Fatal("public endpoint rejected", raw)
		}
	}
	if publicAuthorityEndpoint(netip.Addr{}) {
		t.Fatal("invalid accepted")
	}
}

type endpointResolver struct {
	ips     []net.IP
	queries int
	last    netip.Addr
}

func (f *endpointResolver) LookupNS(context.Context, string) ([]*net.NS, error) {
	return []*net.NS{{Host: "ns.example.test."}}, nil
}
func (f *endpointResolver) LookupIP(context.Context, string, string) ([]net.IP, error) {
	return f.ips, nil
}
func (f *endpointResolver) Exchange(_ context.Context, a netip.Addr, _ string, typ dnsmessage.Type) (dnsmessage.Message, error) {
	f.queries++
	f.last = a
	return reply(typ), nil
}
func TestSpecialAuthorityAddressesNeverReachExchange(t *testing.T) {
	for _, raw := range []string{"100.64.1.2", "198.18.0.53", "192.0.2.53", "2001:db8::53", "64:ff9b::7f00:1"} {
		f := &endpointResolver{ips: []net.IP{net.ParseIP(raw)}}
		out, e := Observe(context.Background(), "router.example.test", f)
		if e != nil || f.queries != 0 || len(out.Authorities) != 1 || out.Authorities[0].Endpoint != "" || out.Authorities[0].A.Status != "no_public_endpoint" {
			t.Fatal(raw, out, e, f.queries)
		}
	}
	f := &endpointResolver{ips: []net.IP{net.ParseIP("100.64.1.2"), net.ParseIP("198.18.0.53"), net.ParseIP("8.8.8.8")}}
	_, e := Observe(context.Background(), "router.example.test", f)
	if e != nil || f.queries != 2 || f.last.String() != "8.8.8.8" {
		t.Fatal("safe fallback endpoint not selected", e, f)
	}
}
