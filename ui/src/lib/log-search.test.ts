import { describe, expect, it } from 'vitest'
import { matchesLiveLogSearch, withinLogRange } from './log-search'

describe('live log search', () => {
  const row = { source: 'unbound', line: 'lookup 192.0.2.1' }
  const rewrite = (line: string) => line.replace('192.0.2.1', 'masked.example')

  it('matches anonymous displayed source labels as the snapshot view does', () => {
    expect(matchesLiveLogSearch(row, 'UNBOUND', rewrite)).toBe(true)
    expect(matchesLiveLogSearch(row, 'UNBOUND')).toBe(false)
  })

  it('matches anonymous displayed text without exposing original values to search', () => {
    expect(matchesLiveLogSearch(row, 'masked.example', rewrite)).toBe(true)
    expect(matchesLiveLogSearch(row, '192.0.2.1', rewrite)).toBe(false)
    expect(matchesLiveLogSearch(row, '192.0.2.1')).toBe(true)
  })

  it('uses literal punctuation and SQLite-compatible ASCII case folding for ordinary searches', () => {
    const unicode = { source: 'unbound', line: 'DNS café 100% _literal_' }
    expect(matchesLiveLogSearch(unicode, 'dns CAFÉ')).toBe(false)
    expect(matchesLiveLogSearch(unicode, 'dns café')).toBe(true)
    expect(matchesLiveLogSearch(unicode, '%')).toBe(true)
    expect(matchesLiveLogSearch({ ...unicode, line: '100 percent' }, '%')).toBe(false)
    expect(matchesLiveLogSearch(unicode, '_literal_')).toBe(true)
    expect(matchesLiveLogSearch({ ...unicode, line: 'xliteralx' }, '_literal_')).toBe(false)
    expect(matchesLiveLogSearch(unicode, 'CAFÉ', (line) => line)).toBe(true)
  })
})

describe('server-observed log range', () => {
  it('includes both server window endpoints and excludes old and future rows', () => {
    const now = 2_000_000
    for (const [range, seconds] of [['6h', 6 * 3600], ['24h', 24 * 3600], ['7d', 7 * 24 * 3600]] as const) {
      expect(withinLogRange(now - seconds, range, now)).toBe(true)
      expect(withinLogRange(now, range, now)).toBe(true)
      expect(withinLogRange(now - seconds - 1, range, now)).toBe(false)
      expect(withinLogRange(now + 1, range, now)).toBe(false)
    }
  })

  it('allows a retained row to reappear after a backward server clock correction', () => {
    const ts = 1_000_000
    expect(withinLogRange(ts, '6h', ts + 6 * 3600 + 1)).toBe(false)
    expect(withinLogRange(ts, '6h', ts + 6 * 3600)).toBe(true)
  })
})
