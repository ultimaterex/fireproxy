import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { dapCounts, deviceTrafficPoints, DeviceTrafficCard, DeviceProtectionSummary } from './DeviceActivity'

describe('device workspace data states', () => {
  it('retains observed zero and gaps without fabricating missing totals or history', () => {
    const history = { begin: 100, end: 7300, upload: 0, points: [{ ts: 100, upload: 0 }, { ts: 3700 }, { ts: 7300, download: 50 }] }
    const points = deviceTrafficPoints(history)
    expect(points[0].upload).toBe(0)
    expect(points[1].upload).toBeUndefined()
    const html = renderToStaticMarkup(<DeviceTrafficCard history={history} periodKnown />)
    expect(html).toContain('0 B')
    expect(html).toContain('Hourly values')
    expect(html).not.toContain('NaN')
    expect(html).not.toMatch(/data-series="upload" d="[^"]*L/)
    const totalsOnly = renderToStaticMarkup(<DeviceTrafficCard upload={2000} periodKnown={false} />)
    expect(totalsOnly).toContain('Reported traffic')
    expect(totalsOnly).not.toContain('<svg')
    expect(totalsOnly).toContain('—')
  })

  it('does not render a traffic placeholder when nothing is reported', () => {
    expect(renderToStaticMarkup(<DeviceTrafficCard periodKnown={false} />)).toBe('')
    expect(deviceTrafficPoints({ begin: 1, end: 2, points: [{ ts: NaN, upload: 1 }, { ts: 1, upload: -2 }] })).toEqual([{ ts: 1, upload: undefined, download: undefined }])
  })

  it('distinguishes unknown DAP counts from explicit zero', () => {
    const dap = { status: 'learning', learned: 0, trusted: 0, blocked: 0, count_coverage: { learned: true, trusted: false, blocked: false } }
    expect(dapCounts(dap).map((c) => c.value)).toEqual([undefined, 0, undefined])
    const html = renderToStaticMarkup(<DeviceProtectionSummary dap={dap} />)
    expect(html).toContain('—')
    expect(html).not.toContain('width:')
  })
})
