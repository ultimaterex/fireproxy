# Improvement epic implementation matrix

Updated 2026-10-31 on `feat/ui-improvements`. The implementation is local;
verification includes synthetic tests and intercepted browser checks, plus
the explicitly identified user-authorized control reads below. No push,
deployment, live scan, router mutation or operational command was performed.
This supplements the original fifteen-reference design
and review matrices; a permitted fallback is not full MSP feature parity.

Visual review continuation, 2026-10-30: intercepted saved and synthetic data was
used across the primary navigation, Settings, Debug and Legacy screens. Follow-up
fixes include keyboard focus through detail and editor navigation, narrow-screen
wrapping in scan reviews and Legacy tables, and validation of passive scan
detail responses. On local commit `d4e6352`, the UI suite (90 files, 387 tests),
production build and lint passed (existing warnings); full Go workspace tests,
vet and store/loghub/agenthub race tests passed. The intercepted retained-event
clock regression passed 39 checks. This is representative local coverage, not
an exhaustive proof of every data-dependent state or a live production test.
The private review inventory records the specific screens and restrictions.

Follow-up source rechecks on 30 October 2026 confirm distinct active-event and
archive-insertion alarm scores, and retained scan start/completion action
types. The existing event readers withhold raw scan task labels; targeted
synthetic tests cover both readers. These bounded observations do not establish
complete alarm or scan history, operation ownership, review outcomes, or
target-specific cancellation. See `REMAINING-CAPABILITY-CONTRACTS.md`.

