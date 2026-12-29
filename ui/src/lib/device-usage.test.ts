import { describe, expect, it } from 'vitest'
import { isDeviceUsage } from './device-usage'
const value = { target: 'AA:BB:CC:DD:EE:FF', captured_at: 1700000010, begin: 1700000000, end: 1702500000, upload: 0, points: [{ timestamp: 1700000000, upload: 0 }] }
describe('device billing usage contract', () => {
 it('preserves target, zero and missing directions', () => expect(isDeviceUsage(value, 'aa:bb:cc:dd:ee:ff')).toBe(true))
 it('rejects wrong targets, ambiguous points and bad periods', () => {
  for (const patch of [{ target: '00:00:00:00:00:00' }, { end: 1 }, { points: [value.points[0], value.points[0]] }, { upload: -1 }, { captured_at: 0 }]) expect(isDeviceUsage({ ...value, ...patch }, value.target)).toBe(false)
 })
})
