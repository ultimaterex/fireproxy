# Optional MSP alarm capture contract

The bundled Compose files pass both optional settings to the server. Supply the
token as a regular file through a read-only mount in a deployment-specific
override; no token mount is configured by default. The server container runs as
`nobody`, so its file permissions must permit that user to read the file.

Sources: [MSP Alarm API](https://docs.firewalla.net/api-reference/alarm/), [search and pagination](https://docs.firewalla.net/api-reference/search/), [alarm data model](https://docs.firewalla.net/data-models/alarm/), inspected 2026-10-26. These document GET `/v2/alarms`, Token PAT authentication, cursor pagination with at most 500 results per page, box/status/time queries, numeric alarm types and statuses. The response `count` is a page count, not a period total. Last-page absent or null `next_cursor` terminates traversal. Numeric row status is optional in this adapter because the documented list example omits it; if reported it must agree with the query's active/archived filter. No review or AI/optimizer semantics are inferred.

## Configuration and boundaries

Disabled by default. The server accepts only an administrator-configured HTTPS origin (`FIREWALLA_MSP_BASE_URL`) and a private regular PAT file (`FIREWALLA_MSP_TOKEN_FILE`). Constructor/configuration makes no network or token-file read. Explicit capture reads a bounded file, rejects symlinks/nonregular files before opening, then rechecks the open file. Token contents are never returned or logged. No user-supplied origin, token, query, box identifier or arbitrary URL is accepted. Redirects are not followed, including same-origin redirects. HTTP transport is owned by this adapter; authorization is sent only to the fixed configured origin and `/v2/alarms`.

GET `/v1/fw-app/alarms/msp?period=24h|7d|30d&state=active|archived` performs an explicit read-only capture. Time is a fixed half-open event interval ending when capture starts. The box UUID comes from the current encrypted pairing credentials. Provider generation, pairing generation and current UUID are checked again after traversal; changed identity discards every row. API errors contain only allowlisted codes and validated typed partial results. Upstream authentication failures become source errors (HTTP 502), never browser-authentication HTTP 401.

Capture is bounded to 20 pages, 10,000 unique rows, 30 seconds overall, 9 seconds per request, 2 MiB per response and 16 MiB total. Header/body/file limits also apply. There are no retries or writes. Count mismatches, malformed records, contradictory status, wrong box/out-of-interval records, repeated cursors and changed duplicate IDs fail explicitly. Identical duplicate IDs are removed and counted. Unknown positive numeric type codes remain visible. Only selected IDs, type, message, event timestamp, optional reported status and validated device MAC/IP/name are exposed; credentials, raw records, arbitrary nested fields and box identifiers are withheld.

## Meaning of results

`traversal_complete` means this bounded cursor traversal reached a documented termination. It does not establish a stable snapshot, upstream retention completeness, the period's original alarm population, archive time, review status, AI decisions or optimizer denominators. Records may change while pages are acquired. Failure returns an explicitly partial validated prefix when available; missing rows are unknown. Known-empty cursor traversal is qualified by the same limits. No count updates the separate active alarm bell.

The UI requests nothing automatically; users choose interval and status and capture explicitly. It provides captured-only type counts, UTC event-day bins and matching filters/search/paging/details. These summaries never imply period totals. Anonymous mode unmounts this private capture. A pairing-invalidating response clears prior rows; transient source failures retain the earlier labelled capture. Data is held in component memory, not persisted.

## Verification

All verification uses synthetic local data and fake HTTP transports. Provider tests cover fixed query/auth/origin, 501 tied-time rows across pages, page-count validation, status/scope checks, duplicate delivery/conflict, loops, page/body bounds, redirects, source auth/rate errors, token/configuration failures, cancellation and forged typed metadata. Service tests cover paired UUID binding and pairing/provider/UUID changes during capture. UI unit tests cover validation, source limits and summaries; strict intercepted browser tests cover explicit/single-flight reads, paging/filter/detail, source failures/partial/empty, pairing invalidation, anonymous unmount and widths 320–1280. Unknown API writes are denied and external requests blocked. No real MSP token, endpoint or router operation was used.