| Requirement | Implemented behavior | Acceptance evidence / remaining boundary |
| --- | --- | --- |
| DNS restart observation | New agent snapshots include a separate optional successful FireRouter DNS restart-counter observation; the legacy numeric field remains unchanged for compatibility. The DNS card distinguishes a reported zero from an unknown observation. | Synthetic collection, wire, metrics merge and UI tests cover zero, absent, invalid and failed reads. Older agents and stored history cannot distinguish failure from zero; the counter's period and reset history are unknown, so no restart trend is inferred. The running agent has not been upgraded. |
| ACL-derived snapshot counter | Agent counts only complete ACL log lines within the file size observed at the start of the read, and resets its offset when the file identity changes. | Synthetic tests cover partial lines and an equal-sized replacement. Same-inode truncation followed by regrowth between reads, missed rotated files and collection gaps remain possible; the delta is not a complete block total. |
| Stored non-local peer summaries | Explicit device-scoped read of the installed controller's `neighbors` getter exposes at most 100 validated IP addresses and reported aggregate count, times, duration and byte counters. Names and ports are withheld; anonymity mode hides the view. | Installed controller and flow-aggregation source establish the getter and fields; synthetic service/API and intercepted browser checks cover pairing, target validation, cap, privacy, failures and responsive presentation. This getter has not been verified against a live response. Upstream reads the stored hash without a request limit; entries are retained and pruned and do not establish current connections or complete traffic. |
| Control response boundary | Control reads reject bodies exceeding 2 MiB and response-body read failures before interpreting the payload. | Synthetic transport tests cover an exact-limit response, a valid JSON prefix followed by excess bytes, and a read failure after a valid prefix. The bound applies to received bytes; it does not limit upstream work before the response. |
| Router boot marker | Protection displays the cached init `bootingComplete` boolean, preserving false and unknown values. | User-authorized init capture and installed router source establish the marker; synthetic parser/UI tests and intercepted browser checks cover false and invalid values. The marker is not a current health or readiness check. |
| Latest DAP state labels | Init state events are summarized by allowlisted reported label, without exposing device identifiers. Unknown labels and invalid or excess events remain explicit. | User-authorized init capture showed reported labels; synthetic parser/UI and intercepted browser checks cover privacy, malformed values and presentation. Cached event labels do not prove a complete population, current processing or effective protection. |
| Agent CPU breakdown | Metrics exposes reported user, system, idle and software-interrupt percentages when the latest snapshot is agent-sourced. Invalid idle readings no longer render a zero-busy status. | Synthetic UI tests and intercepted narrow-screen browser checks cover valid and invalid readings. Control init does not supply softirq in the captured source and remains excluded from the breakdown; other CPU categories are not shown. |
| Device app-time observation | Explicit one-hour device-scoped appTimeUsage read shows bounded app totals and unique minutes, without raw device intervals. | A user-authorized one-hour control response confirmed the source shape; synthetic service/API tests and intercepted browser tests cover target and pairing checks, bounds, failures, repeated renders and responsive layout. Supported apps and retained buckets can be incomplete; this is not complete activity history. |
| Device billing-cycle traffic | Explicit read of the router-supported device-targeted monthlyDataUsage getter, with MAC and pairing-generation checks. Per-day observations preserve unknown directions and are kept separate from 24-hour traffic. | Synthetic service/API tests and an intercepted browser run cover target validation, stale pairing, privacy, failures and responsive layout. Upstream retention and completeness remain unknown; no live device getter was invoked. |
| Router bridge STP and public-IP privacy | Init-time router bridge port role/state is presented with bounded, allowlisted fields; empty responses remain unknown. Anonymous box views transform each public address and replace untrusted interface labels. | Installed source and captured init provide the STP shape; synthetic and intercepted tests cover partial data, privacy and narrow screens. FireRouter can omit bridge types or turn a read failure into an empty result. |
| Stored local neighbor summaries | Explicit device-scoped read of the installed controller’s neighborsLocal getter, bounded to 100 validated peer MACs and reported aggregate count/times/duration and sent/received byte counters. Raw port lists are withheld and the view is hidden in anonymity mode. | A user-authorized direct control read returned five peer summaries; synthetic service/API tests and intercepted browser checks cover target and pairing validation, privacy, caps and responsive presentation. Source retains and prunes summaries; no live connectivity or complete-traffic claim is made. |
| Stored linked names | From a captured IP record, an explicit IP-only read of the router’s stored linked-domain associations displays at most 100 validated names; arbitrary domains and patterns are rejected. | Installed source reads a stored reverse-association set rather than performing DNS resolution. A user-authorized direct control request returned the expected empty array for one IP; synthetic API and strictly intercepted browser tests cover pairing, bounds, anonymity and delayed response ordering. Results may be stale or incomplete; the upstream read itself is not bounded before transport. |
| Detailed retained block buckets | Explicit read of the installed controller’s blockStats getter for bucket-start scores in a fixed 24-hour range; at most 32 buckets and 1,000 validated records are returned, and anonymous mode hides capture controls and identifiers. | A user-authorized direct control read returned one bucket and 28 records matching the supported fields; all 28 observed device and destination values passed the field-format rules. Synthetic service/API and intercepted browser checks cover range, pairing, privacy, overflow and presentation. The local implementation itself has not been deployed. Upstream errors can produce empty results; overlapping bucket starts, expired data and source record caps prevent complete-history claims. |
| Cached MSP and block observations | Protection shows allowlisted cached MSP alarm summary counts, fireAI flag and reported apply states, plus bounded init block-bucket distinct counts and validated top examples. Example identifiers are hidden in anonymity mode; credentials and unrelated fields are withheld. | A user-authorized control init capture established the source shapes; synthetic parser and UI tests and intercepted browser checks cover privacy, malformed fields and responsive rendering. Count periods, MSP status meanings and block history completeness remain unknown. |
| Retained archive membership | Explicit read-only agent capture of the fixed archive set and its router index scores, atomically paired with source identity; up to 2,000 records or a disclosed overflow. Alarm IDs and scores remain separate from independently fetched summaries. | Synthetic Redis protocol, agent session, hub, HTTP and UI checks cover bounds, malformed replies, correlation, connection replacement and capture binding. The session check exercises capability announcement and typed dispatch, and reader failures are classified without exposing raw errors. Intercepted browser coverage exercises capture, paging, failures, overflow and anonymity changes during a delayed abort-ignoring response. API tests verify match, mismatch, missing identity, pairing change and agent replacement without returning source identifiers. Missing, deleted and expired history and review outcomes remain unknown; no real Redis query or production verification. |
| Capped ACL log delivery | Reader returns the exact consumed byte offset, including CRLF and multibyte text; unread events remain for the next acknowledged collection. Stable native file identity/offset/record hashes deduplicate retries. Offset zero reads the available file from its beginning; each read is bounded to 1 MiB. The acknowledged cursor binds the offset to a supported file identity. | Reader and collector regressions cover caps, retries, append growth, boundary-split lines, truncated or replaced files, identity persistence and ACK gating. Initial catchup can deliver more existing data. Legacy cursors lack a prior identity; unsupported identities and same-inode copy-truncate remain limitations. |
| Durable log acknowledgement | Nonempty batches require successful transactional persistence before ACK or live fan-out. Persistence failure fails the pending fetch and disconnects for replay. | Websocket regression injects failure on the second SQLite row, verifies transaction rollback/no ACK, then reconnects and verifies retry/lost-ACK replay deduplication. |
| Delivery retries, refresh correlation and live reconnect | Fresh per-attempt ACK IDs bind connection/kind while stable source event IDs deduplicate replay. Catchup drains bounded rounds before completion or live follow, with a 32-round invocation limit; a separate completion marker follows successful cursor persistence. Live follow starts at an inclusive global journal cursor captured before catchup and applies cancellable backpressure rather than discarding rows. Follow stops on failed delivery/commit and retained browser demand resumes on reconnect. | Regression coverage includes anchored catchup/follow overlap, capped backlog, incomplete round-limit handling, failed cursor persistence without in-memory advancement or premature completion, ordered rate-limited delivery and cancellation, incomplete final ACL tails, fair oldest-first collection, lost/delayed/wrong-connection ACKs, correlated fetch outcomes and catalog waiters, subscriber races, quiet joining viewers and current-only offline status. Same-generation source-file reconstruction, concurrent producers and upstream journal retention remain bounded. |
| UI bundle | Routes load on demand behind the existing skeleton; route load failure offers reload while navigation remains usable. | Entry 1,316.04 kB / 361.26 kB gzip before; 476.58 / 147.37 after initial route splitting; 363.34 / 114.79 after lazy device/Wireless workspaces in a3755d5. Initial static graph measured after a3755d5: 412.20 / 131.72. Mocked lazy-detail navigation: 13 checks pass. No chunk-warning threshold or lint check was suppressed. |
| Substantive lint | Stable Rules and alarm memo inputs, App callbacks/dependencies, render-time clocks, Logs ref synchronization, Login OIDC prop handling, Settings dependencies and redundant DNS assertions corrected. | Nine further mixed-export warnings removed by helper extraction in a3755d5. Current lint exits zero with 33 warnings concerning remaining mixed exports and effect-based synchronization; this is not a zero-warning result. |
| Visual review: Rules | Compact rule metadata moves below the name on narrow screens. Hit-share labels distinguish allow/block denominators from the total and show no percentage for a zero denominator. | Cached rule replay confirms a long rule word remains intact at 320/390/502/768/1280 and keyboard opens details; a synthetic zero-hit case verifies unknown share. Requests intercepted; writes denied and external requests blocked. |
| Visual review: region map | A failed or empty map asset produces an explicit retry state without hiding the region table; region links are keyboard-operable and compact columns retain space for names. | Intercepted browser check fails the asset then serves a synthetic atlas, verifies retry, keyboard navigation, 320–1280 widths, and an unbroken region word with large values. External network blocked; no live DNS query. |
| Visual review: General Settings | Public URL and retention fields stack on narrow screens and have programmatic labels; anonymity switch is named. | Intercepted browser checks validate labels, page width and URL input width at 320/390/768/1280. Only edited fields save on blur; concurrent URL Save/blur attempts are suppressed and failed drafts remain available for retry. Intercepted synthetic regression covers unchanged fields, duplicate submission, both retention edits and failed/retried URL save. |
| Visual review: VRACK and transfer chart | VRACK retains native faceplate scale on narrow screens and scrolls inside the labelled diagram region; transfer-chart time labels adapt to available width. | Persisted catalog/metrics replay checked VRACK keyboard scrolling and port detail plus page widths 320–1280. Chart label bounding boxes do not overlap at 320/390/502/768/1280. Browser APIs intercepted; writes denied and external requests blocked. |
| Data-backed UI review follow-up | VRACK header wraps on narrow screens; Settings navigation uses keyboard-operable buttons and labelled independent module switches. | Persisted FireProxy catalog, rules and alarm observations were replayed with intercepted APIs. Desktop/mobile navigation, detail views, filters and keyboard activation were exercised; write attempts and external requests were blocked. Missing endpoints use simulated unavailable states, so this is not complete live-source or operational validation. |
| 05: narrow topology tree | The topology card stays within the page width; the wide diagram has a labelled, keyboard-focusable scroll region and mobile hint. | Review replayed persisted FireProxy catalog/metrics locally: page overflow removed at 320/390 and actual stored switch opens; keyboard scrolling verified. APIs were intercepted, writes denied and external requests blocked. This replay is not live router verification. |
| Review fixes: flow privacy and live throughput | Anonymous flow endpoints hide identifiers that cannot be transformed safely. Ordered throughput samples start a new history after a backward source-clock jump; older dashboard initial data does not replace newer stream data. | UI unit regressions and a strictly intercepted browser check cover malformed identifiers in list/detail and clock reset followed by new rates and graph samples. UI 90 files / 385 tests, build and lint pass with existing warnings. |
| Shared authentication event | An aborted request that later returns 401 cannot dispatch the global authentication event; a current 401 still does, with login exclusions unchanged. | Unit tests cover an abort-ignoring transport, current 401 and login behavior. An intercepted StrictMode browser check releases an older 401 after a newer unpaired Access response and verifies the current view remains. |
| 02: Access refresh and pairing | Failed, malformed or unsupported inventory refreshes clear prior principals; separate status fallback cannot establish their pairing. Superseded reads are aborted and guarded after transport and parsing. Unpaired responses carrying inventory are rejected. | UI contract tests and intercepted browser checks cover failures, fallback and delayed older paired responses after newer unpaired or failed results, including a transport ignoring abort. Prior connector status is explicitly labelled on failure; no live pairing or router operation was performed. |
| 01: alarm coverage | Explicit retained active/archive capture reconciles up to 2,000 records against source ID inventory before and after acquisition; legacy loaded readers remain separate. Malformed live counts and previous-pairing responses fail instead of becoming known zero. | 650 equal-time records, missing/duplicate/invalid/unexpected rows, changed membership, over-limit/empty/error and pairing boundaries covered. Complete means all captured membership IDs resolved; not atomic historical-period population, pending alarms, retention guarantee, archive time, review/AI taxonomy or MSP denominator. Read-only detail retains capture/source/filter context; raw captures stay in memory and clear when authentication expires. |
| 01: alarm action feedback | Failed Ignore actions appear in the alarm detail as well as the list. Anonymity mode replaces upstream error text with a generic failure, including when anonymity is enabled after the failure. | Focused rendering checks and an intercepted browser regression exercise the detail failure and the privacy transition. |
| 01/14: optional MSP alarms | Explicit read-only paginated capture for the paired box and selected 24h/7d/30d event interval/status. Captured type/day summaries, filters, paging and inline details share that result. HTTPS origin and private token file are administrator configuration; no automatic request or browser-supplied box/query/origin. | Committed de97ced; fake provider/pairing/API tests, UI validation and 29 intercepted browser checks pass. Limits: 20 pages, 10,000 records, 30 seconds and byte bounds. Typed partial failures remain partial; source authentication failure never logs the browser out. Cursor exhaustion is not a stable snapshot, retention-complete period or review/AI denominator. See MSP-ALARMS-CONTRACT.md. |
| 07: retained event history | Explicit agent acquisition atomically freezes all currently retained system/activity members or a selected indexed-time window, within count and byte bounds. Server paging, search, summaries and detail share that capture. | Fixed read-only Lua guards source bytes before returning payloads; equal timestamps are preserved. Missing source, overflow, malformed members and failures remain explicit. This is complete only for the captured retained selection, not expired/deleted events or failed/collapsed source writes. Browser 32 checks and exact-script semantic harness 7 scenarios pass. |
| 06: retained flow snapshots | Capture and cached page, all-record and detail responses are checked against the requested snapshot identity, frozen query and relevant pagination or record identity before display. Malformed and contradictory responses fail closed. Event and flow views use a server-sampled relative lease and monotonic request timing rather than browser wall time. | Focused response-validation tests and intercepted browser checks cover wrong capture queries, wrong snapshot IDs, pagination, search, anonymity, detail, independent agent/server clocks, browser clock skew and expiry. Timer execution may be delayed when a browser is suspended; server eviction or source changes can invalidate a snapshot earlier. Older servers disclose that local expiry is unavailable. |
| 07: local control History | Filter changes and refreshes use the latest request generation; delayed older pages cannot replace the current event list or action options. Rows from the previous filter are cleared while the next result loads. | A strictly intercepted browser regression holds an older request until after a newer filter result, checks the loading state on another filter change, and releases a delayed older pagination request while the new filter is pending. Neither rows nor action choices revert. This does not change the source's retention or imply upstream event completeness. |
| Service log view | Reads bind to current filters, retain matching live rows arriving during an in-flight read, and deduplicate stable source identities. A delayed refresh requests the current filters. Ordinary search treats SQL wildcard characters as literal and uses the same ASCII case matching in snapshots and live batches; anonymous search uses displayed text and source labels. Live range uses the latest clock observation supplied by the server. | Strict intercepted browser checks cover stale responses, live overlap, delayed refresh, anonymous search, clock skew and corrections, and bounded retention; unknown writes are denied and external requests blocked. The displayed live window is as of the latest received server observation; older servers disclose that the range cannot be established. |
| 03/04/12/14: effective decisions | Private device policy inputs now offer an explicit hypothetical query with a full TCP/UDP connection tuple to the router's own ACL matcher. Only reported rule ID/type/action and read time cross the boundary. | No query on opening; strict tuple, malformed/missing response, no-match, privacy, pairing and single-flight checks. A null match never means allowed. Cached rules/ipsets, swallowed source read errors and unsupported target types prevent guaranteed enforcement or general effective Ad Block/Safe Search/DAP/MSP state. |
| 11: DDNS publication | Explicit system-resolver answers plus direct TCP authoritative A/AAAA observations for the fresh reported hostname. At most four discovered nameservers, one disclosed endpoint each; exact-owner AA records and TTL, aliases and SOA-backed negatives remain distinct. Identity/pairing changes discard results. | Implemented in f82541d with fake wire/service/API tests and 36 intercepted browser checks. DNSSEC, global propagation, intended WAN address and correlated update ownership remain unproven. See DDNS-AUTHORITY-CONTRACT.md. |
| 10/11: usage and resolver caveats | Usage reports preserve an invalid-precision warning through display normalization; resolver observations disclose invalid or wrong-family answers withheld by the server. | Focused UI regressions cover both cases; neither observation establishes source completeness or publication success. |
| 15: active scan management | Reviewed single-host start and explicitly global stop use fresh preflight and expiring one-use review tokens. First scans with no stored history remain possible without treating missing history as global idle. | No automatic submission/retry, per-task cancel alias, arbitrary target or clean-security assertion. Source returns only latest bounded tasks and can skip a start while busy; new matching task observation does not prove operation ownership, and global stop cannot be confirmed from a stopped latest task. |
| 15: all stored task metadata | Explicit agent capture reads the entire persisted task map, independent stored status and last-completed metadata atomically. Missing/empty/overflow/invalid/omitted states remain distinct; credentials and raw non-MAC task identities are excluded. | Byte guards run before HGET; 2 MiB source and 2,048-task bounds. Stored-map completeness is not scanner-process liveness, historical retention or request/cancellation ownership. Optional atomic reported-source comparison is committed in 698f513; a separate later observation does not retroactively bind earlier captures. Browser 26 checks and exact-script semantic harness 5 scenarios pass. See STORED-SCAN-TASKS-CONTRACT.md. |
| 15: existing global target defaults | Separate reviewed editor for existing system default inclusion and VPN identity inclusion; stored recurrence, runtime gate, scoped inputs and all other raw policy fields are preserved. | Committed c861c1e: source-backed getter/setter and strict full-policy readback, shared schedule/scope lock+revision epoch, no-op and ambiguity lock, explicit private UI. Default exclusion does not disable scoped selections. Recognized weekly recurrence/valid timezone/explicit booleans required; no missing-policy creation or complete recipient guarantee. See SCAN-SCOPE-CONTRACT.md. |
| 15: scoped scan selection and runtime | Explicit review of observed device, network and group override states, plus the reported runtime feature gate, with one submission and guarded readback. | Synthetic service/API tests cover target selection, unknown input, pairing changes, stale requests and uncertainty; intercepted browser checks cover review and synthetic writes. Scope inventory may be incomplete. The reported runtime flag is not proof of asynchronous activation, scan cancellation or manual-scan prevention. The fixed upstream revision supports the command; fresh installed-file inspection timed out. See SCAN-POLICY-CONTROLS-CONTRACT.md. |
| 15: recurring schedule | Implemented existing-policy weekly recurrence editor, including deliberate replacement of custom existing cadences. It preserves runtime gate, default target inclusion, VPN inclusion and every other raw policy field. Fresh revision checks bind reported scope inputs, and a local revision epoch prevents replay after ambiguous submissions. | Source min interval is 24 hours; the weekly subset avoids short DST-day intervals. No missing-policy creation, runtime activation or arbitrary cron control. Global default/VPN selection has its own reviewed editor; per-target override editing remains separate. Required fields distinguish missing/null from Sunday midnight. Signed/non-ASCII cron fields do not become a recognized weekly schedule. Exact stored readback cannot prove asynchronous CronJob application, future execution or dynamically resolved recipients. |

