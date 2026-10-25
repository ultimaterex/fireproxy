import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { DeviceDestinationsCard } from './DeviceDestinations'
import type { DeviceDestinations } from '@/lib/types'
import { eventDate } from '@/lib/upstream-events'

const coverage = { read: 23, unavailable: 1, empty_or_missing: 20, limit_reached: 2, invalid: 3 }
const sample: DeviceDestinations = { begin: 1700000000, end: 1700086400, upload: coverage, download: coverage, rows: [{ id: 'synthetic.example', name: 'synthetic.example', upload: 42 }] }
describe('device destination time and coverage', () => {
  it('uses exact source bounds and only claims a shared requested window on an exact match', () => {
    const html = renderToStaticMarkup(<DeviceDestinationsCard value={sample} history={{ begin: sample.begin, end: sample.end, points: [] }} timeZone="America/Buenos_Aires" />)
    expect(html).toContain('Same requested hourly window')
    expect(html).toContain(eventDate(sample.begin, 'America/Buenos_Aires'))
    expect(html).toContain(eventDate(sample.end, 'America/Buenos_Aires'))
    expect(html).toContain('23 of 24 hourly reads succeeded')
    expect(html).toContain('1 failed')
    expect(html).toContain('not a complete device ranking')
    const mismatch = renderToStaticMarkup(<DeviceDestinationsCard value={sample} history={{ begin: sample.begin, end: sample.end - 1, points: [] }} />)
    expect(mismatch).toContain('A shared time window with device traffic is not established')
  })
  it('retains unknown directions and all-empty samples without fabricating zero traffic', () => {
    const html = renderToStaticMarkup(<DeviceDestinationsCard value={sample} />)
    expect(html).toContain('42 B')
    expect(html).toContain('—')
    expect(html).not.toContain('0 B')
    const empty = renderToStaticMarkup(<DeviceDestinationsCard value={{ ...sample, rows: [] }} />)
    expect(empty).toContain('does not establish zero traffic')
    expect(empty).not.toContain('synthetic.example')
  })
  it('rejects unsafe counters and invalid date bounds and bounds displayed rows', () => {
    const rows = Array.from({ length: 12 }, (_, i) => ({ id: `d${i}`, name: `d${i}`, upload: Number.MAX_SAFE_INTEGER + 1 }))
    const html = renderToStaticMarkup(<DeviceDestinationsCard value={{ ...sample, begin: NaN, rows }} />)
    expect(html).toContain('Reported period unavailable')
    expect(html).not.toContain('NaN')
    expect(html).not.toContain('d8')
    expect(html).not.toContain('9.0 PB')
  })
})
