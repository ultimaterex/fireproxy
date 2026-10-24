import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { displayedEvents, eventDate, eventOutcome } from './upstream-events'
import { EventCoverage, EventDetails } from '@/tabs/EventsTab'

describe('upstream event display', () => {
  it('reports response saturation before validation without asserting complete short histories', () => {
    const view = { source: 'system' as const, begin: 1699999999000, end: 1700000001000, limit: 500, events: [], coverage: 'bounded' as const, response_rows: 503, response_limit_reached: true, rows_omitted: 3, read_at: '2026-10-24T16:00:00Z' }
    const html = renderToStaticMarkup(<EventCoverage view={view} anon={null} timeZone="UTC" />)
    expect(html).toContain('Source response reached the 500-row read limit')
    expect(html).toContain('503 rows supplied by the source')
    expect(html).toContain('3 rows omitted by the local read bound')
    expect(html).toContain('not an event timestamp or retention boundary')
    const short = renderToStaticMarkup(<EventCoverage view={{ ...view, response_rows: 0, response_limit_reached: false, rows_omitted: 0 }} anon={null} timeZone="UTC" />)
    expect(short).not.toContain('Source response reached')
    expect(short).toContain('Empty or short responses do not establish complete history')
    expect(short).toContain('0 rows supplied by the source')
    const hidden = renderToStaticMarkup(<EventCoverage view={view} anon={createAnon('synthetic-event-read')} timeZone="UTC" />)
    expect(hidden).not.toContain(eventDate(Date.parse(view.read_at) / 1000, 'UTC'))
    expect(hidden).toContain('503 rows supplied')
    const legacy = renderToStaticMarkup(<EventCoverage view={null} anon={null} />)
    expect(legacy).not.toContain('rows supplied')
    expect(legacy).not.toContain('Source response reached')
  })
  it('keeps zero, failure and unknown separate', () => {
    expect(eventOutcome({ id: 'one', kind: 'state', value: 0, previous: 1 })).toBe('1 → 0')
    expect(eventOutcome({ id: 'two', kind: 'policy', success: false })).toBe('Failed')
    expect(eventOutcome({ id: 'three', kind: 'unknown' })).toBe('—')
  })
  it('masks all free-text source fields without changing raw data or identity', () => {
    const raw = [{ id: 'one', kind: 'private-hostname', target: '192.0.2.1', actor: 'Private phone', timestamp: 1700000000, value: 0 }]
    const shown = displayedEvents(raw, createAnon('synthetic-event-test'))
    expect(shown[0]).toMatchObject({ id: 'one', kind: 'Upstream event', target: 'Object hidden', actor: 'Actor hidden', value: 0 })
    expect(shown[0]!.timestamp).not.toBe(raw[0]!.timestamp)
    expect(raw[0]!.kind).toBe('private-hostname')
  })
  it('uses explicit timezone and preserves unknown metadata in details', () => {
    expect(eventDate(1700000000, 'America/Argentina/Buenos_Aires')).not.toBe(eventDate(1700000000, 'UTC'))
    expect(eventDate(1700000000, 'invalid')).toContain('2023-11-14')
    expect(eventDate()).toBe('Unknown time')
    const html = renderToStaticMarkup(<EventDetails source="activity" event={{ id: 'one', kind: 'policy', success: false }} timeZone="UTC" />)
    expect(html).toContain('Router user activity')
    expect(html).toContain('Unknown')
    expect(html).toContain('Failed')
  })
})