The already implemented Access, device/switch workspaces, flow snapshots, Smart
Queue, Services, Usage, Controls, Ad Block and Protect input/catalog features retain
their original source-specific limits. Unsupported physical facts, MSP/AI/optimizer
management, native category entitlement and target-level DAP outcomes remain
unavailable rather than guessed.

## Original design reconciliation (29 October 2026)

The 25 October local closeout in the external review archive records the individual
15-reference and eight shared-gate checks, including initial failures and corrected
rechecks. Those are historical evidence against `f727a37`, not fresh runs against
this HEAD. The source and subsequent commits were reviewed against the design;
the table below records the current bounded disposition. The 29 October browser
checks also cover the selected read-only scenarios documented below.

| Design | Current implementation and evidence | Boundary |
| --- | --- | --- |
| 01 Alarms | `AlarmsTab`, alarm summary tests and retained/MSP capture contracts; historical summary/archive keyboard and filter checks. Later commits add retained identity reconciliation and safe action feedback. | Captured/loaded counts are not complete period or review/AI populations. |
| 02 Access | `AccessPane`, access validators and current intercepted pairing/failure/order regressions. | Client privilege/type vocabulary is unreported; no enrollment or revocation. |
| 03–04 Device | Device detail/activity and policy input tests; historical workspace, source-window, navigation and DAP checks. | Sample coverage, effective inheritance and target DAP outcomes remain bounded or unavailable. |
| 05 Switch | Switch workspace, port and client models; historical dynamic inventory, unknown-link and client-coverage checks. | Logical association does not prove direct physical attachment or unreported hardware facts. |
| 06 Flows | `FlowsTab` and frozen response validators; historical navigation/precision checks and later identity/lease tests. | Legacy and frozen coverage differ; neither establishes full retained history. |
| 07 Events | `EventsTab`, retained capture and local History contracts; current clock-skew browser check and historical source/navigation checks. | Captured retained selection excludes expired, collapsed or failed source writes. |
| 08 Smart Queue | Queue configuration/rule editors and their typed contracts; historical review, scope and synthetic write checks. | Supported fields and targets only; configuration is not measured throughput. |
| 09 Services | `NetworkServicesDetail`, DNS/resolver editors and contracts; historical source-state and editor checks. | Unreported effective state, RADIUS health and secret management remain unavailable. |
| 10 Usage | Usage detail/plan readers and precision tests; historical calendar, WAN, gaps and export checks. | Missing buckets and source precision do not establish complete retention or forecasts. |
| 11 DDNS | DDNS configuration and explicit bounded resolver/authority observations; synthetic service/API/browser evidence. | No correlated publication receipt, ownership or global propagation claim. |
| 12 Controls | Protection scopes, category and Safe Search editors with typed readback; historical scope/review checks. | Native entitlement and effective overlapping decisions are not inferred. |
| 13 Ad Block | Separate configuration, scope and reported statistics; historical mode/scope/readback checks. | Policy inputs and hits do not establish effective per-device enforcement. |
| 14 Protect | Protection input/catalog views, optional captured alarms and source-owned hypothetical ACL query. | No inferred MSP/AI/optimizer management or engine-wide outcome. |
| 15 Scan | Passive results, reviewed single-host/global commands, stored task capture and reviewed schedule/scope controls; synthetic contract evidence. | Stored task identity is not job liveness or ownership; stop is global, not isolated cancellation. |

