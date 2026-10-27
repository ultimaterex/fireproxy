# Agent stored scan task metadata contract

Implemented on `feat/ui-improvements`, 26 October 2026. Validation uses synthetic Redis/WS/HTTP/browser transports; no live Redis, scan/status getter, scan command or router mutation was invoked.

## Authoritative source evidence

Fresh installed source-only inspection identifies release revision `23b41a30bf4ae1d7ef08be01e47cc0238a9176a5`. Preserved excerpt: the external review directory's `epic-review-2026-10-26/installed-scan-metadata-source.txt`. Earlier source mirror revision `1ff5fe524dfc1a8eadf73e078940ab27ad064768` is separate corroborating evidence, not a substitute for the installed inspection.

- Installed `Constants.js` declares `REDIS_KEY_WEAK_PWD_RESULT` as `sys:scan:weak_password`.
- `InternalScanSensor.js:61–64` establishes queued/scanning/complete/stopped. `submitTask:319–332` creates task state, seconds-valued `ts`, pendingHosts map and results array; immediate completion sets `ets`.
- `saveScanTasks:537–540` persists the entire tasks JSON in that hash's `tasks` field. `setLastCompletedScanTs:542–544` stores integer epoch seconds in `lastCompletedScanTs`.
- `_updateRunningStatus:674–676` maintains the independent scalar `weak_password_scan:status`. `checkRunningStatus:679–682` can update it independently of stored task persistence. It is not a trustworthy process-liveness probe.
- The getter `getScanResult:555–579` can update running status when tasks are absent/empty, so this implementation does not invoke it. Normal init's `HostManager.weakPasswordDataForInit` reduces the persisted map to the latest task and bounds results; the agent path reads the original stored map instead.
- Cleanup at `InternalScanSensor:505–524` removes older nonactive tasks and tasks with old end times. Capturing the whole current map does not recover complete historical jobs or establish retention guarantees.
- Source task-key construction associates host requests with their target key and prefixes scheduled/network/group requests. Only a validated six-byte MAC may cross as a device identity. Other raw keys and pending/result target identities never cross the DTO boundary.

## Acquisition and transport

The new agent advertises `scan_tasks_v1`; old/offline agents return an explicit unavailable/upgrade-required state. Typed `scan_tasks.read`/`scan_tasks.result` frames correlate a random request ID to one connection generation. One request per agent/source is permitted, source reads have an eight-second deadline, and disconnected/replaced/late replies cannot satisfy a newer request. Reply frames are bounded to 2 MiB with write deadlines.

The Redis adapter executes one fixed read-only Lua script over exactly `sys:scan:weak_password` and `weak_password_scan:status`. Commands are restricted to EXISTS/HEXISTS/HSTRLEN/HGET/STRLEN/GET. HSTRLEN is checked before HGET: a tasks value above 2 MiB is not fetched. Task JSON, independent scalar status and last-completed metadata are observed atomically. This prevents a size-check/read race; it does not make the producer's separately saved fields mutually consistent.

No caller may supply a Redis key, script, filter, mutation or arbitrary command. HTTP exposes only authenticated GET `/v1/agent/scan-tasks/capabilities` and `/v1/agent/scan-tasks`; both reject query parameters and send no-store. Errors are allowlisted, with no raw Redis error text. The read response is `{snapshot,generation}` and is checked again against current agent generation before HTTP delivery.

## DTO and completeness

Snapshot source is `agent_redis_stored_tasks`, coverage `all_stored_task_metadata`. It includes agent capture time in milliseconds, hash/field presence, original source-byte length, overflow, optional task-row count, sanitized tasks, invalid/omitted counts, task completeness, independent scalar-status presence/value, optional last-completed seconds and invalid metadata count.

Each task contains a stable SHA256 reference derived from source key and task start, a source-established scope kind, optional validated MAC, state, start/end seconds and optional pending-host/result-row counts. Stable references survive state transitions; reusing a source key at a new task start produces a different reference. No credentials, finding values, raw task keys, raw non-MAC target identities, banners or error strings leave the agent.

`tasks_complete` means every row in the currently persisted tasks field was acquired and normalized within limits. A missing field differs from explicit `{}`; malformed JSON/duplicate task keys are errors. Invalid rows and the 2,048-task bound produce explicit omissions and incomplete coverage. A byte-overflow reply has unknown task-row count and no acquired tasks. Missing/capped/malformed data never becomes a known-empty inventory. Unknown or malformed global status/last-completed metadata stays separate from task completeness.

The private UI requests capture only on explicit action, retains prior observations with failure labels, supports state/search/paging and inline task details, and unmounts identities/capture controls in anonymity mode. Current catalog names are current labels, not historical scope proof.

## Limits retained

This is persisted metadata, not scanner-process health, a complete retained history, a complete target plan, operation ownership or physical controller attestation. A complete empty task map does not prove global idle or successful cancellation; a stored complete state or zero result rows is not a clean-security assertion. This path does not upgrade the manual global-stop outcome to confirmed success. Stronger operational decisions require independent identity, freshness and process/result correlation contracts.

## Verification

Model regressions cover full multi-task inventories, credentials/raw-key exclusion, missing/empty/JSON/duplicate/invalid/overflow bounds, independent metadata, stable/reused task references, cancellation/error sanitization and forged completeness. Fake RESP checks one exact fixed script/key set, the byte guard and read-only command allowlist. WS tests cover deadline/capability/busy/correlation/cancel/late/replacement and malformed readback. HTTP tests cover no-store, strict queries, no write route, auth and explicit error/generation failures. UI parser/presentation tests and fully intercepted browser coverage validate explicit acquisition, paging/filter/detail, errors/upgrade/stale data, missing/empty/overflow/invalid rows, five widths and anonymous unmount. Browser APIs are intercepted, all writes denied and external requests blocked. Exact run results are retained in the external review evidence directory.

## Captured identity boundary

Upgraded agents now include an optional reported identifier observation in the
same atomic source acquisition. The server strips raw identity/digest metadata
and returns only `capture_binding`: match, mismatch or unknown against its pairing
identity read before and rechecked after acquisition. Old agents remain unknown.
This is reported equality at capture, not physical attestation, process liveness
or operation ownership. Event-cache page/all/detail reads invalidate when the
controller pairing token changes. See [the identity contract](REPORTED-SOURCE-IDENTITY-CONTRACT.md#atomic-captured-source-comparison).
