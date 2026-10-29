import { expect, it } from 'vitest'
import { isAccessView } from './access'
const status = { paired: true, state: 'lan-ok' }
it('distinguishes explicit empty access from unavailable and malformed replies', () => {
  expect(isAccessView({ status })).toBe(true)
  expect(isAccessView({ status, inventory: { clients: [] } })).toBe(true)
  for (const inventory of [null, {}, { clients: null }, { clients: [{}] }, { clients: [{ id: 1 }] }, { clients: [{ id: 'a' }, { id: 'a' }] }, { clients: [], omitted: -1 }]) expect(isAccessView({ status, inventory })).toBe(false)
  expect(isAccessView({ status: { paired: 'true', state: 'lan-ok' } })).toBe(false)
  expect(isAccessView({ status: { paired: false, state: 'unpaired' }, inventory: { clients: [{ id: 'prior-box' }] } })).toBe(false)
  expect(isAccessView({ status: { paired: false, state: 'unpaired' } })).toBe(true)
})
it('rejects forged self flags, invalid dates and unsafe render fields', () => {
  for (const client of [{ id: 'a', self: 'true' }, { id: 'a', name: {} }, { id: 'a', last_visit: -1 }, { id: 'a', paired_at: 1.5 }]) expect(isAccessView({ status, inventory: { clients: [client] } })).toBe(false)
  expect(isAccessView({ status, inventory: { clients: [{ id: 'a', self: true }, { id: 'b', self: true }] } })).toBe(false)
  expect(isAccessView({ status, inventory: { clients: [{ id: 'a', self: true, last_visit: 1700000000 }, { id: 'b', name: 'Duplicate name' }] } })).toBe(true)
})