Four current-build intercepted reliability harnesses pass for History request and
pagination ordering; log refresh/live overlap, reconnect and server-clock range;
and alarm action error privacy. The tests use fake WebSockets and only declared
synthetic writes. Other writes are denied and external requests blocked. Source
hashes and logs are in the external review archive under
`local-validation/reliability-current-2026-10-29/`.

A current-build intercepted editor run passed eight suites / 215 checks for Safe
Search, Ad Block, Queue, DDNS, resolver selection, Usage plan/feature and DNS
records. Tests cover their respective reviewed synthetic requests, readback,
conflict/error recovery and retained drafts. Initial copied scripts had a text
encoding error; corrected UTF-8 copies all passed. Original failures, corrected
scripts, hashes and logs are preserved in the external review archive under
`local-validation/editors-current-2026-10-29/`. Only declared synthetic writes
were fulfilled; other writes were denied and external requests blocked.

A subsequent current-build intercepted run passed 25 frozen-flow and 39 retained-event
checks with the agent capture clock ahead of the server clock. The flow fixture uses
server-relative leases and covers expiry, identity, paging, privacy and old-agent
fallback; the event run also exercises clock skew, expiry and source changes. All
requests were intercepted, external requests blocked and unknown writes denied.
Scripts, hashes and results are retained alongside the selected browser evidence.

