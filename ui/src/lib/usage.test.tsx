import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { isUsageView, isUsageHistoryView, usageDayLayout, displayedUsage, usageSum, usageCoverage, usageCSV, type UsageWAN } from './usage'
import { UsageReport } from '@/components/UsageDetail'
import { eventDate } from './upstream-events'

const wan: UsageWAN = { id: 'synthetic-id', name: 'Synthetic WAN', begin: 1700000000, end: 1702678400, upload: 0, download: 10, points: [{ timestamp: 1700000000, upload: 0, download: 5 }, { timestamp: 1700086400, download: 5 }] }
describe('current billing usage coverage', () => {
  it('uses an explicit UTC fallback consistently in period labels and CSV metadata', () => {
    const html = renderToStaticMarkup(<UsageReport wan={wan} timezone="Invalid/Zone" captured={1700090000} />)
    expect(html).toContain('· UTC')
    expect(html).toContain(eventDate(wan.begin, 'UTC'))
    expect(html).not.toContain('Invalid/Zone')
    const csv = usageCSV(wan, 'Invalid/Zone', 1700090000)
    expect(csv).toContain('"UTC"')
    expect(csv).not.toContain('Invalid/Zone')
  })
  it('withholds unsafe combined summaries while retaining safe direction values', () => {
    const large = { ...wan, upload: Number.MAX_SAFE_INTEGER, download: 1, points: [{ timestamp: 1700000000, upload: Number.MAX_SAFE_INTEGER, download: 1 }] }
    expect(usageSum([large.upload, large.download])).toBeUndefined()
    expect(usageCoverage(large)).toEqual({ average: undefined, mismatch: false, precisionUnavailable: true })
    const html = renderToStaticMarkup(<UsageReport wan={large} timezone="UTC" captured={1700090000} />)
    expect(html).toContain('Affected totals and averages are unavailable')
    expect(html).not.toContain('NaN')
    expect(html).not.toContain('Infinity')
    expect(usageCSV(large, 'UTC', 1700090000)).toContain(String(Number.MAX_SAFE_INTEGER))
  })
  it('rejects unsafe individual values consistently in the chart, equivalents and CSV', () => {
    const invalid = { ...wan, upload: Number.MAX_SAFE_INTEGER + 1, download: 10, points: [{ timestamp: 1700000000, upload: Number.MAX_SAFE_INTEGER + 1, download: 10 }] }
    const shown = displayedUsage({ wans: [invalid], captured_at: 1700090000 }, null).wans[0]!
    expect(shown.upload).toBeUndefined()
    expect(shown.points[0].upload).toBeUndefined()
    expect(shown.download).toBe(10)
    expect(invalid.upload).toBe(Number.MAX_SAFE_INTEGER + 1)
    const html = renderToStaticMarkup(<UsageReport wan={invalid} timezone="UTC" captured={1700090000} />)
    expect(html).toContain('Upload Unknown · download 10 B')
    // UsageDetail passes the normalized display model to the report; preserve
    // the raw-data warning rather than losing it during that normalization.
    const displayed = renderToStaticMarkup(<UsageReport wan={shown} timezone="UTC" captured={1700090000} precisionUnavailable={usageCoverage(invalid).precisionUnavailable} />)
    expect(displayed).toContain('Affected totals and averages are unavailable')
    expect(displayed).toContain('Upload Unknown · download 10 B')
    const csv = usageCSV(invalid, 'UTC', 1700090000)
    expect(csv).not.toContain('9007199254740992')
    expect(csv).toContain('"","10"')
  })
  it('labels stored-cycle starts and preserves unknown end in exports', () => {
    const historical = { ...wan, end: undefined }
    const csv = usageCSV(historical, 'UTC', 1700090000, true)
    expect(csv).toContain('Stored historical billing cycle; end not reported')
    expect(csv).not.toContain('2023-12-15')
    const html = renderToStaticMarkup(<UsageReport wan={historical} historical timezone="UTC" captured={1700090000} />)
    expect(html).toContain('Stored cycle starting')
    expect(html).toContain('end not reported')
  })
  it('keeps incomplete directions out of averages and does not add day buckets', () => {
    expect(usageCoverage(wan)).toEqual({ average: undefined, mismatch: false })
    const html = renderToStaticMarkup(<UsageReport wan={wan} timezone="UTC" captured={1700090000} />)
    expect(html).toContain('0 B')
    expect(html).toContain('—')
    expect(html).toContain('Bucket values · 2')
    expect(html).toContain('Upload 0 B · download 5 B')
    expect(html).toContain('Upload Unknown · download 5 B')
    expect(html).toContain('Reported daily WAN traffic')
    const complete = { ...wan, points: [{ timestamp: 1700000000, upload: 0, download: 10 }] }
    expect(usageCoverage(complete)).toEqual({ average: 10, mismatch: false })
    expect(usageCoverage({ ...complete, download: 20 }).mismatch).toBe(true)
  })
  it('does not chart totals-only responses', () => {
    const html = renderToStaticMarkup(<UsageReport wan={{ ...wan, points: [] }} timezone="UTC" captured={1700090000} />)
    expect(html).toContain('Daily buckets unavailable')
    expect(html).not.toContain('Reported daily WAN traffic')
  })
  it('exports same units, period, gaps and formula-safe WAN labels', () => {
    const csv = usageCSV({ ...wan, name: '=SUM(A1:A2)' }, 'UTC', 1700090000)
    expect(csv).toContain('"\'=SUM(A1:A2)"')
    expect(csv).toContain('upload_bytes')
    expect(csv).toContain('2023-11-14T22:13:20.000Z')
    expect(csv).toContain('"","5"')
    expect(csv.split('\r\n')).toHaveLength(5)
  })
  it('masks all exported identity/date fields while preserving values and input', () => {
    const original = { wans: [wan], timezone: 'UTC', captured_at: 1700090000 }
    const shown = displayedUsage(original, createAnon('synthetic-usage-test'))
    const csv = usageCSV(shown.wans[0]!, 'UTC', shown.captured_at)
    expect(csv).not.toContain('Synthetic WAN')
    expect(csv).not.toContain('synthetic-id')
    expect(csv).not.toContain('2023-11-14T22:13:20.000Z')
    expect(shown.wans[0]!.download).toBe(10)
    expect(original.wans[0]!.points[0]!.timestamp).toBe(1700000000)
  })
})

