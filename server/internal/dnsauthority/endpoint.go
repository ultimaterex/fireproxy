package dnsauthority

import "net/netip"

// Conservative outbound DNS policy, based on IANA special-purpose registries
// inspected 2026-10-27. IsGlobalUnicast alone also accepts shared, benchmark and
// documentation networks. Eligibility is not proof of Internet reachability.
// Special-purpose protocol/transition ranges are withheld even when individual
// allocations may be globally reachable; this observer need not query every NS.
var withheldAuthorityPrefixes = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var allocatedIPv6Unicast = netip.MustParsePrefix("2000::/3")

func publicAuthorityEndpoint(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.Zone() != "" || !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
		return false
	}
	if addr.Is6() && !allocatedIPv6Unicast.Contains(addr) {
		return false
	}
	for _, prefix := range withheldAuthorityPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}