A further 29 October run against the current production build passed ten selected
read-only intercepted suites (185 checks): device workspace/destinations, switch
workspace/client/link, flow precision, service read states/NTP scopes, passive scan
results and Access principal details. Eight passed initially; the device fixture
lacked the now-required MAC and the Access test expected stale principals after a
failure. Corrected copies passed and the initial failures remain recorded. APIs
were mocked, unknown API writes denied and external requests blocked. Logs, source
hashes and corrected scripts are in the external review archive's
`local-validation/acceptance-current-2026-10-29-continuation/`; this is selected
coverage, not a rerun of the entire historical acceptance suite.

The historical shared-gate closeout covers contracts, source ownership, responsive
layouts, accessibility, loading, edits, privacy and navigation for its tested
fixtures. Subsequent targeted evidence is listed in the feature rows above; it does
not constitute an independent comprehensive accessibility or production audit.
No further source-supported defect was established by this reconciliation.

## Source contracts

Authoritative installed router revision inspected through source-only reads:
`23b41a30b`. Important new paths:

- `AlarmManager2.loadAlarmIDs`, `loadActiveAlarmsAsync`, `idsToAlarmsAsync`, and
  `netbot` GET `alarmIDs` / `alarms`: retained identity reconciliation.
- `PolicyManager2.checkACL`, `getBestMatchRule`, ipset cache and `Ipset.read`:
  reported matching with explicit source failure/freshness limitations.
