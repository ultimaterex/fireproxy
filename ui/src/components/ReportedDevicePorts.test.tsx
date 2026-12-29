import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { anonymizeDevices, createAnon } from '@/lib/anonymity'
import { ReportedDevicePorts } from './ReportedDevicePorts'

describe('saved device-port observations', () => {
  it('keeps absent and empty protocols separate without starting a scan', () => {
    const html = renderToStaticMarkup(<ReportedDevicePorts value={{ observed_at: 1700000000, protocols: [{ protocol: 'tcp', ports: [] }] }} />)
    expect(html).toContain('No ports listed in saved observation')
    expect(html).toContain('Not reported')
    expect(html).toContain('no scan is started')
    expect(html).not.toContain('<button')
  })
  it('shifts the observation timestamp while retaining observed ports', () => {
    const source = { mac: '02:00:00:00:00:01', name: 'Synthetic', ports: { observed_at: 1700000000, protocols: [{ protocol: 'tcp' as const, ports: [443, 8443] }] } }
    const shown = anonymizeDevices(createAnon('device-port-fixture'), [source])[0]!
    expect(shown.ports?.observed_at).not.toBe(source.ports.observed_at)
    expect(shown.ports?.protocols[0]?.ports).toEqual([443, 8443])
    expect(source.ports.observed_at).toBe(1700000000)
    expect(renderToStaticMarkup(<ReportedDevicePorts value={shown.ports} />)).toContain('443, 8443')
  })
})
