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
  })
})
