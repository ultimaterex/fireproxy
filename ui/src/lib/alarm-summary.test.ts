import { describe, expect, it } from 'vitest'
import { alarmDay, alarmDays, alarmZone, summarizeAlarms } from './alarm-summary'

describe('loaded alarm summary', () => {
  it('uses box calendar days across DST rather than fixed 24-hour boundaries', () => {
    const zone = 'America/New_York'
    const days = alarmDays(Date.parse('2026-03-09T02:00:00Z'), 3, zone)
    expect(days).toEqual(['2026-03-06', '2026-03-07', '2026-03-08'])
    expect(alarmDay(Date.parse('2026-03-08T04:59:00Z'), zone)).toBe('2026-03-07')
    expect(alarmDay(Date.parse('2026-03-08T05:00:00Z'), zone)).toBe('2026-03-08')
    expect(alarmDay(Date.parse('2026-11-01T05:30:00Z'), zone)).toBe(alarmDay(Date.parse('2026-11-01T06:30:00Z'), zone))
  })
  it('counts all loaded matches before pagination and excludes unknown/out-of-range dates', () => {
    const rows = Array.from({ length: 60 }, (_, aid) => ({ aid, timestamp: Date.parse('2026-10-22T12:00:00Z') / 1000 }))
    const result = summarizeAlarms([...rows, { aid: 61 }, { aid: 62, timestamp: 1 }], ['2026-10-21', '2026-10-22'], 'UTC')
    expect(result.rows).toHaveLength(60)
    expect(result.bins.map((b) => b.count)).toEqual([0, 60])
  })
  it('handles empty periods, leap days and invalid timezone/timestamps', () => {
    expect(alarmDays(Date.parse('2024-03-01T12:00:00Z'), 2, 'UTC')).toEqual(['2024-02-29', '2024-03-01'])
    expect(alarmZone('invalid/timezone')).toBe('UTC')
    expect(alarmDay(NaN, 'UTC')).toBeNull()
    expect(summarizeAlarms([], ['2026-10-22'], 'UTC').bins[0].count).toBe(0)
  })
})
