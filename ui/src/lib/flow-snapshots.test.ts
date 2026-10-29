import { afterEach, describe, expect, it, vi } from 'vitest'
import { createAnon } from './anonymity'
import { displayedFlows, type FlowRecord } from './flows'
import { cursorHistory, isSnapshotResponse, matchesSnapshot, readSnapshot, snapshotError, snapshotResourceKey, summarizeSnapshot } from './flow-snapshots'

describe('frozen snapshot display semantics', () => {
  const rows: FlowRecord[] = [{ id: 'a', timestamp: 1700000000, outcome: 'observed', device_ip: '192.0.2.1', peer_name: 'private.example', protocol: 'tcp', upload: 0, download: 25 }, { id: 'b', timestamp: 1700000000, outcome: 'blocked' }]
  it('searches displayed anonymous identities without matching hidden source names', () => {
    const shown = displayedFlows(rows, createAnon('synthetic-snapshot'))
    expect(shown.filter(row => matchesSnapshot(row, 'private.example'))).toHaveLength(0)
    expect(shown.filter(row => matchesSnapshot(row, shown[0]!.device_ip!))).toHaveLength(1)
    expect(shown.filter(row => matchesSnapshot(row, 'peer hidden'))).toHaveLength(1)
  })
  it('keeps the denominator and unknown counters honest across the frozen population', () => {
    const summary = summarizeSnapshot(rows, 'all')
    expect(summary).toMatchObject({ rows: 2, blocked: 1, blocked_percent: 50, upload: 0, download: 25, upload_rows: 1, download_rows: 1 })
    expect(summary.histogram).toHaveLength(1)
    expect(summary.histogram[0]!.count).toBe(2)
    expect(summarizeSnapshot([rows[1]!], 'blocked').upload).toBeUndefined()
    expect(summarizeSnapshot([rows[1]!], 'blocked').blocked_percent).toBeUndefined()
    expect(summarizeSnapshot([], 'all').blocked_percent).toBeUndefined()
    expect(summarizeSnapshot([{ ...rows[0]!, upload: Number.MAX_SAFE_INTEGER }, { ...rows[0]!, upload: 1 }], 'all').upload).toBeUndefined()
  })
  it('keeps expiry and incomplete captures actionable without source error leakage', () => {
    expect(snapshotError('snapshot-expired')).toContain('new snapshot')
    expect(snapshotError('snapshot-limit')).toContain('shorter window')
    expect(snapshotError('feeds-unavailable')).toContain('No partial snapshot')
    expect(snapshotError('secret Redis host')).not.toContain('secret')
    expect(cursorHistory('["a","b"]')).toEqual(['a', 'b'])
    expect(cursorHistory('[42]')).toEqual([])
  })
})

describe('snapshot response identity', () => {
  afterEach(() => vi.unstubAllGlobals())
  const query = { scope: 'network' as const, outcome: 'all' as const, device: 'AA:BB:CC:DD:EE:FF', begin: 1700000000000, end: 1700000900000 }
  const record = { id: 'a'.repeat(64), timestamp: 1700000001, outcome: 'observed', device: query.device }
  const snapshot = { id: 'b'.repeat(32), query, captured_at: 1700000900000, expires_at: 1700001500000, coverage: 'retained-global-feeds', raw_count: 1, total_records: 1, feeds: [{ outcome: 'observed', retained: 1, window_count: 1, oldest: 1700000001 }, { outcome: 'blocked', retained: 1, window_count: 0, oldest: 1699990000 }] }
  const summary = { rows: 1, blocked: 0, upload_rows: 0, download_rows: 0, histogram: [{ timestamp: 1699999200, count: 1, upload_rows: 0, download_rows: 0 }] }
  const page = { snapshot, records: [record], filter: '', cursor: '', offset: 0, limit: 25, summary }
  it('accepts real-contract page, all and detail shapes including omitted optional counters', () => {
    expect(isSnapshotResponse(page, { mode: 'page', query: { ...query, device: 'aa-bb-cc-dd-ee-ff' } })).toBe(true)
    expect(isSnapshotResponse({ snapshot, records: [record] }, { mode: 'all', id: snapshot.id })).toBe(true)
    expect(isSnapshotResponse({ snapshot, record }, { mode: 'detail', id: snapshot.id, recordID: record.id, query })).toBe(true)
  })
  it('accepts agent capture time later than server lease expiry', () => {
    const independentClocks = { ...snapshot, captured_at: snapshot.expires_at + 86_400_000, expires_in_ms: 600000 }
    expect(isSnapshotResponse({ ...page, snapshot: independentClocks }, { mode: 'page', query })).toBe(true)
    expect(isSnapshotResponse({ snapshot: independentClocks, record }, { mode: 'detail', id: snapshot.id, recordID: record.id, query })).toBe(true)
  })
  it('rejects wrong capture query, stale snapshot or cursor and wrong detail identity', () => {
    expect(isSnapshotResponse(page, { mode: 'page', query: { ...query, end: query.end + 1 } })).toBe(false)
    expect(isSnapshotResponse(page, { mode: 'page', id: 'c'.repeat(32) })).toBe(false)
    expect(isSnapshotResponse(page, { mode: 'page', filter: 'tcp' })).toBe(false)
    expect(isSnapshotResponse(page, { mode: 'page', cursor: 'other' })).toBe(false)
    expect(isSnapshotResponse({ snapshot, record }, { mode: 'detail', recordID: 'c'.repeat(64) })).toBe(false)
  })
  it('does not reuse a validated detail when its expected frozen query changes at the same URL', () => {
    const path = `/v1/flows/snapshots/${snapshot.id}/records/${record.id}`
    const first = JSON.stringify({ mode: 'detail', id: snapshot.id, recordID: record.id, query })
    const changed = JSON.stringify({ mode: 'detail', id: snapshot.id, recordID: record.id, query: { ...query, end: query.end + 1 } })
    expect(snapshotResourceKey(path, first)).not.toBe(snapshotResourceKey(path, changed))
    expect(isSnapshotResponse({ snapshot, record }, JSON.parse(changed))).toBe(false)
  })
  it('rejects malformed or partial successful payloads instead of accepting an empty observation', () => {
    expect(isSnapshotResponse({ ...page, snapshot: { ...snapshot, expires_in_ms: 600000 } }, { mode: 'page' })).toBe(true)
    expect(isSnapshotResponse({ ...page, snapshot: { ...snapshot, expires_in_ms: -1 } }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ ...page, snapshot: { ...snapshot, expires_in_ms: 600001 } }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ ...page, summary: {} }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ ...page, summary: { ...summary, rows: 0, histogram: [] } }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ ...page, next_cursor: 'unexpected' }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ ...page, summary: { ...summary, histogram: [] } }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ snapshot, records: [] }, { mode: 'all' })).toBe(false)
    expect(isSnapshotResponse({ ...page, records: [{ ...record, timestamp: 1 }] }, { mode: 'page' })).toBe(false)
    expect(isSnapshotResponse({ ...page, records: [null] }, { mode: 'page' })).toBe(false)
  })
  it('surfaces wrong capture identity and invalid JSON as generic read failures', async () => {
    const signal = new AbortController().signal
    vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(new Response(JSON.stringify(page), { status: 200 })).mockResolvedValueOnce(new Response('private.example is not JSON', { status: 200 })))
    await expect(readSnapshot('/capture', signal, { mode: 'page', query: { ...query, end: query.end + 1 } })).rejects.toThrow('The snapshot could not be read.')
    await expect(readSnapshot('/capture', signal, { mode: 'page', query })).rejects.toThrow('The snapshot could not be read.')
  })
})
