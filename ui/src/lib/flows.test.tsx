import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from './anonymity'
import { isFlowView, displayedFlows, flowHistogram, flowSampleTotals, type FlowRecord } from './flows'
import { FlowDetails } from '@/tabs/FlowDetails'

describe('flow observations', () => {
  const rows: FlowRecord[] = [{ id: 'one', timestamp: 1700000000, outcome: 'observed', device: '02:00:00:00:00:01', device_ip: '192.0.2.1', peer: '203.0.113.1', peer_name: 'private.example', protocol: 'tcp', direction: 'in', upload: 0, download: 25, rule: 'synthetic-rule', reason: 'synthetic reason' }, { id: 'two', timestamp: 1700003600, outcome: 'blocked' }]
  it('distinguishes returned bytes from rows without counters', () => {
    expect(flowSampleTotals(rows)).toEqual({ rows: 2, blocked: 1, upload: 0, download: 25, uploadRows: 1, downloadRows: 1 })
    expect(flowSampleTotals([rows[1]!]).upload).toBeUndefined()
    expect(flowHistogram(rows).reduce((sum, bin) => sum + bin.count, 0)).toBe(2)
  })
  it('withholds unsafe totals across otherwise safe hourly buckets without losing row coverage', () => {
    const input = [{ ...rows[0]!, upload: Number.MAX_SAFE_INTEGER }, { ...rows[1]!, upload: 1, download: 0 }]
    const totals = flowSampleTotals(input)
    expect(totals.upload).toBeUndefined()
    expect(totals.uploadOverflow).toBe(true)
    expect(totals.uploadRows).toBe(2)
    expect(totals.download).toBe(25)
    expect(totals.downloadRows).toBe(2)
    const bins = flowHistogram(input)
    expect(bins[0].upload).toBe(Number.MAX_SAFE_INTEGER)
    expect(bins[1].upload).toBe(1)
    const sameHour = flowHistogram(input.map(row => ({ ...row, timestamp: rows[0]!.timestamp })))[0]
    expect(sameHour.upload).toBeUndefined()
    expect(sameHour.upload_overflow).toBe(true)
    expect(flowSampleTotals([{ ...rows[0]!, upload: -1, download: Infinity }])).toMatchObject({ upload: undefined, download: undefined, uploadRows: 0, downloadRows: 0 })
  })
  it('masks endpoint identities and free text without modifying source readings', () => {
    const shown = displayedFlows(rows, createAnon('synthetic-flow-test'))
    expect(shown[0]!.device_ip).not.toBe(rows[0]!.device_ip)
    expect(shown[0]!.peer).not.toBe(rows[0]!.peer)
    expect(shown[0]!.peer_name).toBe('Peer hidden')
    expect(shown[0]!.rule).toBe('Rule hidden')
    expect(shown[0]!.timestamp).not.toBe(rows[0]!.timestamp)
    expect(shown[0]!.upload).toBe(0)
    expect(rows[0]!.peer_name).toBe('private.example')
  })
  it('hides malformed endpoint identifiers in anonymous rows and details', () => {
    const input = { ...rows[0]!, device: 'private-device', device_ip: 'internal.example', peer: 'private-peer', peer_device: 'private-mac' }
    const shown = displayedFlows([input], createAnon('synthetic-flow-test'))[0]!
    expect([shown.device, shown.device_ip, shown.peer, shown.peer_device]).toEqual(['Hidden', 'Hidden', 'Hidden', 'Hidden'])
    const html = renderToStaticMarkup(<FlowDetails scope="network" record={shown} timeZone="UTC" />)
    for (const secret of [input.device, input.device_ip, input.peer, input.peer_device]) expect(html).not.toContain(secret)
    expect(displayedFlows([input], null)[0]).toEqual(input)
  })
  it('keeps audit bytes unavailable and direction explicitly reported', () => {
    const html = renderToStaticMarkup(<FlowDetails scope="local" record={rows[1]!} timeZone="UTC" />)
    expect(html).toContain('Router-observed local')
    expect(html).toContain('Blocked observation')
    expect(html).toContain('Reported direction')
    expect(html).toContain('—')
    expect(html).not.toContain('0 B')
  })
})

it('checks flow source/window identity and render shapes before replacing observations', () => {
  const query = { scope: 'network' as const, outcome: 'all' as const, device: '', begin: 1700000000000, end: 1700003600000 }
  const row = { id: 'a'.repeat(64), timestamp: 1700000000, outcome: 'unknown', upload: 0 }
  const view = { ...query, coverage: 'returned-records', limit: 500, records: [row] }
  expect(isFlowView(view, query)).toBe(true)
  expect(isFlowView({ ...view, records: [] }, query)).toBe(true)
  for (const value of [{ ...view, scope: 'local' }, { ...view, end: query.end + 1 }, { ...view, records: null }, { ...view, records: [null] }, { ...view, records: [row, row] }, { ...view, records: [{ ...row, timestamp: 1 }] }, { ...view, records: [{ ...row, peer: {} }] }, { ...view, records: [{ ...row, upload: '0' }] }]) expect(isFlowView(value, query)).toBe(false)
})
