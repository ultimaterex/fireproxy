# Retained event snapshots

The agent can atomically capture all selected members currently retained in its fixed system/activity Redis feeds. This closes the upstream GET's limit/error ambiguity for that retained selection. It does not reconstruct expired/deleted events, failed producer writes, suppressed unchanged state observations or source-deduplicated occurrences.

Source ownership is the authenticated **agent connection and its local Redis store**. Connection generation binds requests and cached captures. This does not independently establish that the agent host matches a separately paired LAN controller.

## Source contract

Installed Firewalla release_6_0 source revision `23b41a30bf4ae1d7ef08be01e47cc0238a9176a5` confirms:

- `event/EventApi.js`: `event:log` is a sorted set with millisecond scores and JSON members. The ordinary GET wrapper catches read errors and returns an empty array.
- `event/EventRequestHandler.js`: state changes and initial errors are emitted selectively; not every state observation becomes an event.
- `sensor/ActionPlugin.js`: `action:history` uses second scores. Source-hidden actions have a truthy `action.autoTriggered` or exact `appInfo.operator.id == "bg_job"`; some background writes are skipped before persistence.

The clean research mirror at `1ff5fe524dfc1a8eadf73e078940ab27ad064768` separately establishes configurable time/count cleanup. Its default periods are not runtime retention promises. Captures report observed source boundaries instead.

## Acquisition and bounds

Capability `event_snapshot_v1` advertises a typed `events.read`/`events.result` request. Query fields are `source` (`system`/`activity`), `scope` (`retained`/`window`) and optional millisecond `begin`/`end`. Retained scope requires no bounds; window scope permits at most31days. Callers cannot supply Redis keys, commands or enrichment paths.

A fixed read-only Lua script selects only `event:log` or `action:history`. Existence, cardinality, selected count, oldest/newest score and selected members are read in one atomic invocation. The count cap is checked before ranges; chunks of at most128 members remain inside that invocation, so timestamp ties cannot be skipped by a live exclusive cursor. [Redis documents atomic script execution](https://redis.io/docs/latest/develop/programmability/eval-intro/).

Bounds are10000 selected members,64KiB per member and8MiB combined raw member bytes. Redis-side length guards run before returning payloads. Redis still accesses data internally; this is a client/network payload bound, not a zero-allocation or zero-runtime-cost guarantee. Missing source, read failure, overflow, malformed JSON, inconsistent membership and invalid source metadata fail explicitly without partial-success substitution.

Activity visibility rules run after the full acquisition; `raw_count`, `excluded_hidden` and visible record counts remain separate. Records expose hashed identity, index time normalized to seconds, separate optional payload time, bounded category/type/object/actor and explicit numeric/outcome fields. Raw policy values, diffs, origin objects, credentials and arbitrary fields are excluded. Different members at the same score retain distinct identities.

The snapshot JSON budget leaves4096bytes of envelope headroom within the shared16MiB websocket limit. Replies are correlated with the request and exact originating connection; old callbacks cannot publish on a replacement connection.

## Frozen cache/API

The server validates again, deep-copies the snapshot and provides fixed filtered summaries, paging and detail. Cache bounds are4 sessions/32MiB with a10minute idle lease. HMAC cursors bind capture/filter/page size/offset. Returned objects cannot mutate the cache; agent connection changes invalidate captures.

Event and flow cache responses also report `expires_in_ms`, sampled against the server cache clock. The UI anchors that remaining duration to its monotonic request start, conservatively counting the whole request transit and processing time against the lease; browser wall-clock skew therefore cannot independently expire a valid view. A response whose conservative deadline has already passed is not displayed. Each displayed result has its own guarded timer, so an older timer cannot clear a newer read. Browser throttling or suspension can delay timer execution, and the sampled deadline is not proof that a snapshot remains available: cache eviction, agent replacement, pairing changes or server restart can invalidate it sooner. Subsequent reads remain authoritative. Older servers omit the duration; the UI explicitly discloses that it cannot determine local expiry and relies on the server to check later reads rather than guessing from browser wall time.

Capture timestamps come from the agent, while cache expiry timestamps come from the server. The reader validates each independently and does not infer ordering between clocks on different hosts.

Authenticated no-store GET routes:

- `/v1/event-snapshots/capabilities`
- `/v1/event-snapshots/capture?source=system&scope=retained`
- `/v1/event-snapshots/capture?source=activity&scope=window&begin=...&end=...`
- `/v1/event-snapshots/{snapshot}/page?q=...&cursor=...&limit=25`
- `/v1/event-snapshots/{snapshot}/all`
- `/v1/event-snapshots/{snapshot}/records/{record}`

Unknown/repeated parameters are rejected. Source errors use bounded reason codes. Capability and cache navigation reads do not acquire new source events. A zero-member window over an existing feed remains distinct from an absent feed.

## UI and verification

Events offers an explicit Frozen agent capture reader alongside returned router responses. Source/window drafts do not relabel prior captures. Frozen search/detail/page navigation preserves context and focus; expiry/generation failures require explicit recapture. The type breakdown shows at most8 types with a remaining count, while summary totals cover the complete matching frozen set. Anonymity unmounts private readers and makes no retained identity request.

Tests cover6001 timestamp ties, source/error/overflow refusal, hidden visibility, unit conversion, typed connection correlation, generation/lease invalidation, immutable cache values, filter/cursor binding, API authentication and strict query schemas. Browser validation intercepts all APIs, denies writes and external requests, and covers5widths, long tokens, paging/detail/focus, malformed/failed captures and anonymity. A separate hermetic Lua5.1-compatible harness executes the exact source scripts against mocked Redis calls; no live Redis or operational getter is used.

Run `go test fireproxy/pkg/... fireproxy/agent/... fireproxy/server/...`, targeted event package race tests, and the UI tests/build/lint. Local validation proves these contracts against synthetic sources; no deployment or production firmware operation is implied.

## Captured identity boundary

Upgraded agents now include an optional reported identifier observation in the
same atomic source acquisition. The server strips raw identity/digest metadata
and returns only `capture_binding`: match, mismatch or unknown against its pairing
identity read before and rechecked after acquisition. Old agents remain unknown.
This is reported equality at capture, not physical attestation, process liveness
or operation ownership. Event-cache page/all/detail reads invalidate when the
controller pairing token changes. See [the identity contract](REPORTED-SOURCE-IDENTITY-CONTRACT.md#atomic-captured-source-comparison).
