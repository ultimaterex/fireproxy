# Improvement epic implementation matrix

Updated 2026-10-26 on `feat/ui-improvements`. Local implementation and synthetic
verification only; no push, deployment, live scan, router mutation or operational
command was performed. This supplements the original fifteen-reference design
and review matrices; a permitted fallback is not full MSP feature parity.

| Requirement | Implemented behavior | Acceptance evidence / remaining boundary |
| --- | --- | --- |
| Capped ACL log delivery | Reader returns the exact consumed byte offset, including CRLF and multibyte text; unread events remain for the next acknowledged collection. Stable native file identity/offset/record hashes deduplicate retries. | Reader and collector regressions cover caps, replay, identical distinct records, append stability and acknowledgement gating. Same-inode copy-truncate with identical bytes at identical offsets cannot distinguish file generations. |
| Durable log acknowledgement | Nonempty batches require successful transactional persistence before ACK or live fan-out. Persistence failure fails the pending fetch and disconnects for replay. | Websocket regression injects failure on the second SQLite row, verifies transaction rollback/no ACK, then reconnects and verifies retry/lost-ACK replay deduplication. |
| UI bundle | Routes load on demand behind the existing skeleton; route load failure offers reload while navigation remains usable. | Entry 1,316.04 kB / 361.26 kB gzip before, 476.14 / 147.24 after the splitting commit. Initial static graph 528.09 / 165.65. Final feature-build sizes are recorded in validation below. No chunk-warning threshold or lint check was suppressed. |
| Substantive lint | Stable Rules and alarm memo inputs, App callbacks/dependencies, render-time clocks, Logs ref synchronization, Login OIDC prop handling, Settings dependencies and redundant DNS assertions corrected. | Remaining warnings concern Fast Refresh mixed exports and effect-based synchronization; they are not presented as a clean zero-warning lint run. |
| 01: alarm coverage | Explicit retained active/archive capture reconciles up to 2,000 records against source ID inventory before and after acquisition; legacy loaded readers remain separate. Malformed live counts and previous-pairing responses fail instead of becoming known zero. | 650 equal-time records, missing/duplicate/invalid/unexpected rows, changed membership, over-limit/empty/error and pairing boundaries covered. Complete means all captured membership IDs resolved; not atomic historical-period population, pending alarms, retention guarantee, archive time, review/AI taxonomy or MSP denominator. Read-only detail retains capture/source/filter context; raw captures stay in memory and clear when authentication expires. |
| 07: complete event history | Existing source-specific fixed windows, explicit bounded coverage and local History/Agent separation remain. | System source can swallow read failures as an empty list; activity filters after its source limit. Neither contract supplies an immutable, error-explicit complete history cursor. No completeness claim or reconstructed outage history added. |
| 03/04/12/14: effective decisions | Private device policy inputs now offer an explicit hypothetical query with a full TCP/UDP connection tuple to the router's own ACL matcher. Only reported rule ID/type/action and read time cross the boundary. | No query on opening; strict tuple, malformed/missing response, no-match, privacy, pairing and single-flight checks. A null match never means allowed. Cached rules/ipsets, swallowed source read errors and unsupported target types prevent guaranteed enforcement or general effective Ad Block/Safe Search/DAP/MSP state. |
| 11: DDNS publication | Explicit, bounded A/AAAA observations use the FireProxy server's system resolver for the fresh reported hostname only, with independent family failures and hostname/pairing rechecks. Reported policy/WAN configuration and verified narrow edits remain separate. | OS host mappings, cached DNS and split DNS can affect answers. These observations cannot prove authoritative publication, propagation, the intended WAN address or correlated update success. Installed cloud completion is emitted even after a caught check-in failure; no request correlation or authoritative publication receipt exists. |
| 15: active scan management | Reviewed single-host start and explicitly global stop use fresh preflight and expiring one-use review tokens. First scans with no stored history remain possible without treating missing history as global idle. | No automatic submission/retry, per-task cancel alias, arbitrary target or clean-security assertion. Source returns only latest bounded tasks and can skip a start while busy; new matching task observation does not prove operation ownership, and global stop cannot be confirmed from a stopped latest task. |
| 15: recurring schedule | Implemented existing-policy weekly recurrence editor, including deliberate replacement of custom existing cadences. It preserves runtime gate, default target inclusion, VPN inclusion and every other raw policy field. Fresh revision checks bind reported scope inputs, and a local revision epoch prevents replay after ambiguous submissions. | Source min interval is 24 hours; the weekly subset avoids short DST-day intervals. No missing-policy creation, activation, scope editor or arbitrary cron control. Required fields distinguish missing/null from Sunday midnight. Signed/non-ASCII cron fields do not become a recognized weekly schedule. Exact stored readback cannot prove asynchronous CronJob application, future execution or dynamically resolved recipients. |

The already implemented Access, device/switch workspaces, flow snapshots, Smart
Queue, Services, Usage, Controls, Ad Block and Protect input/catalog features retain
their original source-specific limits. Unsupported physical facts, MSP/AI/optimizer
management, native category entitlement and target-level DAP outcomes remain
unavailable rather than guessed.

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
| DDNS system-resolver answers | Implemented observation fallback | Authoritative publication and correlated update success need an authoritative, request-correlated result contract. |
| Single-host scan start and global stop request | Implemented reviewed operations, validated with fakes | Full job management needs an all-task lifecycle feed and request correlation; isolated cancellation needs a target-specific command. |
| Existing-policy weekly recurrence editor | Implemented and verified with synthetic setters | Stored readback cannot prove asynchronous CronJob activation, future execution or a fixed target population. |
| Complete system/activity history | Genuinely blocked by the inspected read contract | An error-explicit, immutable, tie-safe complete cursor or equivalent acquisition contract is required. |
| MSP/AI/optimizer management and target-level DAP outcomes | Genuinely blocked by missing authoritative contracts | Supported entitlement, state, management and outcome schemas must be established; local flags cannot substitute. |

## Validation

Final integrated verification, including recurring schedules:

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

Final source integration was reviewed by the primary agent. The source-supported
implementation backlog from this continuation is committed; the capability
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

All commits remain local. No push or deployment was performed.
