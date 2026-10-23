import { describe, expect, it } from 'vitest'
import { alarmTime, alarmTypeLabel } from './alarm-presentation'

describe('alarm presentation', () => {
  it('names the supplied event categories without inferring a block result', () => {
    expect(alarmTypeLabel('ALARM_INTEL')).toBe('Security activity')
    expect(alarmTypeLabel('ALARM_ABNORMAL_BANDWIDTH_USAGE')).toBe('Large bandwidth usage')
    expect(alarmTypeLabel('ALARM_LARGE_UPLOAD')).toBe('Abnormal upload')
    expect(alarmTypeLabel('ALARM_NEW_DEVICE')).toBe('New device')
    expect(alarmTypeLabel('ALARM_PORN')).toBe('Adult content')
    expect(alarmTypeLabel('ALARM_FUTURE_EVENT')).toBe('Future event')
  })
  it('formats second and millisecond timestamps consistently', () => {
    expect(alarmTime(1700000000)).toBe(alarmTime(1700000000000))
    expect(alarmTime()).toBe('Time unavailable')
    expect(alarmTime(NaN)).toBe('Time unavailable')
    expect(alarmTime(0)).toBe('Time unavailable')
    expect(alarmTime(-1)).toBe('Time unavailable')
  })
  it('uses the supplied box timezone across midnight independently of the browser zone', () => {
    const timestamp = Date.parse('2026-10-23T02:00:00Z')
    const options = { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' } as const
    const boxTime = new Date(timestamp).toLocaleString([], { ...options, timeZone: 'America/New_York' })
    const browserTime = new Date(timestamp).toLocaleString([], { ...options, timeZone: 'Asia/Tokyo' })
    expect(alarmTime(timestamp, 'America/New_York')).toBe(boxTime)
    expect(alarmTime(timestamp / 1000, 'America/New_York')).toBe(boxTime)
    expect(boxTime).not.toBe(browserTime)
    expect(alarmTime(timestamp)).toBe(new Date(timestamp).toLocaleString([], options))
  })
  it('falls back to UTC for an invalid supplied timezone', () => {
    const timestamp = Date.parse('2026-10-23T02:00:00Z')
    expect(alarmTime(timestamp, 'invalid/timezone')).toBe(alarmTime(timestamp, 'UTC'))
    expect(alarmTime(NaN, 'invalid/timezone')).toBe('Time unavailable')
  })

})
