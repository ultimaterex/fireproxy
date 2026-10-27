// Package dnsauthority observes authoritative DNS responses. It does not update
// DNS, validate DNSSEC, follow aliases, or establish DDNS operation ownership.
package dnsauthority

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const MaxAuthorities = 4
const MaxRecords = 16

type Resolver interface {
	LookupNS(context.Context, string) ([]*net.NS, error)
	LookupIP(context.Context, string, string) ([]net.IP, error)
	Exchange(context.Context, netip.Addr, string, dnsmessage.Type) (dnsmessage.Message, error)
}
type Record struct {
	Address string `json:"address"`
	TTL     uint32 `json:"ttl"`
}
type Family struct {
	Status        string   `json:"status"`
	Authoritative bool     `json:"authoritative"`
	Records       []Record `json:"records"`
	Alias         string   `json:"alias,omitempty"`
	Omitted       int      `json:"omitted"`
	ObservedAt    string   `json:"observed_at"`
}
type Authority struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint,omitempty"`
	A        Family `json:"a"`
	AAAA     Family `json:"aaaa"`
}
type View struct {
	Hostname           string      `json:"hostname"`
	Zone               string      `json:"zone,omitempty"`
	Discovery          string      `json:"discovery"`
	Authorities        []Authority `json:"authorities"`
	AuthoritiesOmitted int         `json:"authorities_omitted"`
	DNSSECValidated    bool        `json:"dnssec_validated"`
	ReadAt             string      `json:"read_at"`
}

