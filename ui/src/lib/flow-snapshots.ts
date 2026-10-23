import { api } from './api'
import { flowHistogram, flowSampleTotals, type FlowRecord } from './flows'

export type SnapshotQuery = { scope: 'network' | 'local'; outcome: 'all' | 'observed' | 'blocked'; device?: string; begin: number; end: number }
export type SnapshotMetadata = {
  id: string; query: SnapshotQuery; captured_at: number; expires_at: number; coverage: 'retained-global-feeds'
  raw_count: number; total_records: number
  feeds: { outcome: string; retained: number; window_count: number; oldest?: number }[]
}
export type SnapshotSummary = { rows: number; blocked: number; blocked_percent?: number; upload?: number; download?: number; upload_rows: number; download_rows: number; histogram: { timestamp: number; count: number }[] }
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
export async function readSnapshot<T>(path: string, signal: AbortSignal): Promise<T> {
  const response = await api(path, { signal })
  if (!response.ok) {
    let reason = ''
    try { reason = (await response.json()).error } catch { /* Unstructured errors stay generic. */ }
    throw new Error(snapshotError(reason))
  }
  return response.json() as Promise<T>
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
