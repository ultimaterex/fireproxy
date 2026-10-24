import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { displayedUsage, usageCoverage, usageCSV, type UsageWAN } from './usage'
import { UsageReport } from '@/components/UsageDetail'

const wan: UsageWAN = { id: 'synthetic-id', name: 'Synthetic WAN', begin: 1700000000, end: 1702678400, upload: 0, download: 10, points: [{ timestamp: 1700000000, upload: 0, download: 5 }, { timestamp: 1700086400, download: 5 }] }
describe('current billing usage coverage', () => {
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
