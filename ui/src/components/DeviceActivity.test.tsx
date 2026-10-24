import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { dapCounts, deviceTrafficPoints, DeviceTrafficCard, DeviceProtectionSummary } from './DeviceActivity'
import { eventDate } from '@/lib/upstream-events'

describe('device workspace data states', () => {
  it('shows exact periods and dated bucket values in the box timezone', () => {
    const history = { begin: 1700000000, end: 1700086400, points: [{ ts: 1700000000, upload: 0 }] }
    const html = renderToStaticMarkup(<DeviceTrafficCard history={history} periodKnown timeZone="America/Buenos_Aires" />)
    expect(html).toContain(eventDate(history.begin, 'America/Buenos_Aires'))
    expect(html).toContain(eventDate(history.end, 'America/Buenos_Aires'))
    expect(html).toContain('Hourly values · America/Buenos_Aires')
    expect(html).toContain('Bucket start')
    expect(html).toContain('<svg')
    const fallback = renderToStaticMarkup(<DeviceTrafficCard history={history} periodKnown timeZone="Invalid/Zone" />)
    expect(fallback).toContain('Hourly values · UTC')
    expect(fallback).toContain(eventDate(history.begin, 'UTC'))
    const dap = renderToStaticMarkup(<DeviceProtectionSummary dap={{ status: 'learning', learned: 0, trusted: 0, blocked: 0, updated_at: history.begin }} timeZone="America/Buenos_Aires" />)
    expect(dap).toContain(eventDate(history.begin, 'America/Buenos_Aires'))
    expect(dap).toContain('America/Buenos_Aires')
  })
  it('retains the latest chronological samples from unsorted input without changing source', () => {
    const points = Array.from({ length: 100 }, (_, i) => ({ ts: 1000 + i })).reverse()
    const result = deviceTrafficPoints({ begin: 1, end: 2000, points })
    expect(result).toHaveLength(96)
    expect(result[0].ts).toBe(1004)
    expect(result.at(-1)?.ts).toBe(1099)
    expect(points[0].ts).toBe(1099)
  })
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

  it('does not use scalar zero when timed observations are unavailable', () => {
    const history = { begin: 100, end: 7300, points: [{ ts: 100 }, { ts: 3700 }] }
    expect(renderToStaticMarkup(<DeviceTrafficCard history={history} upload={0} download={0} periodKnown />)).toBe('')
    const partial = renderToStaticMarkup(<DeviceTrafficCard history={{ ...history, upload: 42, points: [{ ts: 100, upload: 42 }] }} upload={42} download={0} periodKnown />)
    expect(partial).toContain('42 B')
    expect(partial).toContain('—')
    expect(partial).not.toContain('0 B')
  })

  it('distinguishes unknown DAP counts from explicit zero', () => {
    const dap = { status: 'learning', learned: 0, trusted: 0, blocked: 0, count_coverage: { learned: true, trusted: false, blocked: false } }
    expect(dapCounts(dap).map((c) => c.value)).toEqual([undefined, 0, undefined])
    const html = renderToStaticMarkup(<DeviceProtectionSummary dap={dap} />)
    expect(html).toContain('—')
    expect(html).not.toContain('width:')
  })
})
