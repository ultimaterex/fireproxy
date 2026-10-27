package dnsauthority

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func name(s string) dnsmessage.Name { return dnsmessage.MustNewName(s + ".") }
func reply(typ dnsmessage.Type) dnsmessage.Message {
	return dnsmessage.Message{Header: dnsmessage.Header{Response: true, Authoritative: true}, Questions: []dnsmessage.Question{{Name: name("router.example.test"), Class: dnsmessage.ClassINET, Type: typ}}}
}
func addr(owner string, ttl uint32) dnsmessage.Resource {
	return dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: name(owner), Class: dnsmessage.ClassINET, Type: dnsmessage.TypeA, TTL: ttl}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}}
}
func soa() dnsmessage.Resource {
	return dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: name("example.test"), Class: dnsmessage.ClassINET, Type: dnsmessage.TypeSOA}, Body: &dnsmessage.SOAResource{NS: name("ns.example.test"), MBox: name("hostmaster.example.test")}}
}

func TestExactOwnerAuthorityAndTTLNotRecursiveOrAliasTargets(t *testing.T) {
	m := reply(dnsmessage.TypeA)
	m.Answers = []dnsmessage.Resource{addr("other.example.test", 99), addr("router.example.test", 60), addr("router.example.test", 30)}
	got := Parse(m, "router.example.test", "example.test", dnsmessage.TypeA)
	if got.Status != "records" || !got.Authoritative || len(got.Records) != 1 || got.Records[0].TTL != 30 {
		t.Fatalf("exact records %+v", got)
	}
	m.Authoritative = false
	if got := Parse(m, "router.example.test", "example.test", dnsmessage.TypeA); got.Status != "non_authoritative" || len(got.Records) != 0 {
		t.Fatal("recursive response treated as authoritative")
	}
	m.Authoritative = true
	m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: name("router.example.test"), Class: dnsmessage.ClassINET, Type: dnsmessage.TypeCNAME}, Body: &dnsmessage.CNAMEResource{CNAME: name("target.other.test")}}, addr("target.other.test", 20)}
	got = Parse(m, "router.example.test", "example.test", dnsmessage.TypeA)
	if got.Status != "alias" || got.Alias != "target.other.test" || len(got.Records) != 0 {
		t.Fatalf("out-of-zone alias target inherited AA %+v", got)
	}
	m.Answers = append(m.Answers, addr("router.example.test", 1))
	if Parse(m, "router.example.test", "example.test", dnsmessage.TypeA).Status != "invalid" {
		t.Fatal("contradictory CNAME+A accepted")
	}
}
func TestNegativeResponseRequiresSOAAndMatchedQuestion(t *testing.T) {
	m := reply(dnsmessage.TypeAAAA)
	if Parse(m, "router.example.test", "example.test", dnsmessage.TypeAAAA).Status != "unverified_empty" {
		t.Fatal("empty became absence proof")
	}
	m.Authorities = []dnsmessage.Resource{soa()}
	if Parse(m, "router.example.test", "example.test", dnsmessage.TypeAAAA).Status != "no_data" {
		t.Fatal("SOA nodata lost")
	}
	m.RCode = dnsmessage.RCodeNameError
	if Parse(m, "router.example.test", "example.test", dnsmessage.TypeAAAA).Status != "name_error" {
		t.Fatal("NXDOMAIN lost")
	}
	m.Questions[0].Name = name("different.example.test")
	if Parse(m, "router.example.test", "example.test", dnsmessage.TypeAAAA).Status != "invalid" {
		t.Fatal("wrong name accepted")
	}
	m = reply(dnsmessage.TypeAAAA)
	m.Truncated = true
	if Parse(m, "router.example.test", "example.test", dnsmessage.TypeAAAA).Status != "invalid" {
		t.Fatal("truncated reply accepted")
	}
}

type fakeResolver struct {
	nsCalls, ipCalls, queries int
	private                   bool
	fail                      bool
}

