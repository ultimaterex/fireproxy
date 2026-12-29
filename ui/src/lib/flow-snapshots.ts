import { api } from './api'
import { flowHistogram, flowSampleTotals, isFlowView, type FlowRecord, type FlowBucket } from './flows'

export type SnapshotQuery = { scope: 'network' | 'local'; outcome: 'all' | 'observed' | 'blocked'; device?: string; begin: number; end: number }
export type SnapshotMetadata = {
  id: string; query: SnapshotQuery; captured_at: number; expires_at: number; expires_in_ms?: number; coverage: 'retained-global-feeds'
  raw_count: number; total_records: number
  feeds: { outcome: string; retained: number; window_count: number; oldest?: number }[]
}
export type SnapshotSummary = { rows: number; blocked: number; blocked_percent?: number; upload?: number; download?: number; upload_rows: number; download_rows: number; histogram: FlowBucket[] }
export type SnapshotPage = { snapshot: SnapshotMetadata; records: FlowRecord[]; filter: string; cursor: string; next_cursor?: string; offset: number; limit: number; summary: SnapshotSummary }
export type SnapshotAll = { snapshot: SnapshotMetadata; records: FlowRecord[] }
export type SnapshotDetail = { snapshot: SnapshotMetadata; record: FlowRecord }

export function snapshotError(reason: string): string {
  switch (reason) {
    case 'snapshot-limit': return 'This window exceeds the capture limit. Choose a shorter window and capture again.'
    case 'snapshot-expired': return 'This snapshot expired or was evicted. Capture a new snapshot to continue.'
    case 'source-changed': return 'The agent reconnected. Capture a new snapshot to continue.'
    case 'agent-upgrade-required': return 'This agent needs the retained snapshot capability before it can capture flows.'
    case 'agent-offline': return 'The agent is offline. Existing snapshots may remain readable until they expire.'
    case 'snapshot-busy': return 'Another capture is running. Try again after it finishes.'
    case 'snapshot-timeout': return 'The capture timed out. Try a shorter window.'
    case 'feeds-unavailable': return 'A required retained feed is unavailable. No partial snapshot was returned.'
    case 'invalid-query-or-cursor': return 'The snapshot query or page is invalid. Clear the search or capture a new snapshot.'
    default: return 'The snapshot could not be read. No partial result is shown.'
  }
}
type ExpectedSnapshot = { mode: 'page' | 'all' | 'detail'; id?: string; query?: SnapshotQuery; filter?: string; cursor?: string; recordID?: string }

export function snapshotResourceKey(path: string, expectedRead: string): string {
  return JSON.stringify([path, expectedRead])
}

