import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { FlowHistogram } from './FlowHistogram'
import { flowHistogram, type FlowRecord } from '@/lib/flows'

describe('flow chart coverage and accessible values', () => {
  const rows: FlowRecord[] = [
    { id: '1', timestamp: 3601, outcome: 'observed', upload: 0, download: 25 },
    { id: '2', timestamp: 3602, outcome: 'blocked' },
    { id: '3', timestamp: 10801, outcome: 'blocked' },
  ]
  it('keeps per-hour bytes, contributing records and unknown gaps distinct', () => {
    expect(flowHistogram(rows)).toMatchObject([
      { timestamp: 3600, count: 2, upload: 0, download: 25, upload_rows: 1, download_rows: 1 },
      { timestamp: 10800, count: 1, upload: undefined, download: undefined, upload_rows: 0, download_rows: 0 },
    ])
    const overflow = flowHistogram([{ ...rows[0]!, upload: Number.MAX_SAFE_INTEGER }, { ...rows[0]!, upload: 1 }])[0]!
    expect(overflow.upload).toBeUndefined()
    expect(overflow.upload_overflow).toBe(true)
  })
  it('provides keyboard-reachable textual bucket equivalents, units and source coverage', () => {
    const html = renderToStaticMarkup(<FlowHistogram bins={flowHistogram(rows)} timeZone="UTC" coverage="Returned records" countLabel="Returned flow records by hour" stateKey="test" />)
    expect(html).toContain('aria-label="Returned flow records by hour"')
    expect(html).toContain('Known bytes')
    expect(html).toContain('<summary')
    expect(html).toContain('Hourly values · UTC')
    expect(html).toContain('Upload 0 B')
    expect(html).toContain('Download 25 B')
    expect(html).toContain('1/2 rows with counters')
    expect(html).toContain('Upload Unavailable')
    expect(html).toContain('omitted hours do not establish zero traffic')
    expect(html).not.toContain('NaN')
  })
})
