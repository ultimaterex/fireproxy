# Reported source identity observation

The private explicit GET `/v1/agent/source-identity` compares the agent source's reported group identifier with the currently paired LAN controller identifier. It returns only match, mismatch, or unknown, a controlled reason, observation time, and connection/pairing generations. It exposes neither identifier nor their digest.

Installed source inspected using source-file access only: Firewalla revision `23b41a30bf4ae1d7ef08be01e47cc0238a9176a5`, `net2/EncipherTool.js` getGID reads `HGET sys:ept gid`. External evidence: `installed-source-identity-source.txt` in the epic review directory. The local research mirror independently corroborates this contract but is not substituted for installed evidence.

The agent reads exactly this fixed key and field in one read-only Lua invocation. HEXISTS distinguishes absence from an empty value; HSTRLEN precedes HGET, refusing values over 256 bytes before their payload is transferred. Adjacent credentials in sys:ept are never fetched. Empty/non-UTF8 values remain invalid observations. Identifier bytes are opaque: no case folding, whitespace trimming, UUID inference, or other canonicalization. A domain-separated SHA-256 digest travels only over the authenticated agent channel. The server compares privately against the protected vault value.

A separate capability is required. Requests use fresh correlation IDs and connection generations, serialize concurrent identity reads, and have bounded deadlines. Late responses, replacement connections, pairing changes, malformed source values and unavailable sources produce unknown or a controlled failure. Comparison rechecks both pairing generation and current vault identifier after acquisition; generation changes cannot turn stale data into match. HTTP responses disable caching and reject query parameters.

This is reported equality at the observation time, not hardware attestation, proof that the agent host is the paired physical controller, scan ownership, or binding to earlier event/scan captures. A later comparison does not retroactively certify a previous capture. The UI requires an explicit click, clears old results for a new request, refuses malformed success responses, and unmounts in anonymity mode.

Validation uses only fake RESP servers, local WebSocket transports, and a hermetic Lua interpreter with mocked redis.call. The exact production Lua script passes missing, empty, opaque bytes, 256-byte boundary and 257-byte prefetch refusal scenarios; no Redis service is used. Client/hub regression tests cover capability, deadlines, cancellation, serialization, correlation, late responses and connection replacement. The intercepted browser passes 17 checks including mismatch/unknown, forged reason and zero-generation success refusal, singleflight, five widths, anonymity and no writes/external requests. Production UI build passes. No actual Redis reads, router commands or live identity comparison were performed.

## Atomic captured-source comparison

Upgraded event and stored-task readers acquire the bounded `sys:ept`/`gid`
metadata in the same read-only Lua invocation as their dataset. Optional protocol
`source_identity` metadata has the same capture timestamp as its parent. Separate
EventSourceIdentityV1/ScanSourceIdentityV1 capabilities require metadata presence;
legacy agents remain supported with explicitly unknown captured-source identity.
Unadvertised metadata is ignored, never trusted as a match.

Before dispatching the capture, the server reads its protected pairing identity
and generation into a server-only token. It rechecks generation and current vault
identity after acquisition, compares opaque identity digests privately, and emits
only sanitized `capture_binding` state/reason/time/generations. Raw agent identity
metadata and digests are stripped before HTTP or cache serialization. Reported
match or mismatch is specific to this atomic capture and agent generation; zero
or changed generations cannot produce a match. Missing/invalid/overflow identity
is unknown without converting the underlying dataset into known empty data.

Frozen event paging/filter/summary/detail preserve that comparison. Every cached
read checks the original controller token; pairing, unpairing or vault identity
changes invalidate page/all/detail access and require explicit recapture. A scan
observation describes identity at capture, not a continuously monitored claim.
Anonymous mode unmounts both private capture readers. This reported equality is
not hardware attestation, process liveness, operation ownership or proof of global
scan cancellation. A separate later identity observation still cannot certify an
earlier capture.

Fake service/API/cache regressions cover equal/different identities, legacy and
malformed metadata, generation and pairing changes, Page/All/Detail invalidation,
private digest exclusion and safe comparison-generation binding. Intercepted
browser runs cover scan30 and event34 scenarios including source status,
page/detail/filter context, invalidation, five widths and anonymity; all unknown
writes are denied and external requests blocked. No live source read was used.
