import { describe, expect, it } from 'vitest'
import { anonymizeDevices, createAnon } from './anonymity'
import { dapCatalogSummary, reportedDAPCounts } from './device-dap'
import type { Device } from './types'

describe('reported DAP catalog', () => {
  const devices: Device[] = [{ mac: '02:00:00:00:00:01', name: 'One', dap: { status: 'learning', learned: 0, trusted: 0, blocked: 0, count_coverage: { learned: true, trusted: false, blocked: false } } }, { mac: '02:00:00:00:00:02', name: 'Two', dap: { status: 'active', learned: 2, trusted: 3, blocked: 1, count_coverage: { learned: true, trusted: true, blocked: true } } }, { mac: '02:00:00:00:00:03', name: 'Missing' }]
  it('counts actual catalog states and sums only covered observations', () => {
    const summary = dapCatalogSummary(devices)
    expect(summary.states).toEqual([{ state: null, count: 1 }, { state: 'active', count: 1 }, { state: 'learning', count: 1 }])
    expect(summary.totals).toEqual([{ key: 'trusted', value: 3, contributing: 1 }, { key: 'learned', value: 2, contributing: 2 }, { key: 'blocked', value: 1, contributing: 1 }])
    expect(dapCatalogSummary([devices[2]!]).totals.every(total => total.value === undefined && total.contributing === 0)).toBe(true)
  })
  it('keeps legacy/missing/invalid counts unavailable rather than zero', () => {
    expect(reportedDAPCounts({ status: 'active', learned: 0, trusted: 0, blocked: 0 }).every(count => count.value === undefined)).toBe(true)
    expect(reportedDAPCounts({ status: 'active', learned: NaN, trusted: -1, blocked: Number.MAX_SAFE_INTEGER + 1, count_coverage: { learned: true, trusted: true, blocked: true } }).every(count => count.value === undefined)).toBe(true)
    const large: Device = { ...devices[0]!, dap: { ...devices[0]!.dap!, learned: Number.MAX_SAFE_INTEGER } }
    const total = dapCatalogSummary([large, { ...large, mac: '02:00:00:00:00:04' }]).totals.find(total => total.key === 'learned')!
    expect(total.contributing).toBe(2)
    expect(total.value).toBeUndefined()
  })
  it('masks eligibility text and shifts policy time without changing counts', () => {
    const source: Device = { ...devices[0]!, dap: { ...devices[0]!.dap!, reason: 'Private device eligibility context', updated_at: 1700000000 } }
    const shown = anonymizeDevices(createAnon('dap-catalog-fixture'), [source])[0]!
    expect(shown.dap?.reason).toBe('Reason hidden')
    expect(shown.dap?.updated_at).not.toBe(1700000000)
    expect(shown.dap?.learned).toBe(source.dap?.learned)
    expect(source.dap?.updated_at).toBe(1700000000)
  })
})