- `InternalScanSensor` schedule/stop handlers and `HostManager.weakPasswordDataForInit`:
  source-owned single-host dispatch, global stop and latest-only observations.
- `InternalScanSensor._applyPolicy` / `getScanHosts`, `HostManager.setPolicyAsync`
  and `Monitorable.setPolicyAsync`: exact stored schedule replacement, independent
  runtime/default/scoped inputs and asynchronous apply without an execution receipt.
- `netbot` check-in/update and `BoneSensor` cloud-completion listener: no correlated
  DDNS publication receipt. No such operation was invoked.

Detailed source evidence, synthetic browser harnesses and durable continuation
checkpoint are maintained outside the repository in the user's review directory.

## Capability disposition

| Capability | Disposition | Missing evidence required for broader behavior |
| --- | --- | --- |
| Capped log delivery, durable acknowledgements, retry deduplication | Implemented and regression tested | Arbitrary file-generation reconstruction is outside the capped-read repair. |
| UI route splitting and substantive lint fixes | Implemented and measured | Remaining effect-synchronization and Fast Refresh warnings are disclosed, not suppressed. |
| Retained active/archive alarm capture | Implemented within a 2,000-record bound | Complete historical-period retention, archive times and MSP review/AI denominators are not supplied. |
| Source-owned reported ACL matching | Implemented bounded observation | Effective enforcement needs reliable source health/freshness and complete DNS/DAP/MSP decision coverage. |
| DDNS resolver and authority answers | Implemented bounded observations | DNSSEC, global propagation and request-correlated update success remain open; authority answers alone do not establish them. |
| Single-host scan start and global stop request | Implemented reviewed operations, validated with fakes | Full job management needs an all-task lifecycle feed and request correlation; isolated cancellation needs a target-specific command. |
| Existing-policy weekly recurrence editor | Implemented and verified with synthetic setters | Stored readback cannot prove asynchronous CronJob activation, future execution or a fixed target population. |
| Complete captured retained system/activity selection | Implemented via atomic agent acquisition and frozen server navigation | Full historical occurrence coverage remains unavailable: producers can collapse/skip writes and retention deletes prior members. No UI can reconstruct absent source records. |
| Optional MSP alarm capture | Implemented; administrator configuration required for real source access | Configuration is not fetched automatically. Complete retention/review/AI denominators remain unsupported. |
| MSP/AI/optimizer management and target-level DAP outcomes | Unavailable in the inspected authoritative contracts | Supported entitlement, state, management and outcome schemas must be established; local flags cannot substitute. Product availability does not provide an integration schema. |

