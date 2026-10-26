package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sort"
	"time"
)

var ErrDDNSDNSObservationUnavailable = errors.New("DDNS DNS observation unavailable")
var ErrDDNSDNSObservationChanged = errors.New("reported DDNS hostname changed during DNS observation; request a fresh observation")

const ddnsDNSAddressLimit = 16
const ddnsDNSFamilyTimeout = 3 * time.Second

type DNSLookupFunc func(context.Context, string, string) ([]net.IP, error)

// SetDDNSLookupIP injects the server resolver for hermetic tests. Nil restores
// the standard system resolver; no router DNS update or destination probe occurs.
func (s *Service) SetDDNSLookupIP(fn DNSLookupFunc) { s.mu.Lock(); s.ddnsLookupIP = fn; s.mu.Unlock() }

type DDNSDNSFamilyObservation struct {
	Addresses  []string `json:"addresses"`
	Status     string   `json:"status"`
	ObservedAt string   `json:"observed_at"`
	Omitted    int      `json:"omitted"`
	Invalid    int      `json:"invalid"`
}
type DDNSDNSObservation struct {
	Hostname            string                   `json:"hostname"`
	Resolver            string                   `json:"resolver"`
	Coverage            string                   `json:"coverage"`
	A                   DDNSDNSFamilyObservation `json:"a"`
	AAAA                DDNSDNSFamilyObservation `json:"aaaa"`
	Limitations         []string                 `json:"limitations"`
	ReadAt              string                   `json:"read_at"`
	HostnameReadAt      string                   `json:"hostname_read_at"`
	HostnameRecheckedAt string                   `json:"hostname_rechecked_at"`
}

func (s *Service) readDNSObservationHostname(ctx context.Context) (string, uint64, error) {
	if !s.secretsReady() {
		return "", 0, ErrDDNSDNSObservationUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch, lan := s.fetchInitFn, s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return "", generation, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return "", generation, ErrDDNSDNSObservationUnavailable
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return "", generation, ErrDDNSDNSObservationUnavailable
	}
	ddns := ParseDDNS(data)
	if ddns == nil || ddns.Hostname == "" || net.ParseIP(ddns.Hostname) != nil {
		return "", generation, ErrDDNSDNSObservationUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return "", generation, ErrNotPaired
	}
	return ddns.Hostname, generation, nil
}

func observeDDNSDNSFamily(ctx context.Context, lookup DNSLookupFunc, network, hostname string) DDNSDNSFamilyObservation {
	out := DDNSDNSFamilyObservation{Addresses: []string{}, Status: "failed"}
	familyCtx, cancel := context.WithTimeout(ctx, ddnsDNSFamilyTimeout)
	defer cancel()
	// The final dot makes this the reported absolute name rather than a resolver
	// search-suffix candidate. The displayed hostname stays canonical/unrooted.
	ips, err := lookup(familyCtx, network, hostname+".")
	out.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err != nil {
		var dnsErr *net.DNSError
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			out.Status = "timeout"
		case errors.As(err, &dnsErr) && dnsErr.IsTimeout:
			out.Status = "timeout"
		case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
			out.Status = "no_records_or_name"
		}
		return out
	}
	seen := map[string]bool{}
	for _, ip := range ips {
		if ip == nil || (network == "ip4" && ip.To4() == nil) || (network == "ip6" && (ip.To16() == nil || ip.To4() != nil)) {
			out.Invalid++
			continue
		}
		seen[ip.String()] = true
	}
	for ip := range seen {
		out.Addresses = append(out.Addresses, ip)
	}
	sort.Strings(out.Addresses)
	if len(out.Addresses) > ddnsDNSAddressLimit {
		out.Omitted = len(out.Addresses) - ddnsDNSAddressLimit
		out.Addresses = out.Addresses[:ddnsDNSAddressLimit]
	}
	if len(out.Addresses) > 0 {
		out.Status = "answers"
	} else if out.Invalid == 0 {
		out.Status = "no_records_or_name"
	}
	return out
}

// GetDDNSDNSObservation is an explicit server resolver observation only. It does
// not contact a hostname over HTTP, update DDNS or verify publication/propagation.
func (s *Service) GetDDNSDNSObservation(ctx context.Context) (DDNSDNSObservation, error) {
	out := DDNSDNSObservation{Resolver: "fireproxy_server_system_resolver", Coverage: "server_resolver_answer_observation", Limitations: []string{
		"Answers come from the FireProxy server's system resolver and may reflect local host mappings or cached DNS, not authoritative DNS publication.",
		"This observation does not verify propagation, correlate a DDNS update, or prove that any returned address is currently reachable.",
		"No records reported can mean a missing name or missing records for that family; no TTL or authoritative response metadata is available.",
	}}
	hostname, generation, err := s.readDNSObservationHostname(ctx)
	if err != nil {
		return DDNSDNSObservation{}, err
	}
	out.Hostname = hostname
	out.HostnameReadAt = time.Now().UTC().Format(time.RFC3339Nano)
	s.mu.Lock()
	lookup := s.ddnsLookupIP
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return DDNSDNSObservation{}, ErrNotPaired
	}
	if lookup == nil {
		lookup = net.DefaultResolver.LookupIP
	}
	out.A = observeDDNSDNSFamily(ctx, lookup, "ip4", hostname)
	out.AAAA = observeDDNSDNSFamily(ctx, lookup, "ip6", hostname)
	// A normal fresh init rechecks identity after resolver work. A changed name or
	// credential generation discards all answer data instead of misattributing it.
	after, afterGeneration, err := s.readDNSObservationHostname(ctx)
	if err != nil {
		return DDNSDNSObservation{}, err
	}
	if afterGeneration != generation {
		return DDNSDNSObservation{}, ErrNotPaired
	}
	if after != hostname {
		return DDNSDNSObservation{}, ErrDDNSDNSObservationChanged
	}
	s.mu.Lock()
	changed = generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return DDNSDNSObservation{}, ErrNotPaired
	}
	out.HostnameRecheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	out.ReadAt = out.HostnameRecheckedAt
	return out, nil
}
