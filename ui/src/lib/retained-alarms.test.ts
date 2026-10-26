import { describe, expect, it } from 'vitest'
import { isRetainedAlarms, type RetainedAlarms } from './retained-alarms'

const complete: RetainedAlarms = { state: 'active', alarms: [{ aid: 42, message: 'Synthetic retained alarm' }], inventory_rows: 1, response_rows: 1, missing: 0, unexpected: 0, omitted: 0, complete: true, membership_changed: false, limit: 2000, read_at: '2026-10-26T12:00:00Z' }
describe('retained alarm acquisition coverage', () => {
  it('accepts a complete large inventory, including equal event timestamps', () => {
    const alarms = Array.from({ length: 650 }, (_, aid) => ({ aid: aid + 1, timestamp: 1700000000 }))
    expect(isRetainedAlarms({ ...complete, alarms, inventory_rows: 650, response_rows: 650 }, 'active')).toBe(true)
  })
  it('keeps missing, changed and oversized acquisition distinct from a known empty inventory', () => {
    expect(isRetainedAlarms({ ...complete, alarms: [], inventory_rows: 0, response_rows: 0 }, 'active')).toBe(true)
    expect(isRetainedAlarms({ ...complete, complete: false, alarms: [], response_rows: 0, missing: 1 }, 'active')).toBe(true)
    expect(isRetainedAlarms({ ...complete, complete: false, membership_changed: true }, 'active')).toBe(true)
    expect(isRetainedAlarms({ ...complete, complete: false, alarms: [], inventory_rows: 2500, response_rows: 0, missing: 2500, omitted: 2500 }, 'active')).toBe(true)
  })
  it('rejects complete assertions with missing, changed, unexpected or omitted rows', () => {
    for (const changes of [{ missing: 1 }, { unexpected: 1 }, { omitted: 1 }, { membership_changed: true }, { inventory_rows: 2 }, { response_rows: 2 }]) expect(isRetainedAlarms({ ...complete, ...changes }, 'active')).toBe(false)
  })
  it('rejects mismatched state, missing coverage and malformed or duplicated alarm identities', () => {
    for (const changes of [{ state: 'archived' }, { complete: undefined }, { read_at: 0 }, { read_at: 'invalid' }, { limit: 500 }, { missing: -1 }, { response_rows: null }, { alarms: [{ aid: 1.5 }] }, { alarms: [{ aid: 42, device_mac: {} }] }, { alarms: [{ aid: 42, event: {} }] }, { alarms: [{ aid: 42 }, { aid: 42 }], response_rows: 2, inventory_rows: 2 }]) expect(isRetainedAlarms({ ...complete, ...changes }, 'active')).toBe(false)
  })
})
