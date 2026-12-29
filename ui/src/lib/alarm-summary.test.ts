import { describe, expect, it } from 'vitest'
import { alarmDay, alarmDays, alarmZone, summarizeAlarms, selectAlarmSummary } from './alarm-summary'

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

describe('alarm summary selection', () => {
  it('retains every dated loaded day beyond thirty and accounts for undated rows separately', () => {
    const rows = Array.from({ length: 45 }, (_, aid) => ({ aid, timestamp: (Date.parse('2026-01-01T12:00:00Z') + aid * 86400000) / 1000 }))
    const result = selectAlarmSummary([...rows, { aid: 99 }], 'loaded', Date.parse('2026-03-01T12:00:00Z'), 'UTC')
    expect(result.bins).toHaveLength(45)
    expect(result.bins.reduce((sum, bin) => sum + bin.count, 0) + result.undated).toBe(result.rows.length)
    expect(result.rows).toHaveLength(46)
  })
  it('narrows displayed totals and type inputs to the selected day and excludes undated rows', () => {
    const rows = [{ aid: 1, type: 'A', timestamp: Date.parse('2026-10-21T12:00:00Z') / 1000 }, { aid: 2, type: 'B', timestamp: Date.parse('2026-10-22T12:00:00Z') / 1000 }, { aid: 3 }]
    const result = selectAlarmSummary(rows, 'loaded', Date.parse('2026-10-22T12:00:00Z'), 'UTC', '2026-10-21')
    expect(result.rows.map(row => row.aid)).toEqual([1])
    expect(result.undated).toBe(0)
    expect(result.bins.reduce((sum, bin) => sum + bin.count, 0)).toBe(2)
    const removedSelection = selectAlarmSummary(rows.filter(row => row.type === 'B'), 'loaded', Date.now(), 'UTC', '2026-10-21')
    expect(removedSelection.day).toBe('')
    expect(removedSelection.rows.map(row => row.aid)).toEqual([2])
  })
  it('retains selected empty calendar days without including undated or out-of-period records', () => {
    const result = selectAlarmSummary([{ aid: 1 }, { aid: 2, timestamp: 1 }], '7', Date.parse('2026-10-22T12:00:00Z'), 'UTC', '2026-10-21')
    expect(result.day).toBe('2026-10-21')
    expect(result.rows).toEqual([])
    expect(result.undated).toBe(0)
    expect(result.bins).toHaveLength(7)
  })
})
