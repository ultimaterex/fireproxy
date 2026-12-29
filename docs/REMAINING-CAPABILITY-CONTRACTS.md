# Remaining capability contract audit — 27 October 2026

This audit follows the original design and review matrices after local commits through `de97ced` (optional MSP capture). It distinguishes an implemented bounded feature, an unavailable upstream contract and an operational configuration that has intentionally not been supplied. It is not a claim that every upstream/private API has been exhausted. No runtime Redis getter, router command, scan, real DNS/MSP request or token discovery was performed.

## Source evidence and present boundary

| Original requirement | Implemented path | Why the broader claim still cannot be made | Concrete contract needed |
| --- | --- | --- | --- |
| 01 / 14: alarm population, status and trends | Reconciled local retained inventory; optional fixed-box MSP cursor capture with captured-only type/day summaries, filters and detail. | Retention and concurrent changes can remove records; active/archived is not reviewed/unreviewed or optimizer disposition. Optional MSP configuration is absent by default, not an implementation defect. | A stable historical population/retention contract and explicit review/AI reason fields for those denominators. |
| 03/04/12/13/14: effective protection | Source policy inputs/catalogs plus explicit hypothetical ACL match. | `PolicyManager2.checkACL` uses cached rules/ipsets; `Ipset.read` catches errors and returns `[]`. Absence of match therefore cannot prove allowed traffic or effective DAP/DNS/MSP enforcement. | A source-owned decision/outcome contract with freshness, scope, errors and complete engine coverage; an ACL result or policy flag is insufficient. |
| 11: DDNS update/publication | Verified stored policy edits; explicit system-resolver and authoritative DNS observations. | `checkIn` and `ddnsUpdate` wait for a shared `CloudReCheckinComplete` event. BoneSensor emits it even after catching a check-in error; it carries no request nonce or publication receipt. `DDNS:Updated` means reported metadata changed, not a correlated authoritative update. | A request-correlated successful update receipt plus expected address/identity semantics. Public DNS answers alone cannot establish ownership, global propagation or intended WAN. |
| 15: active job lifecycle and isolated cancellation | Reviewed single-host start, explicitly global stop, weekly stored schedule, all stored task metadata capture and optional atomic reported-source comparison. Existing-policy global default/VPN selection is committed in c861c1e with reviewed, once-only setters and strict raw-policy readback. | Source task keys are scope IDs and can be reused; commands can skip a start while busy. Stop handler emits a global event and ignores request data. Persisted task state and atomic reported identity equality are not process liveness, command ownership or proof every process stopped. | A stable lifecycle/job identity and operation correlation; a supported target-specific cancellation command for isolated cancellation. |
| 14: MSP engine / AI / optimizer management | Reported local engine inputs and separate optional MSP alarms. | Public product UI documentation describes these features but does not establish their read/write schemas, entitlement checks or outcome taxonomy. Generic local `dap` proxy forwards arbitrary method/path/body and supplies no target-outcome schema. | Supported entitlement/state/management schemas and safe field-specific setters; private URL or flag aliases cannot substitute. |

### Alarm-history follow-up: installed source recheck, 30 October 2026

Source-only inspection of the installed checkout at `23b41a30bf4ae1d7ef08be01e47cc0238a9176a5` found no local modifications to the inspected files. This is separate from the older research mirror. `AlarmManager2.js:622–625` scores active membership using `alarmTimestamp`; `1515–1520` and `2320–2328` insert archived membership with the router's current time and Redis `NX`. `loadAlarmIDs:1592–1599` returns IDs without scores, and `loadActiveAlarmsAsync:1652–1680` returns alarm objects rather than the sorted-set scores. The two sets therefore do not supply interchangeable event-time populations through the existing FireProxy getter.

The installed source's default window begins at local midnight 29 days earlier (`1565–1577`); alarm object expiry is configurable (`771–779`), and `OldDataCleanSensor.js:325–343` removes index entries whose objects no longer exist. Explicit deletion and unarchive paths can also change membership. A 30-day default query or an exhausted cursor is consequently not proof of the original period population or a stable snapshot. The public [MSP alarm model](https://docs.firewalla.net/data-models/alarm/) describes active and archived status, while its [alarm API](https://docs.firewalla.net/api-reference/alarm/) describes paginated results; neither establishes an AI review denominator in the inspected contracts.

