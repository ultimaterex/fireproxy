import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { PassiveExternalScan, type ExternalScanView } from './PassiveExternalScan'

describe('passive external scan observations', () => {
  const view: ExternalScanView = { wans: [{ id: 'private-wan', state: 'idle', started: 1700000000, reported_batches: 0 }, { id: 'second-wan', reports: [{ index: 0, reported_entries: 3, ports: [443, 8443], invalid_entries: 1 }] }] }
  it('keeps unknown and zero distinct without a clean-scan claim', () => {
    const html = renderToStaticMarkup(<PassiveExternalScan view={view} anon={null} timeZone="UTC" />)
    expect(html).toContain('>0<')
    expect(html).toContain('Unknown')
    expect(html).toContain('443, 8443')
    expect(html).toContain('do not establish a clean scan')
    expect(html).not.toContain('No vulnerabilities')
    expect(html).not.toContain('<button')
  })
  it('masks WAN identities and shifts observed timestamps', () => {
    const html = renderToStaticMarkup(<PassiveExternalScan view={view} anon={createAnon('external-scan-synthetic')} timeZone="UTC" />)
    expect(html).not.toContain('private-wan')
    expect(html).not.toContain('second-wan')
    expect(html).toContain('WAN 1')
    expect(html).toContain('443, 8443')
  })
})
