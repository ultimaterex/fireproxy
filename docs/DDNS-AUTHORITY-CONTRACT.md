# Authoritative DNS observation contract

This read-only observation queries only the fresh DDNS hostname reported by the
paired router. It does not request an update. The service reads that identity
before and after observation and discards results if the hostname or pairing
generation changed. The HTTP endpoint accepts no query parameters.

Nameserver discovery uses the server's system resolver, walking at most eight
label suffixes. At most four distinct discovered nameservers are queried, using
one disclosed endpoint each. A conservative outbound policy excludes private,
loopback, link-local, shared-address, benchmark, documentation, reserved and
protocol/transition special-purpose endpoints. IPv4-mapped addresses are checked
as IPv4; IPv6 is restricted to ordinary global-unicast allocation outside the
withheld special-purpose prefixes. Some globally reachable special-purpose
allocations are deliberately withheld, so this need not query every usable
nameserver. An eligible endpoint is not a guarantee of Internet reachability. Each address-family query uses TCP port 53 with recursion disabled,
a two-second deadline and a fifteen-second overall observation budget.

The wire transport verifies the random transaction ID. The parser requires a
matching question, IN class, response opcode, a non-truncated reply and the AA
flag before accepting publication evidence. A/AAAA records must belong to the
queried owner. Duplicate addresses retain the smallest observed TTL; records
beyond sixteen per family are explicitly counted. Aliases are displayed
separately, without following their targets. Negative evidence requires an
enclosing SOA for the discovered zone. Empty replies, referrals, timeouts,
server failures and malformed responses never become a known empty record set.

The AA flag is an unauthenticated protocol assertion. DNSSEC is explicitly not
validated. Discovery can depend on local resolver configuration and caching.
This is a bounded sample of authority endpoints, not global propagation,
reachability, intended WAN selection or ownership of a DDNS update. Those
requirements remain open.

The UI performs no query on opening. An explicit action is single-flight, aborts
on unmount and retains only a clearly labelled previous observation on failure.
Anonymous mode removes the reader. Contradictory discovery metadata, impossible
family/status combinations, invalid addresses, missing endpoints and forged
DNSSEC assertions fail validation.

## Verification

Engine tests use fake resolvers and a net.Pipe DNS peer, including wrong IDs,
exact-owner filtering, aliases, TTL deduplication, special-purpose endpoint refusal (including mapped addresses and mixed safe/unsafe candidates) and
negative responses. Service and API tests cover fresh identity, pairing changes,
strict query handling, method restrictions and sanitized errors. No real DNS
lookup is needed by these tests.

The intercepted browser harness passed 36 checks across widths 320, 390, 502,
768 and 1280, including partial failures, malformed replies, retained results,
anonymity and zero attempted writes. Production TypeScript/Vite build passed.
Harness and evidence are in the external epic review directory.

## Primary protocol sources

- [RFC 1035](https://www.rfc-editor.org/rfc/rfc1035.html): AA, questions,
  resource owners and TCP framing.
- [RFC 2308](https://www.rfc-editor.org/rfc/rfc2308.html): negative answers
  and SOA evidence.
- [Go dnsmessage](https://pkg.go.dev/golang.org/x/net/dns/dnsmessage): wire
  parser and builder.

The x/net dependency is direct because this package imports dnsmessage. Its
v0.43.0 module requires Go 1.23, compatible with this repository's Go 1.24.

- [IANA IPv4 special-purpose registry](https://www.iana.org/assignments/iana-ipv4-special-registry/)
  and [IANA IPv6 special-purpose registry](https://www.iana.org/assignments/iana-ipv6-special-registry/):
  conservative dial exclusions, inspected 2026-10-27. Go's global-unicast test
  alone includes shared, benchmark and documentation networks.
