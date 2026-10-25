import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { isUpstreamEventsView, adjacentEventWindowEnd, eventWindowRange, displayedEvents, eventDate, eventOutcome } from './upstream-events'
import { EventCoverage, EventDetails } from '@/tabs/EventsTab'

describe('upstream event display', () => {
  it('navigates explicit adjacent ranges and clamps forward reads to the present', () => {
    const now = Date.parse('2026-10-24T16:00:00Z')
    const hour = eventWindowRange('1h').milliseconds
    expect(hour).toBe(3600000)
    expect(eventWindowRange('6h').milliseconds).toBe(21600000)
    expect(eventWindowRange('bad').value).toBe('7')
    const earlier = adjacentEventWindowEnd(now, hour, 'earlier', now)!
    expect(earlier).toBe(now - hour)
    expect(adjacentEventWindowEnd(earlier, hour, 'later', now)).toBe(now)
    expect(adjacentEventWindowEnd(now - 1000, hour, 'later', now)).toBe(now)
    expect(adjacentEventWindowEnd(now, hour, 'later', now)).toBeNull()
    expect(adjacentEventWindowEnd(hour * 2, hour, 'earlier', now)).toBeNull()
    expect(adjacentEventWindowEnd(NaN, hour, 'earlier', now)).toBeNull()
    expect(adjacentEventWindowEnd(now, -1, 'earlier', now)).toBeNull()
  })
  it('reports response saturation before validation without asserting complete short histories', () => {
    const view = { source: 'system' as const, begin: 1699999999000, end: 1700000001000, limit: 500, events: [], coverage: 'bounded' as const, response_rows: 503, response_limit_reached: true, rows_omitted: 3, read_at: '2026-10-24T16:00:00Z' }
    const html = renderToStaticMarkup(<EventCoverage view={view} anon={null} timeZone="UTC" />)
    expect(html).toContain('Source response reached the 500-row read limit')
    expect(html).toContain('Choose a shorter window')
    expect(html).toContain('System windows include both boundaries')
    expect(html).toContain('user activity excludes the beginning')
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

it('validates event source/window identity, records and response accounting', () => {
  const query = { source: 'system' as const, begin: 1700000000000, end: 1700000100000 }
  const row = { id: 'a'.repeat(64), timestamp: 1700000000, kind: 'state', value: -1, previous: 0 }
  const view = { ...query, limit: 500, coverage: 'bounded', events: [row], response_rows: 1, response_limit_reached: false }
  expect(isUpstreamEventsView(view, query)).toBe(true)
  expect(isUpstreamEventsView({ ...query, limit: 500, coverage: 'bounded', events: [] }, query)).toBe(true)
  expect(isUpstreamEventsView({ ...view, events: [], response_rows: 503, omitted: 500, rows_omitted: 3, response_limit_reached: true }, query)).toBe(true)
  for (const value of [{ ...view, source: 'activity' }, { ...view, end: query.end + 1 }, { ...view, events: null }, { ...view, events: [null] }, { ...view, events: [row, row], response_rows: 2 }, { ...view, response_rows: 0 }, { ...view, response_limit_reached: true }, { ...view, events: [{ ...row, success: 'false' }] }, { ...view, events: [{ ...row, actor: {} }] }, { ...view, events: [{ ...row, timestamp: 1 }] }]) expect(isUpstreamEventsView(value, query)).toBe(false)
})
it('labels an invalid event timezone fallback as UTC', () => {
  const html = renderToStaticMarkup(<EventDetails event={{ id: 'a', kind: 'state', timestamp: Date.parse('2026-10-25T01:00:00Z') / 1000 }} source="system" timeZone="invalid-zone" />)
  expect(html).toContain('UTC')
  expect(html).not.toContain('invalid-zone')
  expect(html).toContain('Oct 25, 2026')
})
