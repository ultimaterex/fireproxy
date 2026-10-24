import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { NavigationViewStateContext } from '@/lib/navigation-view-state'
import { scanResultMatches, type PassiveScanHost } from '@/lib/passive-scan'
import type { Device } from '@/lib/types'
import { PassiveScanResults } from './PassiveScanResults'
import { PassiveScanResultContent } from './PassiveScanResultDetail'

const row: PassiveScanHost = { id: 'a'.repeat(64), device: '02:00:00:00:00:01', observed_at: 1700000000, finding_records: 3, groups: [{ port: 22, protocol: 'tcp', service: 'ssh', records: 3 }] }
const devices = [{ mac: row.device!, name: 'Synthetic private device', ip: '192.0.2.42' }] as Device[]
describe('passive scan results', () => {
  it('keeps missing and empty results separate and never asserts clean coverage', () => {
    expect(renderToStaticMarkup(<PassiveScanResults anon={null} />)).toContain('details are unavailable')
    const html = renderToStaticMarkup(<PassiveScanResults anon={null} task={{ result_rows: [] }} />)
    expect(html).toContain('No target results')
    expect(html).toContain('does not establish a clean scan')
  })
  it('paginates the retained population and restores page/query state', () => {
    const rows = Array.from({ length: 61 }, (_, index) => ({ ...row, id: index.toString(16).padStart(64, '0') }))
    const html = renderToStaticMarkup(<NavigationViewStateContext.Provider value={new Map<string, unknown>([['scan.results.page', 2], ['scan.results.query', 'ssh']])}><PassiveScanResults anon={null} task={{ result_rows: rows, truncated: true, results_omitted: 5 }} onOpen={() => {}} /></NavigationViewStateContext.Provider>)
    expect(html).toContain('Page 3 of 3')
    expect(html).toContain('61 matching')
    expect(html).toContain('5 target results omitted')
    expect(html).toContain('source findings limited')
    expect(html.match(/finding records<\/span>/g)).toHaveLength(11)
  })
  it('searches only displayed anonymous target values and fixed service metadata', () => {
    const anon = createAnon('synthetic-passive-scan')
    expect(scanResultMatches(row, devices, anon, 'Synthetic private device')).toBe(false)
    expect(scanResultMatches(row, devices, anon, row.device!)).toBe(false)
    expect(scanResultMatches(row, devices, anon, 'SSH')).toBe(true)
    const html = renderToStaticMarkup(<PassiveScanResultContent row={row} task={{ state: 'complete', truncated: true }} devices={devices} anon={anon} onDevice={() => {}} />)
    expect(html).not.toContain(devices[0].name)
    expect(html).not.toContain(row.device)
    expect(html).not.toContain(devices[0].ip)
    expect(html).toContain('Open current device')
    expect(html).toContain('3 finding records')
  })
  it('keeps unresolved identities, unknown metadata and omitted findings explicit', () => {
    const html = renderToStaticMarkup(<PassiveScanResultContent row={{ ...row, device: undefined, finding_records: undefined, findings_omitted: 7, groups: [{ records: 2 }] }} task={{ results_omitted: 4 }} devices={devices} anon={null} onDevice={() => {}} />)
    expect(html).toContain('Unresolved scan target')
    expect(html).toContain('Unknown service')
    expect(html).toContain('Protocol unknown')
    expect(html).toContain('Port unknown')
    expect(html).toContain('7 finding details omitted')
    expect(html).toContain('4 target results omitted')
    expect(html).not.toContain('Open current device')
    expect(html).not.toContain(devices[0].ip)
  })
})
