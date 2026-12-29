import { describe, expect, it } from 'vitest'
import { isDeviceAppUsage } from './device-app-usage'
const v = { target: 'AA:BB:CC:DD:EE:FF', begin: 1700000000, end: 1700003600, captured_at: 1700000010, omitted: 0, apps: [{ id: 'video', total_minutes: 0, unique_minutes: 0 }] }
describe('device app-time contract', () => {
 it('allows reported zeros and independent clocks', () => expect(isDeviceAppUsage(v, 'aa:bb:cc:dd:ee:ff')).toBe(true))
 it('rejects malformed ranges, target and rows', () => { for (const patch of [{ target: 'wrong' }, { end: 1700003601 }, { apps: [v.apps[0],v.apps[0]] }, { apps: [{ id: 'bad id', total_minutes: 1 }] }, { apps: [{ id: 'x', unique_minutes: 1.5 }] }]) expect(isDeviceAppUsage({ ...v, ...patch },v.target)).toBe(false) })
})