## Current integrated verification (29 October 2026)

At `4dd012b`, full workspace `go test -count=1` and `go vet` pass. Uncached
race tests pass for server `store`, `loghub` and `agenthub`. The current UI
application change passed 90 files / 383 tests, production build and lint with
existing warnings; current intercepted Access and snapshot checks are documented
above. These are local synthetic checks, not deployment or live validation.

## Validation

Prior integrated baseline through recurring schedules (expanded continuation checks follow):

- `go test fireproxy/pkg/... fireproxy/agent/... fireproxy/server/...`: pass.
- `go vet fireproxy/pkg/... fireproxy/agent/... fireproxy/server/...`: pass.
- Focused race checks for log delivery/persistence, alarms, ACL matching, manual
  scan management, DDNS observations and scan schedules: pass. Changed Go files
  are formatted; whitespace checks pass. The log reader also cross-compiles for
  Linux ARM64.
- UI: **76 files / 328 tests pass**. Production TypeScript/Vite build passes
  without an oversized chunk warning. Final entry JavaScript is **476.58 kB /
  147.37 kB gzip**, down from 1,316.04 / 361.26. Full lint exits zero with **42
  disclosed existing warnings**; new schedule files have no warnings.
- Mocked browser checks pass: lazy navigation 10, editor focus 26, retained alarms
  19, ACL matching 16, manual scans 27, DDNS observations 17 and recurring
  schedules 32. These are scenario counts, not additional unique unit tests.
  APIs were intercepted, unknown writes denied and external requests blocked;
  operation UI tests allowed only exact synthetic known requests. No live scan,
  router mutation or real DNS lookup was used. Owned preview was stopped.

Final source integration was reviewed by the primary agent. The baseline implementation
through the recurring-schedule milestone is committed; the capability
limitations above remain open and are not relabelled as completed features.

## Local implementation commits

- `6c56660`: exact capped ACL offsets and durable-only batch acknowledgement.
- `d574843`: strict active-alarm response counts and pairing boundaries.
- `ce2ba55`: route splitting, loading recovery and substantive lint corrections.
- `1ea0446`: source-owned reported ACL matching with full connection tuples.
- `771f088`: retained alarm capture and identity-based coverage reconciliation.
- `c1bdc6f`: reviewed single-host scan requests and explicitly global stop.
- `f25a62a`: source-reported hostname observations through the server resolver.
- `321db71`: reviewed existing-policy weekly recurrence replacement.
- `f82541d`: bounded authoritative DDNS observations.
- `a3755d5`: deferred device/Wireless workspaces and shared model extraction.
- `5326e1d`: atomic retained events and complete stored task metadata.
- `de97ced`: optional bounded MSP alarm capture.
- `58d0d94`: conservative special-purpose DNS endpoint exclusions.
- `ded6cec`: separate reported agent/controller identity comparison.
- `698f513`: atomic captured-source identity comparison and pairing-bound cache leases.
- `99ce1ab`: delivery/cursor hardening, request correlation and subscriber-aware reconnect.
- `c861c1e`: reviewed existing global scan selection and stricter UI confirmation.