func validName(s string) bool {
	s = strings.TrimSuffix(s, ".")
	if s == "" || len(s) > 253 {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if len(part) < 1 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
func canonical(s string) string    { return strings.ToLower(strings.TrimSuffix(s, ".")) }
func under(name, zone string) bool { return name == zone || strings.HasSuffix(name, "."+zone) }
func blank(status string) Family {
	return Family{Status: status, Records: []Record{}, ObservedAt: time.Now().UTC().Format(time.RFC3339Nano)}
}
func timeoutStatus(err error) string {
	var e net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &e) && e.Timeout() {
		return "timeout"
	}
	return "failed"
}

// Parse requires a matched question and an authoritative response. AA is not a
// cryptographic assertion. Address owners must equal QNAME: out-of-zone CNAME
// targets never inherit the alias owner's authority bit.
func Parse(m dnsmessage.Message, hostname, zone string, typ dnsmessage.Type) Family {
	out := blank("invalid")
	if !m.Response || m.OpCode != 0 || m.Truncated || len(m.Questions) != 1 {
		return out
	}
	q := m.Questions[0]
	if canonical(q.Name.String()) != canonical(hostname) || q.Type != typ || q.Class != dnsmessage.ClassINET {
		return out
	}
	if !m.Authoritative {
		out.Status = "non_authoritative"
		return out
	}
	out.Authoritative = true
	if m.RCode != dnsmessage.RCodeSuccess && m.RCode != dnsmessage.RCodeNameError {
		out.Status = "server_error"
		return out
	}
	seen := map[string]uint32{}
	alias := ""
	for _, rr := range m.Answers {
		if canonical(rr.Header.Name.String()) != canonical(hostname) || rr.Header.Class != dnsmessage.ClassINET {
			continue
		}
		switch body := rr.Body.(type) {
		case *dnsmessage.CNAMEResource:
			value := canonical(body.CNAME.String())
			if !validName(value) || alias != "" && alias != value {
				return blank("invalid")
			}
			alias = value
		case *dnsmessage.AResource:
			if typ == dnsmessage.TypeA {
				ip := netip.AddrFrom4(body.A).String()
				if ttl, ok := seen[ip]; !ok || rr.Header.TTL < ttl {
					seen[ip] = rr.Header.TTL
				}
			}
		case *dnsmessage.AAAAResource:
			if typ == dnsmessage.TypeAAAA {
				ip := netip.AddrFrom16(body.AAAA).String()
				if ttl, ok := seen[ip]; !ok || rr.Header.TTL < ttl {
					seen[ip] = rr.Header.TTL
				}
			}
		}
	}
	if alias != "" {
		if len(seen) > 0 {
			return blank("invalid")
		}
		out.Status = "alias"
		out.Alias = alias
		return out
	}
	if len(seen) > 0 {
		if m.RCode != dnsmessage.RCodeSuccess {
			return blank("invalid")
		}
		out.Status = "records"
		ips := []string{}
		for ip := range seen {
			ips = append(ips, ip)
		}
		sort.Strings(ips)
		for i, ip := range ips {
			if i >= MaxRecords {
				out.Omitted++
				continue
			}
			out.Records = append(out.Records, Record{Address: ip, TTL: seen[ip]})
		}
		return out
	}
	// Require an enclosing SOA for negative publication evidence. An empty reply
	// or referral must not be interpreted as an authoritative absence proof.
	for _, rr := range m.Authorities {
		if _, ok := rr.Body.(*dnsmessage.SOAResource); ok && rr.Header.Class == dnsmessage.ClassINET {
			owner := canonical(rr.Header.Name.String())
			if owner == canonical(zone) && under(canonical(hostname), owner) {
				if m.RCode == dnsmessage.RCodeNameError {
					out.Status = "name_error"
				} else {
					out.Status = "no_data"
				}
				return out
			}
		}
	}
	out.Status = "unverified_empty"
	return out
}

func Observe(ctx context.Context, hostname string, r Resolver) (View, error) {
	out := View{Hostname: canonical(hostname), Discovery: "failed", Authorities: []Authority{}}
	if r == nil || !validName(hostname) || !strings.Contains(out.Hostname, ".") || net.ParseIP(out.Hostname) != nil {
		return out, errors.New("invalid authoritative observation")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	zone := out.Hostname
	var names []*net.NS
	for depth := 0; depth < 8 && strings.Contains(zone, "."); depth++ {
		lookupCtx, done := context.WithTimeout(ctx, 2*time.Second)
		found, err := r.LookupNS(lookupCtx, zone+".")
		done()
		if err == nil && len(found) > 0 {
			names = found
			break
		}
		if err != nil {
			var de *net.DNSError
			if !errors.As(err, &de) || !de.IsNotFound {
				out.Discovery = timeoutStatus(err)
				out.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
				return out, nil
			}
		}
		zone = strings.SplitN(zone, ".", 2)[1]
	}
	if len(names) == 0 {
		out.Discovery = "not_found"
		out.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
		return out, nil
	}
	unique := map[string]bool{}
	for _, ns := range names {
		if ns != nil && validName(ns.Host) {
			unique[canonical(ns.Host)] = true
		}
	}
	hosts := []string{}
	for name := range unique {
		hosts = append(hosts, name)
	}
	sort.Strings(hosts)
	if len(hosts) == 0 {
		out.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
		return out, nil
	}
	out.Zone = zone
	out.Discovery = "system_resolver_ns_records"
	if len(hosts) > MaxAuthorities {
		out.AuthoritiesOmitted = len(hosts) - MaxAuthorities
		hosts = hosts[:MaxAuthorities]
	}
	for _, host := range hosts {
		row := Authority{Name: host, A: blank("failed"), AAAA: blank("failed")}
		lookupCtx, done := context.WithTimeout(ctx, 2*time.Second)
		ips, err := r.LookupIP(lookupCtx, "ip", host+".")
		done()
		if err != nil {
			row.A = blank(timeoutStatus(err))
			row.AAAA = row.A
			out.Authorities = append(out.Authorities, row)
			continue
		}
		addresses := []netip.Addr{}
		seen := map[netip.Addr]bool{}
		for _, ip := range ips {
			addr, ok := netip.AddrFromSlice(ip)
			addr = addr.Unmap()
			if ok && addr.IsGlobalUnicast() && !addr.IsPrivate() && !addr.IsLoopback() && !addr.IsLinkLocalUnicast() && !seen[addr] {
				seen[addr] = true
				addresses = append(addresses, addr)
			}
		}
		sort.Slice(addresses, func(i, j int) bool { return addresses[i].Compare(addresses[j]) < 0 })
		if len(addresses) == 0 {
			row.A = blank("no_public_endpoint")
			row.AAAA = row.A
			out.Authorities = append(out.Authorities, row)
			continue
		}
		// One explicitly disclosed endpoint per discovered NS. This is an observation
		// sample, never proof that every authoritative instance or resolver agrees.
		endpoint := addresses[0]
		row.Endpoint = endpoint.String()
		for _, typ := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
			queryCtx, done := context.WithTimeout(ctx, 2*time.Second)
			reply, err := r.Exchange(queryCtx, endpoint, out.Hostname+".", typ)
			done()
			family := blank("failed")
			if err != nil {
				family.Status = timeoutStatus(err)
			} else {
				family = Parse(reply, out.Hostname, zone, typ)
			}
			if typ == dnsmessage.TypeA {
				row.A = family
			} else {
				row.AAAA = family
			}
		}
		out.Authorities = append(out.Authorities, row)
	}
	out.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
	return out, nil
}
