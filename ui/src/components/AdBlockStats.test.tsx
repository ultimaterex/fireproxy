import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { eventDate } from '@/lib/upstream-events'
import { AdBlockStats } from './AdBlockStats'

describe('passive Ad Block counters', () => {
  it('keeps reported zero, absent and invalid counts distinct and explains source fallback', () => {
    const html = renderToStaticMarkup(<AdBlockStats view={{ total_24h: 0, total_7d: -1, total_hits: 0.5 }} />)
    expect(html).toContain('>0<')
    expect(html.match(/>Unknown</g)?.length).toBe(4)
    expect(html).toContain('zero after a metrics read failure')
    expect(html).toContain('do not establish complete coverage')
    expect(html).toContain('Daily buckets unavailable')
    expect(html).not.toContain('No ads blocked')
  })
  it('uses exact timestamps with box timezone and shifts all dates in anonymity', () => {
    const ts = 1700000000
    const anon = createAnon('adblock-stats-test')
    const view = { last_hit: ts, last_reset: ts + 10, daily: [{ timestamp: ts + 20, hits: 0 }], daily_omitted: 2 }
    const html = renderToStaticMarkup(<AdBlockStats view={view} anon={anon} timeZone="America/Argentina/Buenos_Aires" />)
    expect(html).toContain(eventDate(anon.shiftTS(ts), 'America/Argentina/Buenos_Aires'))
    expect(html).toContain(eventDate(anon.shiftTS(ts + 10), 'America/Argentina/Buenos_Aires'))
    expect(html).toContain(eventDate(anon.shiftTS(ts + 20), 'America/Argentina/Buenos_Aires'))
    expect(html).toContain('0 hits')
    expect(html).toContain('2 invalid, duplicate or additional')
    expect(html).toContain('missing buckets are not filled with zero')
    expect(html).not.toContain('<button')
    expect(html).not.toContain('<input')
  })
  it('keeps an empty bucket response distinct from missing buckets', () => {
    expect(renderToStaticMarkup(<AdBlockStats view={{ daily: [] }} />)).toContain('No daily buckets reported')
  })
})