All commits remain local. No push or deployment was performed.

## Expanded implementation milestones

The wider epic remains active. Committed expanded milestones are f82541d
(authoritative DNS), a3755d5 (deferred device/Wireless workspaces), 5326e1d
(atomic retained events and all stored scan metadata) and de97ced (optional MSP
alarm capture). These features are implemented, not still under integration.
The conservative DNS endpoint correction is committed in 58d0d94. Separate
reported identity comparison is committed in ded6cec. Optional atomic event/task
capture binding is committed in 698f513: metadata is acquired with the dataset, privately
compared against pairing before/after, stripped before HTTP/cache, and exposed
only as match/mismatch/unknown. Event cache leases invalidate on pairing changes.
Equality is not physical attestation, process liveness or operation ownership.

Expanded committed validation: full workspace Go tests/vet and relevant race
checks passed; retained-event and stored-task exact-script semantic harnesses
passed seven and five scenarios respectively. Latest completed full UI evidence
is **83 files / 352 tests pass** (`msp-final-ui-tests.log`); production build passes
with entry **363.34 kB / 114.77 kB gzip** and lint exits zero with **33 disclosed
warnings**. Expanded intercepted browser counts are authoritative DNS 36, lazy
details 13, retained events 32, stored tasks 26 and MSP 29; counts are scenarios,
not additional unique unit tests. These checks use synthetic sources only.
Atomic-binding milestone validation additionally passes focused API/cache/
service race tests, full UI **84 files / 355 tests**, build **363.39 kB / 114.81 kB
gzip**, lint with 33 existing warnings, and intercepted scan30/event34 scenarios.
That milestone is committed; subsequent reliability/selection work is reported separately below.

[Remaining capability contract audit](REMAINING-CAPABILITY-CONTRACTS.md) records
source-specific gaps and the evidence needed to expand them. Historical complete
occurrences, general effective enforcement, review/AI taxonomies, correlated
DDNS update ownership and isolated scan cancellation remain unavailable; no
upstream impossibility claim or fake alias is substituted for a missing contract.


## Latest integrated milestones and acceptance

Local commit `99ce1ab` hardens per-delivery connection/kind-bound ACKs,
request-correlated refresh outcomes, bounded oldest-first/fair collection,
unterminated ACL-tail preservation, guarded follow commits and subscriber-aware
live resume after agent reconnect. Stale first/empty callbacks and replaced
connections cannot start/stop or ACK another session. Browser fan-out and live
control writes have bounded deadlines; current disconnects report offline and
quiet joining viewers receive current status. Catalog waiters also bind their
origin connection. These repairs are committed, not pending worktree changes.

Local commit `c861c1e` adds reviewed existing-policy system default/VPN inclusion
controls, preserving recurrence/runtime/scoped inputs and raw unknown policy
fields. A shared local revision epoch serializes scope and schedule updates and
invalidates old reviews after ambiguous attempts. UI confirmation rejects a
changed draft returned as unchanged/no-attempt, unchanged revision after an
attempted change and changed revision after a no-op. No manual scan command is
issued by either editor; scheduled scans may run when due.

Latest acceptance evidence at c861c1e:

- Full Go workspace tests pass per primary integration; focused scope service/API
  race checks and API/fwapp vet pass. Full hub/loghub race checks pass.
- Full UI: **86 files / 359 tests pass**. Production build: **363.39 kB / 114.81
  kB gzip** entry. Full lint exits zero with **33 disclosed warnings**.
- Strict synthetic scan-selection browser: **30 checks pass**; recurring-schedule
  regression browser: **32 checks pass** after confirmation-helper corrections.
  Review focus, Edit/Cancel, stale/uncertain/contradictory readback, single-flight,
  draft retention, read-only inputs, anonymity and widths320–1280 are covered.
  Only exact synthetic known PATCH requests are accepted; unknown writes are
  denied and external requests blocked. Earlier atomic browser event34/scan30,
  MSP29 and other source-specific results remain separately recorded above.

The separate scoped scan-policy control extends selection to observed device,
network and group overrides and a reported runtime gate. It does not establish
isolated cancellation, lifecycle ownership, provider-attributed external scan
completion or complete dynamic recipient populations. See the capability audit
for the remaining source-contract boundaries.
All commits remain local; no push, deployment or live operation occurred.