A separately implemented, explicitly requested agent observation now reads the fixed archive set and source identity together, with a 2,000-member limit, versioned transport, connection-generation checks and capture-time pairing comparison. Oversized or malformed responses do not become empty inventories; IDs and scores remain separate from independently loaded alarm summaries. Synthetic tests use a fake Redis protocol fixture, and the UI identifies these as router archive-set index times. This observation is not complete history, review time, optimizer attribution, or an event-time total. No real Redis read was performed during implementation or verification.

### Scan-lifecycle follow-up: installed source recheck, 30 October 2026

The clean installed `InternalScanSensor.js` at revision `23b41a30bf4ae1d7ef08be01e47cc0238a9176a5` emits `weak_password_scan_start` when a task starts and `weak_password_scan_complete` when its pending-host set becomes empty (`379`, `438`, `455–495`). The source labels include a task key, trigger and counts; those labels can contain target-related information. Both FireProxy's returned-event reader and retained-event normalizer preserve these action types while withholding the raw labels. Synthetic regressions verify this allowlist; observing an event does not establish a complete job history, a unique operation, process liveness, or a clean scan.

The same source still sends `StopWeakPasswordScanTask` without a target (`243–249`), and its handler iterates all queued or scanning tasks (`97–112`). The internal per-key helper is not the public command (`279–299`). `submitTask` can return for a reused active key and `_cleanTasks` removes older task records (`319–332`, `505–525`). These observations do not authorize target-specific cancellation or correlation by task key. No scan getter, Redis query or command was run.

The same source-only recheck confirmed that installed `controllers/netbot.js:2427–2470` still waits for the shared `CloudReCheckinComplete` event for check-in and DDNS update. `sensor/BoneSensor.js:357–368` emits that event after a caught check-in error, with no request identifier or success receipt. This does not establish correlated DDNS publication. No DDNS operation or DNS query was performed.

### Effective protection and MSP: contract recheck, 30 October 2026

Installed `PolicyManager2.js:4144` still initializes cached ipsets and active-rule data for `checkACL`; installed `Ipset.js:36–52` still returns an empty array after a read error. This source-only check does not establish that an absent match means allowed traffic or that DNS, DAP and MSP engines enforced a decision. No matcher or ipset command was run.

Firewalla's [MSP Active Protect product documentation](https://help.firewalla.com/hc/en-us/articles/37198930464019-Firewalla-MSP-MSP-Active-Protect) describes optimizer and AI review categories in its product UI. The inspected public [alarm data model](https://docs.firewalla.net/data-models/alarm/) and [search contract](https://docs.firewalla.net/api-reference/search/) do not specify corresponding AI assessment or review-status fields. Product UI descriptions are not a field-level integration contract. A user-authorized router init capture later revealed cached mspData alarmSummary create/ignore/review counts, features.fireAI, and category apply state strings. FireProxy displays only allowlisted reported fields; the local source stores externally supplied MSP data without establishing count periods, freshness, outcome semantics or entitlement. The implementation does not infer those outcomes or offer unsupported MSP/AI management.

### External exposure scans: installed source recheck, 30 October 2026

The clean installed `ExternalScanSensor.js` at revision `23b41a30bf4ae1d7ef08be01e47cc0238a9176a5` selects a requested WAN or all WANs, then sends eligible public addresses to a cloud scan service (`51–95`, `110–135`). A rejected scan returns the in-memory state to idle without recording a successful result (`87–91`); idle is therefore not a success receipt. Its `externalScanResults` getter calls `getScanResults`, which can remove stored entries for WANs no longer present (`105–107`, `137–153`). It is not a purely read-only getter. FireProxy's existing protection view uses passive init observations instead; this recheck did not invoke the getter or start a scan. A future active integration still needs explicit target ownership, correlation, authorization and outcome contracts.

## Inspected contracts

Installed source revision `23b41a30b` was previously inspected through source-only reads; excerpts remain in the external epic review directory. This audit independently reread the local source mirror at `1ff5fe524dfc1a8eadf73e078940ab27ad064768`; it does not relabel the mirror as freshly installed code:

