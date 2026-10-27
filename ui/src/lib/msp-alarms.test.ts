import { describe, expect, it } from 'vitest'
import { isMSPCapture, mspBreakdown, mspTypeName, type MSPCapture } from './msp-alarms'
export const mspFixture: MSPCapture = { source: 'msp_paginated_alarms', coverage: 'cursor_traversal_only', period: '24h', state: 'active', begin: 1799913600, end: 1800000000, alarms: [], pages: 1, source_rows: 0, duplicate_rows: 0, traversal_complete: true, started_at: '2027-01-15T08:00:00Z', read_at: '2027-01-15T08:00:01Z', max_records: 10000, max_pages: 20 }
describe('MSP capture validation', () => {
  it('counts only captured rows by numeric type and UTC day', () => {
    const rows = [{ aid: 1, type_code: 5, timestamp: 1799999999, message: '' }, { aid: 2, type_code: 99, timestamp: 1799999999, message: '' }, { aid: 3, type_code: 5, timestamp: 1799913599, message: '' }]
    expect(mspTypeName(5)).toBe('New Device'); expect(mspTypeName(99)).toBe('Unknown type 99')
    const summary = mspBreakdown(rows)
    expect(summary.types).toEqual([[5, 2], [99, 1]]); expect(summary.days).toHaveLength(2)
    expect(summary.days.reduce((sum, day) => sum + day[1], 0)).toBe(3)
  })
  it('distinguishes a finished empty traversal from typed partial failure', () => {
    expect(isMSPCapture(mspFixture, '24h', 'active')).toBe(true)
    expect(isMSPCapture({ ...mspFixture, pages: 0, traversal_complete: false, failure_reason: 'source-auth-denied' }, '24h', 'active')).toBe(true)
    for (const change of [{ source: 'router' }, { pages: 0 }, { state: 'archived' }, { source_rows: 1 }, { failure_reason: 'raw secret' }, { traversal_complete: false }, { end: Infinity }]) expect(isMSPCapture({ ...mspFixture, ...change }, '24h', 'active')).toBe(false)
  })
  it('rejects contradictory status, duplicated identities and out of interval rows', () => {
    const row = { aid: 1, type_code: 1, timestamp: 1799999999, message: 'synthetic' }
    expect(isMSPCapture({ ...mspFixture, alarms: [row], source_rows: 1 }, '24h', 'active')).toBe(true)
    for (const rows of [[{ ...row, reported_status: 2 }], [row, row], [{ ...row, timestamp: mspFixture.end }], [{ ...row, type_code: NaN }]]) expect(isMSPCapture({ ...mspFixture, alarms: rows, source_rows: rows.length }, '24h', 'active')).toBe(false)
  })
})
