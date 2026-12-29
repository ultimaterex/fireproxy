import { describe, expect, it } from 'vitest'
import { isAlarmArchiveView } from './alarm-archive'

const valid = { alarms: [{ aid: 42, message: 'Synthetic archive' }], response_rows: 1, omitted: 0, limit_reached: false, read_at: 1700000000 }
describe('archive response states', () => {
  it('keeps known empty, loaded, saturated and all-invalid responses distinct', () => {
    expect(isAlarmArchiveView(valid)).toBe(true)
    expect(isAlarmArchiveView({ ...valid, alarms: [], response_rows: 0 })).toBe(true)
    expect(isAlarmArchiveView({ ...valid, alarms: [], response_rows: 500, omitted: 500, limit_reached: true })).toBe(true)
    expect(isAlarmArchiveView({ ...valid, alarms: [], response_rows: 500, omitted: 500 })).toBe(false)
  })
  it('rejects malformed records and unknown reads rather than calling them empty', () => {
    for (const value of [{}, { ...valid, alarms: null }, { ...valid, read_at: 0 }, { ...valid, alarms: [{ aid: 1.5 }] }, { ...valid, alarms: [{ aid: 42, message: {} }] }, { ...valid, alarms: [{ aid: 42, event: {} }] }, { ...valid, alarms: [{ aid: 42 }, { aid: 42 }], response_rows: 2 }]) expect(isAlarmArchiveView(value)).toBe(false)
  })
})
