import { describe, expect, it } from 'vitest'
import { createAnon } from './anonymity'
import { displayedFlows, type FlowRecord } from './flows'
import { cursorHistory, matchesSnapshot, snapshotError, summarizeSnapshot } from './flow-snapshots'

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