it('retains a blank leap-day slot without adding bytes, buckets or CSV rows', () => {
  const points = [{ timestamp: Date.parse('2024-02-28T00:00:00Z') / 1000, upload: 10, download: 20 }, { timestamp: Date.parse('2024-03-01T00:00:00Z') / 1000, upload: 30, download: 40 }]
  expect(usageDayLayout(points, 'UTC')).toEqual({ slots: 3, offsets: [0, 2], missing: 1 })
  const input = { id: 'wan', points, upload: 40, download: 60 }
  const html = renderToStaticMarkup(<UsageReport wan={input} timezone="UTC" captured={points[1]!.timestamp} />)
  expect(html).toContain('data-usage-slot-count="3"')
  expect(html).toContain('1 calendar date has no returned bucket')
  expect(html).toContain('Bucket values · 2')
  expect(usageCoverage(input).average).toBe(50)
  expect(usageCSV(input, 'UTC', points[1]!.timestamp).split('\r\n').filter(row => row.startsWith('"bucket"'))).toHaveLength(2)
})
it('keeps spring/fall local midnight buckets adjacent despite DST hour changes', () => {
  for (const [before, after] of [['2026-03-08T05:00:00Z', '2026-03-09T04:00:00Z'], ['2026-11-01T04:00:00Z', '2026-11-02T05:00:00Z']]) {
    expect(usageDayLayout([{ timestamp: Date.parse(before!) / 1000 }, { timestamp: Date.parse(after!) / 1000 }], 'America/New_York')).toEqual({ slots: 2, offsets: [0, 1], missing: 0 })
  }
  expect(usageDayLayout([{ timestamp: 1700000000 }, { timestamp: 1700000001 }], 'UTC')).toBeNull()
})

it('handles non-leap February and year rollover without manufacturing a gap', () => {
  for (const dates of [['2023-02-28T00:00:00Z', '2023-03-01T00:00:00Z'], ['2025-12-31T00:00:00Z', '2026-01-01T00:00:00Z']]) {
    expect(usageDayLayout(dates.map(date => ({ timestamp: Date.parse(date) / 1000 })), 'UTC')).toEqual({ slots: 2, offsets: [0, 1], missing: 0 })
  }
})
it('does not pad a partial current billing month with zero-valued future days', () => {
  const start = Date.parse('2026-03-01T00:00:00Z') / 1000
  const input = { id: 'wan', begin: start, end: Date.parse('2026-04-01T00:00:00Z') / 1000, upload: 5, download: 10, points: [{ timestamp: start, upload: 5, download: 10 }] }
  const html = renderToStaticMarkup(<UsageReport wan={input} timezone="UTC" captured={start + 36000} />)
  expect(html).toContain('data-usage-slot-count="1"')
  expect(html).toContain('Bucket values · 1')
  expect(html).toContain('The most recent bucket may be partial')
  expect(usageCSV(input, 'UTC', start + 36000).split('\r\n').filter(row => row.startsWith('"bucket"'))).toHaveLength(1)
})

it('validates current usage identity and shapes without discarding safe directions beside unsafe bytes', () => {
  const view = { captured_at: 1700000000, wans: [wan] }
  expect(isUsageView(view)).toBe(true)
  expect(isUsageView({ ...view, wans: [] })).toBe(true)
  expect(isUsageView({ ...view, wans: [{ ...wan, upload: Number.MAX_SAFE_INTEGER + 1 }] })).toBe(true)
  for (const value of [{}, { ...view, captured_at: 1.5 }, { ...view, wans: null }, { ...view, wans: [wan, wan] }, { ...view, wans: [{ ...wan, points: null }] }, { ...view, wans: [{ ...wan, name: {} }] }, { ...view, wans: [{ ...wan, upload: '0' }] }, { ...view, wans: [{ ...wan, points: [wan.points[0], wan.points[0]] }] }]) expect(isUsageView(value)).toBe(false)
})
it('validates stored cycles separately and rejects cross-WAN, duplicate or invented-end scopes', () => {
  const cycle = { ...wan, end: undefined }
  const view = { captured_at: 1700000000, wans: [{ id: wan.id, cycles: [cycle] }] }
  expect(isUsageHistoryView(view)).toBe(true)
  expect(isUsageHistoryView({ ...view, wans: [] })).toBe(true)
  for (const value of [{ ...view, wans: [{ id: wan.id, cycles: null }] }, { ...view, wans: [{ id: wan.id, cycles: [cycle, cycle] }] }, { ...view, wans: [{ id: 'other', cycles: [cycle] }] }, { ...view, wans: [{ id: wan.id, cycles: [wan] }] }, { ...view, wans: [{ id: wan.id, cycles: [{ ...cycle, begin: undefined }] }] }]) expect(isUsageHistoryView(value)).toBe(false)
})
