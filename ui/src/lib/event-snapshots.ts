import { isCaptureBinding, type CaptureBinding } from './capture-binding'
export type EventCaptureQuery = { source: 'system' | 'activity'; scope: 'retained' | 'window'; begin?: number; end?: number }
export type FrozenEvent = { id: string; timestamp: number; reported_timestamp?: number; category: string; kind: string; target?: string; actor?: string; value?: number; previous?: number; success?: boolean }
export type EventCaptureMetadata = { capture_binding?: CaptureBinding; id: string; query: EventCaptureQuery; captured_at: number; expires_at: number; expires_in_ms?: number; coverage: 'retained-members'; retained_count: number; window_count: number; oldest: number; newest: number; raw_count: number; excluded_hidden: number; total_records: number }
export type EventCapturePage = { snapshot: EventCaptureMetadata; filter: string; cursor: string; offset: number; limit: number; next_cursor?: string; records: FrozenEvent[]; summary: { rows: number; kinds: { category: string; kind: string; count: number }[] } }
export type EventCaptureDetail = { snapshot: EventCaptureMetadata; record: FrozenEvent }
export type EventCaptureCapabilities = { available: boolean; reason: 'ready' | 'agent-offline' | 'agent-upgrade-required'; max_records: number; max_window_ms: number; idle_ttl_seconds: number }
const count = (value: unknown): value is number => Number.isSafeInteger(value) && (value as number) >= 0
const stamp = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value) && value > 0 && value < 253402300800
const text = (value: unknown): value is string => typeof value === 'string' && Array.from(value).length <= 256 && Array.from(value).every(character => { const point = character.codePointAt(0)!; return point >= 32 && (point < 127 || point > 159) })
const hex = (value: unknown, length: number): value is string => typeof value === 'string' && value.length === length && /^[a-f0-9]+$/.test(value)
export function isEventCaptureQuery(value: unknown): value is EventCaptureQuery {
  if (!value || typeof value !== 'object') return false
  const query = value as EventCaptureQuery
  if (query.source !== 'system' && query.source !== 'activity') return false
  return query.scope === 'retained' ? query.begin === undefined && query.end === undefined : query.scope === 'window' && count(query.begin) && count(query.end) && query.begin > 0 && query.end > query.begin && query.end - query.begin <= 31 * 86400000
}
export function sameEventCaptureQuery(a: EventCaptureQuery, b: EventCaptureQuery) { return a.source === b.source && a.scope === b.scope && a.begin === b.begin && a.end === b.end }
// The request URL does not contain the saved query or expected page offset.
// A response validated for one selection must not be shown for another.
export function eventCaptureResourceKey(path: string, savedQuery: string, offset: number): string { return JSON.stringify([path, savedQuery, offset]) }
export function savedEventCaptureQuery(value: string): EventCaptureQuery | null { try { const query: unknown = JSON.parse(value); return isEventCaptureQuery(query) ? query : null } catch { return null } }
export function isEventCaptureCapabilities(value: unknown): value is EventCaptureCapabilities {
  if (!value || typeof value !== 'object') return false
  const v = value as EventCaptureCapabilities
  return typeof v.available === 'boolean' && ['ready', 'agent-offline', 'agent-upgrade-required'].includes(v.reason) && v.available === (v.reason === 'ready') && v.max_records === 10000 && v.max_window_ms === 31 * 86400000 && v.idle_ttl_seconds === 600
}
function metadata(value: unknown, query: EventCaptureQuery, id?: string): value is EventCaptureMetadata {
  if (!value || typeof value !== 'object') return false
  const v = value as EventCaptureMetadata
  return !('source_identity' in v) && (v.capture_binding === undefined || isCaptureBinding(v.capture_binding)) && hex(v.id, 32) && (!id || v.id === id) && isEventCaptureQuery(v.query) && sameEventCaptureQuery(v.query, query)
    // Capture and cache expiry originate on different hosts; their wall clocks
    // cannot establish an ordering even when both timestamps are valid.
    && v.coverage === 'retained-members' && count(v.captured_at) && v.captured_at > 0 && count(v.expires_at) && v.expires_at > 0
    && (v.expires_in_ms === undefined || count(v.expires_in_ms) && v.expires_in_ms <= 600000)
    && count(v.retained_count) && v.retained_count > 0 && count(v.window_count) && v.window_count <= 10000 && v.window_count <= v.retained_count
    && count(v.raw_count) && v.raw_count === v.window_count && count(v.excluded_hidden) && count(v.total_records) && v.total_records + v.excluded_hidden === v.raw_count
    && (query.scope !== 'retained' || v.window_count === v.retained_count) && (query.source !== 'system' || v.excluded_hidden === 0)
    && stamp(v.oldest) && stamp(v.newest) && v.oldest <= v.newest
}
function record(value: unknown, snapshot: EventCaptureMetadata): value is FrozenEvent {
  if (!value || typeof value !== 'object') return false
  const row = value as FrozenEvent
  return hex(row.id, 64) && stamp(row.timestamp) && row.timestamp >= snapshot.oldest && row.timestamp <= snapshot.newest
    && (snapshot.query.scope !== 'window' || row.timestamp * 1000 >= snapshot.query.begin! && row.timestamp * 1000 <= snapshot.query.end!)
    && (row.reported_timestamp === undefined || stamp(row.reported_timestamp)) && text(row.category) && !!row.category && text(row.kind) && !!row.kind
    && [row.target, row.actor].every(value => value === undefined || text(value))
    && [row.value, row.previous].every(value => value === undefined || typeof value === 'number' && Number.isFinite(value) && Math.abs(value) <= Number.MAX_SAFE_INTEGER)
    && (row.success === undefined || typeof row.success === 'boolean')
    && (snapshot.query.source !== 'system' || !row.actor && row.success === undefined)
    && (snapshot.query.source !== 'activity' || row.value === undefined && row.previous === undefined)
}
export function isEventCapturePage(value: unknown, query: EventCaptureQuery, expected: { id?: string; filter?: string; cursor?: string; offset?: number; limit?: number } = {}): value is EventCapturePage {
  if (!value || typeof value !== 'object') return false
  const page = value as EventCapturePage
  if (!metadata(page.snapshot, query, expected.id) || page.filter !== (expected.filter ?? '') || page.cursor !== (expected.cursor ?? '') || !count(page.offset) || page.offset !== (expected.offset ?? 0) || page.limit !== (expected.limit ?? 25) || !Array.isArray(page.records) || !page.summary || !count(page.summary.rows) || page.summary.rows > page.snapshot.total_records || !Array.isArray(page.summary.kinds)) return false
  if (page.offset > page.summary.rows || page.records.length !== Math.min(page.limit, page.summary.rows - page.offset)) return false
  if (page.next_cursor !== undefined && (typeof page.next_cursor !== 'string' || !/^[a-zA-Z0-9_-]{1,128}$/.test(page.next_cursor))) return false
  if (!!page.next_cursor !== (page.offset + page.records.length < page.summary.rows)) return false
  const ids = new Set<string>()
  if (!page.records.every((row, index) => {
    if (!record(row, page.snapshot) || ids.has(row.id)) return false
    ids.add(row.id)
    const previous = page.records[index - 1]
    return !previous || previous.timestamp > row.timestamp || previous.timestamp === row.timestamp && previous.id < row.id
  })) return false
  const kinds = new Set<string>()
  return page.summary.kinds.every(row => {
    if (!row || !text(row.category) || !row.category || !text(row.kind) || !row.kind || !count(row.count) || row.count < 1) return false
    const key = JSON.stringify([row.category, row.kind]); if (kinds.has(key)) return false; kinds.add(key); return true
  }) && page.summary.kinds.reduce((sum, row) => sum + row.count, 0) === page.summary.rows
}
export function isEventCaptureDetail(value: unknown, query: EventCaptureQuery, id: string, recordID: string): value is EventCaptureDetail {
  if (!value || typeof value !== 'object') return false
  const detail = value as EventCaptureDetail
  return metadata(detail.snapshot, query, id) && record(detail.record, detail.snapshot) && detail.record.id === recordID
}
export function eventCaptureError(reason: unknown): string {
  switch (reason) {
    case 'snapshot-limit': return 'Retained events exceed the capture bound. Select a shorter time window; no partial capture was accepted.'
    case 'agent-upgrade-required': return 'This agent does not advertise retained event snapshots. Use returned records or upgrade the agent separately.'
    case 'agent-offline': return 'The agent is offline. Existing captures remain historical observations.'
    case 'snapshot-expired': case 'source-changed': return 'The capture expired or its agent connection or paired controller changed. Capture again explicitly.'
    case 'feeds-unavailable': return 'The retained event source is absent or could not be read. This does not establish an empty history.'
    case 'snapshot-timeout': return 'Retained event capture timed out. No complete capture was accepted.'
    case 'snapshot-busy': return 'Another retained event capture is in progress.'
    default: return 'Retained event coverage could not be verified. No complete capture was accepted.'
  }
}
export function eventCursorHistory(value: string): string[] { try { const history: unknown = JSON.parse(value); return Array.isArray(history) && history.length <= 400 && history.every(cursor => typeof cursor === 'string' && /^[a-zA-Z0-9_-]{1,128}$/.test(cursor)) ? history : [] } catch { return [] } }