// A successful HTTP status does not establish that the returned frozen set is
// the one requested. Reject inconsistent responses before storing an ID or
// displaying records, keeping partial/malformed data out of the view.
export function isSnapshotResponse(value: unknown, expected: ExpectedSnapshot): boolean {
  if (!value || typeof value !== 'object') return false
  const body = value as Record<string, unknown>
  if (!body.snapshot || typeof body.snapshot !== 'object') return false
  const meta = body.snapshot as SnapshotMetadata
  const q = meta.query
  const nonnegative = (n: unknown) => typeof n === 'number' && Number.isSafeInteger(n) && n >= 0
  if (!/^[a-f0-9]{32}$/.test(meta.id) || expected.id && meta.id !== expected.id || meta.coverage !== 'retained-global-feeds' ||
      !q || !['network', 'local'].includes(q.scope) || !['all', 'observed', 'blocked'].includes(q.outcome) ||
      !Number.isSafeInteger(q.begin) || !Number.isSafeInteger(q.end) || q.begin <= 0 || q.end <= q.begin ||
      q.end - q.begin > 86400000 || (q.device !== undefined && typeof q.device !== 'string') ||
      !nonnegative(meta.captured_at) || !nonnegative(meta.expires_at) || !nonnegative(meta.raw_count) || !nonnegative(meta.total_records) ||
      (meta.expires_in_ms !== undefined && (!nonnegative(meta.expires_in_ms) || meta.expires_in_ms > 600000)) ||
      meta.raw_count > 10000 || meta.total_records > meta.raw_count || !Array.isArray(meta.feeds) || meta.feeds.length < 1 || meta.feeds.length > 2 ||
      !meta.feeds.every(feed => feed && ['observed', 'blocked'].includes(feed.outcome) && nonnegative(feed.retained) && nonnegative(feed.window_count) && feed.window_count <= feed.retained && (feed.oldest === undefined || typeof feed.oldest === 'number' && Number.isFinite(feed.oldest) && feed.oldest > 0))) return false
  const wanted = expected.query
  if (wanted && (q.scope !== wanted.scope || q.outcome !== wanted.outcome || (q.device ?? '') !== (wanted.device ?? '').toUpperCase().replaceAll('-', ':') || q.begin !== wanted.begin || q.end !== wanted.end)) return false
  const recordValid = (row: unknown) => isFlowView({ scope: q.scope, outcome: q.outcome, device: q.device ?? '', begin: q.begin, end: q.end, limit: 1, coverage: 'returned-records', records: [row] }, { ...q, device: q.device ?? '' }) && (row as FlowRecord).outcome !== 'unknown'
  if (expected.mode === 'detail') return !!body.record && recordValid(body.record) && (body.record as FlowRecord).id === expected.recordID
  if (!Array.isArray(body.records) || body.records.length > meta.total_records || !body.records.every(recordValid)) return false
  if (new Set(body.records.map(row => (row as FlowRecord).id)).size !== body.records.length) return false
  if (expected.mode === 'all') return body.records.length === meta.total_records
  const summary = body.summary as SnapshotSummary | undefined
  if (body.filter !== (expected.filter ?? '') || body.cursor !== (expected.cursor ?? '') || body.limit !== 25 ||
      !nonnegative(body.offset) || (body.offset as number) + body.records.length > meta.total_records || body.records.length > 25 ||
      (body.next_cursor !== undefined && typeof body.next_cursor !== 'string') || !summary ||
      !nonnegative(summary.rows) || summary.rows > meta.total_records || !nonnegative(summary.blocked) || summary.blocked > summary.rows ||
      !nonnegative(summary.upload_rows) || summary.upload_rows > summary.rows || !nonnegative(summary.download_rows) || summary.download_rows > summary.rows ||
      !Array.isArray(summary.histogram) || !summary.histogram.every(bin => bin && typeof bin.timestamp === 'number' && Number.isFinite(bin.timestamp) && nonnegative(bin.count) &&
        [bin.upload, bin.download].every(n => n === undefined || typeof n === 'number' && Number.isFinite(n) && n >= 0) &&
        [bin.upload_rows, bin.download_rows].every(n => n === undefined || nonnegative(n)))) return false
  const offset = body.offset as number
  if (offset > summary.rows || body.records.length !== Math.min(25, summary.rows - offset) ||
      Boolean(body.next_cursor) !== (offset + body.records.length < summary.rows) ||
      summary.histogram.reduce((total, bin) => total + bin.count, 0) !== summary.rows) return false
  return [summary.upload, summary.download, summary.blocked_percent].every(n => n === undefined || typeof n === 'number' && Number.isFinite(n) && n >= 0)
}

export async function readSnapshot<T>(path: string, signal: AbortSignal, expected: ExpectedSnapshot): Promise<T> {
  const response = await api(path, { signal })
  if (!response.ok) {
    let reason = ''
    try { reason = (await response.json()).error } catch { /* Unstructured errors stay generic. */ }
    throw new Error(snapshotError(reason))
  }
  let value: unknown
  try { value = await response.json() } catch { throw new Error(snapshotError('invalid-response')) }
  if (!isSnapshotResponse(value, expected)) throw new Error(snapshotError('invalid-response'))
  return value as T
}
export function matchesSnapshot(row: FlowRecord, query: string): boolean {
  const filter = query.trim().toLowerCase()
  return !filter || [row.device, row.device_ip, row.peer, row.peer_name, row.peer_device, row.protocol, row.direction, row.rule, row.reason].some(value => value?.toLowerCase().includes(filter))
}
export function summarizeSnapshot(records: FlowRecord[], outcome: string): SnapshotSummary {
  const totals = flowSampleTotals(records)
  const safe = (n: number | undefined) => n != null && Number.isFinite(n) && n <= Number.MAX_SAFE_INTEGER ? n : undefined
  return { rows: totals.rows, blocked: totals.blocked, blocked_percent: outcome === 'all' && totals.rows ? 100 * totals.blocked / totals.rows : undefined,
    upload: safe(totals.upload), download: safe(totals.download), upload_rows: totals.uploadRows, download_rows: totals.downloadRows, histogram: flowHistogram(records) }
}
export function cursorHistory(raw: string): string[] {
  try {
    const value: unknown = JSON.parse(raw)
    return Array.isArray(value) && value.length <= 1000 && value.every(item => typeof item === 'string' && item.length <= 4096) ? value : []
  } catch { return [] }
}
