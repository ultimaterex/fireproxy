import { describe, expect, it } from 'vitest'
import { eventCaptureError, eventCaptureResourceKey, eventCursorHistory, isEventCaptureCapabilities, isEventCaptureDetail, isEventCapturePage, savedEventCaptureQuery, type EventCapturePage, type EventCaptureQuery } from './event-snapshots'
const query: EventCaptureQuery = { source: 'system', scope: 'retained' }
export const eventPage = (): EventCapturePage => ({ snapshot: { id: 'a'.repeat(32), query, captured_at: 1700000000000, expires_at: 1700000600000, coverage: 'retained-members', retained_count: 2, window_count: 2, oldest: 1700000000, newest: 1700000000, raw_count: 2, excluded_hidden: 0, total_records: 2 }, filter: '', cursor: '', offset: 0, limit: 25, records: [1, 2].map(index => ({ id: index.toString(16).padStart(64, '0'), timestamp: 1700000000, category: 'state', kind: 'wan_conn', value: index - 1 })), summary: { rows: 2, kinds: [{ category: 'state', kind: 'wan_conn', count: 2 }] } })
describe('frozen event response contracts', () => {
  it('accepts all retained ties with precise membership coverage', () => {
    expect(isEventCapturePage(eventPage(), query)).toBe(true)
    expect(isEventCaptureDetail({ snapshot: eventPage().snapshot, record: eventPage().records[0] }, query, 'a'.repeat(32), '1'.padStart(64, '0'))).toBe(true)
  })
  it('accepts bounded relative lease metadata and preserves old-server compatibility', () => {
    const page = eventPage()
    expect(isEventCapturePage(page, query)).toBe(true)
    page.snapshot.expires_in_ms = 600000
    expect(isEventCapturePage(page, query)).toBe(true)
    page.snapshot.expires_in_ms = 0
    expect(isEventCapturePage(page, query)).toBe(true)
    for (const bad of [-1, 600001, 1.5]) {
      page.snapshot.expires_in_ms = bad
      expect(isEventCapturePage(page, query)).toBe(false)
    }
  })
  it('accepts independent agent and server wall clocks for page and detail', () => {
    const page = eventPage()
    // CapturedAt is sampled on the agent; ExpiresAt is sampled by the server.
    page.snapshot.captured_at = page.snapshot.expires_at + 86_400_000
    page.snapshot.expires_in_ms = 600000
    expect(isEventCapturePage(page, query)).toBe(true)
    expect(isEventCaptureDetail({ snapshot: page.snapshot, record: page.records[0] }, query, page.snapshot.id, page.records[0]!.id)).toBe(true)
    page.snapshot.expires_at = 0
    expect(isEventCapturePage(page, query)).toBe(false)
  })
  it('rejects missing or inconsistent membership, ordering, source and summary counters', () => {
    const edits: ((page: EventCapturePage) => void)[] = [page => { page.snapshot.raw_count++ }, page => { page.snapshot.retained_count++ }, page => { page.snapshot.excluded_hidden++ }, page => { page.summary.kinds[0].count++ }, page => { page.records[1].id = page.records[0].id }, page => { page.records.reverse() }, page => { page.snapshot.query = { source: 'activity', scope: 'retained' } }, page => { page.records[0].actor = 'not system data' }, page => { page.snapshot.coverage = 'complete-history' as never }, page => { page.offset = 1 }, page => { page.next_cursor = 'invented' }]
    for (const edit of edits) { const page = structuredClone(eventPage()); edit(page); expect(isEventCapturePage(page, query)).toBe(false) }
  })
  it('binds paging to frozen identity/filter/cursor/offset rather than raw totals', () => {
    const page = eventPage(); page.filter = 'wan_conn'; page.cursor = 'syntheticCursor'; page.offset = 1; page.records = page.records.slice(1)
    expect(isEventCapturePage(page, query, { id: 'a'.repeat(32), filter: 'wan_conn', cursor: 'syntheticCursor', offset: 1 })).toBe(true)
    expect(isEventCapturePage(page, query)).toBe(false)
    expect(isEventCapturePage(page, query, { id: 'b'.repeat(32), filter: 'wan_conn', cursor: 'syntheticCursor', offset: 1 })).toBe(false)
  })
  it('does not reuse a displayed resource when saved query or page offset changes at the same URL', () => {
    const path = '/v1/event-snapshots/id/page?cursor=same'
    const saved = JSON.stringify(query)
    const key = eventCaptureResourceKey(path, saved, 25)
    expect(eventCaptureResourceKey(path, saved, 25)).toBe(key)
    expect(eventCaptureResourceKey(path, JSON.stringify({ source: 'activity', scope: 'retained' }), 25)).not.toBe(key)
    expect(eventCaptureResourceKey(path, saved, 50)).not.toBe(key)
  })
  it('distinguishes hidden activity members and preserves failed outcome and score/report times', () => {
    const page = eventPage(); const activity: EventCaptureQuery = { source: 'activity', scope: 'retained' }
    page.snapshot.query = activity; page.snapshot.excluded_hidden = 1; page.snapshot.total_records = 1; page.records = [{ id: '1'.padStart(64, '0'), timestamp: 1700000000, reported_timestamp: 1699999999, category: 'cmd', kind: 'policy', success: false }]; page.summary = { rows: 1, kinds: [{ category: 'cmd', kind: 'policy', count: 1 }] }
    expect(isEventCapturePage(page, activity)).toBe(true)
    page.records[0].value = 0; expect(isEventCapturePage(page, activity)).toBe(false)
  })
  it('requires explicit capabilities and never interprets short/error capture as no events', () => {
    const capable = { available: true, reason: 'ready', max_records: 10000, max_window_ms: 31 * 86400000, idle_ttl_seconds: 600 }
    expect(isEventCaptureCapabilities(capable)).toBe(true)
    expect(isEventCaptureCapabilities({ ...capable, reason: 'agent-offline' })).toBe(false)
    expect(isEventCapturePage({ error: 'feeds-unavailable' }, query)).toBe(false)
    expect(eventCaptureError('feeds-unavailable')).toContain('does not establish an empty history')
    expect(eventCaptureError('snapshot-limit')).toContain('no partial capture')
    expect(eventCaptureError('SECRET')).not.toContain('SECRET')
  })
  it('restores only bounded typed queries and opaque cursor history', () => {
    expect(savedEventCaptureQuery(JSON.stringify(query))).toEqual(query)
    expect(savedEventCaptureQuery('{"source":"redis:key","scope":"retained"}')).toBeNull()
    expect(savedEventCaptureQuery('{"source":"system","scope":"retained","begin":1}')).toBeNull()
    expect(eventCursorHistory('["cursor_a","cursor-b"]')).toEqual(['cursor_a', 'cursor-b'])
    expect(eventCursorHistory('["raw key:secret"]')).toEqual([])
  })
})