func (f *fakeResolver) LookupNS(_ context.Context, n string) ([]*net.NS, error) {
	f.nsCalls++
	if n == "router.example.test." {
		return nil, &net.DNSError{IsNotFound: true}
	}
	return []*net.NS{{Host: "ns.example.test."}, {Host: "ns.example.test."}}, nil
}
func (f *fakeResolver) LookupIP(_ context.Context, network, n string) ([]net.IP, error) {
	f.ipCalls++
	if network != "ip" || n != "ns.example.test." {
		panic("unbounded or unrooted endpoint lookup")
	}
	if f.private {
		return []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("192.168.1.1")}, nil
	}
	return []net.IP{net.ParseIP("192.0.2.53")}, nil
}
func (f *fakeResolver) Exchange(_ context.Context, ip netip.Addr, n string, typ dnsmessage.Type) (dnsmessage.Message, error) {
	f.queries++
	if ip.String() != "192.0.2.53" || n != "router.example.test." {
		panic("arbitrary endpoint/query")
	}
	if f.fail {
		return dnsmessage.Message{}, errors.New("SECRET")
	}
	m := reply(typ)
	if typ == dnsmessage.TypeA {
		m.Answers = []dnsmessage.Resource{addr("router.example.test", 60)}
	} else {
		m.Authorities = []dnsmessage.Resource{soa()}
	}
	return m, nil
}
func TestDiscoveryAbsoluteNamesBoundsAndPrivateEndpointRefusal(t *testing.T) {
	f := &fakeResolver{}
	view, err := Observe(context.Background(), "router.example.test", f)
	if err != nil || view.Zone != "example.test" || len(view.Authorities) != 1 || view.DNSSECValidated || f.queries != 2 || view.Authorities[0].A.Status != "records" || view.Authorities[0].AAAA.Status != "no_data" {
		t.Fatalf("observation %+v %v", view, err)
	}
	f = &fakeResolver{private: true}
	view, err = Observe(context.Background(), "router.example.test", f)
	if err != nil || f.queries != 0 || view.Authorities[0].A.Status != "no_public_endpoint" {
		t.Fatal("internal authority endpoint queried")
	}
	f = &fakeResolver{fail: true}
	view, err = Observe(context.Background(), "router.example.test", f)
	if err != nil || view.Authorities[0].A.Status != "failed" {
		t.Fatal("query failure became records")
	}
}
func TestTCPWireIDQuestionAndRecursionDisabledWithoutRealNetwork(t *testing.T) {
	for _, wrongID := range []bool{false, true} {
		transport := SystemResolver{Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != "192.0.2.53:53" {
				t.Fatal("wrong fixed transport")
			}
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				var length [2]byte
				if _, e := io.ReadFull(server, length[:]); e != nil {
					return
				}
				wire := make([]byte, binary.BigEndian.Uint16(length[:]))
				if _, e := io.ReadFull(server, wire); e != nil {
					return
				}
				var query dnsmessage.Message
				if query.Unpack(wire) != nil {
					return
				}
				if query.RecursionDesired || len(query.Questions) != 1 || query.Questions[0].Name.String() != "router.example.test." {
					t.Error("not nonrecursive exact question")
				}
				m := reply(dnsmessage.TypeA)
				m.ID = query.ID
				if wrongID {
					m.ID++
				}
				m.Answers = []dnsmessage.Resource{addr("router.example.test", 60)}
				packed, _ := m.Pack()
				binary.BigEndian.PutUint16(length[:], uint16(len(packed)))
				_, _ = server.Write(length[:])
				_, _ = server.Write(packed)
			}()
			return client, nil
		}}
		m, err := transport.Exchange(context.Background(), netip.MustParseAddr("192.0.2.53"), "router.example.test.", dnsmessage.TypeA)
		if wrongID {
			if err == nil || !strings.Contains(err.Error(), "unmatched") {
				t.Fatal("wrong wireID accepted")
			}
		} else if err != nil || Parse(m, "router.example.test", "example.test", dnsmessage.TypeA).Status != "records" {
			t.Fatalf("wire result %+v %v", m, err)
		}
	}
}