- `alarm/PolicyManager2.js:4140` (`checkACL`) and `net2/Ipset.js:36` (`read`): cache and swallowed-error limitations.
- `controllers/netbot.js:2336–2391` (`checkIn`, `ddnsUpdate`), `sensor/BoneSensor.js:262–295,358–369`: shared completion, sensitive token use, stored metadata changes and caught errors. No operation was invoked.
- `sensor/InternalScanSensor.js:174–318`: start may return while busy; global stop carries no target; internal `_stopScanTask(key,target)` exists but is not a supported isolated public command. `submitTask` keys/state at319 onward and persisted task map do not carry a request nonce.
- `sensor/DapSensor.js:65–99`: `/checkin` body and generic proxy lack a documented outcome schema. Test scripts call active analysis/reset/state operations and do not establish a passive, authenticated target-decision contract.

Official [MSP alarm](https://docs.firewalla.net/api-reference/alarm/), [search](https://docs.firewalla.net/api-reference/search/) and [alarm model](https://docs.firewalla.net/data-models/alarm/) contracts support the implemented optional capture. [MSP trends](https://docs.firewalla.net/api-reference/trend/) documents global or box-group statistics, without a fixed paired-box UUID filter or requested period contract. It cannot be silently attached as a paired-box historical denominator. No live MSP group discovery was attempted. The [MSP feature announcement](https://help.firewalla.com/hc/en-us/articles/52488806297235-MSP-Release-2-11-More-Feature-Parity-with-the-Firewalla-App) establishes product availability, not an integration API schema.

## Concrete defect repaired during this audit

The authoritative DNS endpoint filter previously treated Go `IsGlobalUnicast` plus private-address checks as public-address eligibility. That admits shared CGNAT, benchmarking and documentation networks. The corrected conservative dial policy excludes these and other special/reserved/transition prefixes before any exchange. Fake tests verify withheld addresses never reach exchange and safe candidates remain selectable. Eligibility still does not guarantee routing or provenance. See [the DNS contract](DDNS-AUTHORITY-CONTRACT.md) and its IANA sources.

## Disposition

The supported observation, retained-capture, alarm, command-review and stored-schedule paths are implemented; broader claims above retain precise unavailable fallbacks. Upgraded agents support optional reported identity equality within atomic event/task captures; separate identity observations still cannot retroactively authenticate earlier captures. This does not supply process liveness or operation correlation. Any future newly authoritative schema should reopen its corresponding row. Absence of optional MSP configuration does not authorize accessing credentials or making live calls, and does not turn captured counts into complete historical populations.


## Newly supported scan-selection implementation

The earlier schedule task intentionally excluded global default/VPN changes; this
was a scope boundary, not a missing upstream setter. Source `getScanHosts`
consumes exactly these existing booleans, and the verified global policy setter
supports preserving all other fields. A separate reviewed editor is now
implemented with strict preflight/readback, shared schedule revision serialization
and synthetic tests. It does not edit per-network/group/device overrides, activate
the runtime gate, create a policy or infer the effective target population. See
[the selection contract](SCAN-SCOPE-CONTRACT.md). This milestone is committed in `c861c1e`, with service/API race tests, full UI
86 files/359 tests and strict scope browser30/schedule browser32 checks passing.
It is not an unavailable capability.

External exposure is still the passive init fallback. Mirror source
`ExternalScanSensor.js:51–162` shows provider-backed start, cooldown and dynamically
selected WAN/public targets; provider failures can be caught and returned as idle,
and the status getter deletes records for former WAN addresses. A broader active
adapter needs an authoritative installed target/ownership and outcome contract;
idle cannot substitute for a correlated successful scan. No external scan or
unsafe getter was executed during this audit.


## Scoped selection and remaining source boundaries

The separate scoped scan-policy control edits observed network, group and device
overrides using the source's true/false/null semantics, and exposes the independent
runtime gate. Guarded stored readback does not prove activation, running-task
cancellation or a complete dynamically resolved target population. See
[the scan-policy contract](SCAN-POLICY-CONTROLS-CONTRACT.md) for the exact source
revision and installed-file verification limitation. External provider scans remain
a passive fallback pending the installed source/target and outcome contract above.
Missing contracts must be revisited when new authoritative evidence is available.

Log reliability follow-up is committed in `99ce1ab`: incomplete ACL tails remain
unconsumed; source collection is bounded and fair; each delivery attempt has a
fresh connection/kind-bound ACK ID while source event IDs remain stable for
deduplication. Failed sends/ACKs/cursor commits stop the live path and close the
connection. Existing browser demand resumes on reconnect, with guarded statuses
and stale-callback protection. Request-correlated fetch outcomes prevent an
unrelated live or legacy completion from being shown as confirmed refresh.
These are implemented reliability repairs, independent of broader upstream
capability parity.
