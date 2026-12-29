import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { displayedEvents, eventDate, eventOutcome } from './upstream-events'
import { EventDetails } from '@/tabs/EventsTab'

describe('upstream event display', () => {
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
