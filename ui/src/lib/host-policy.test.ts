import { expect, it } from 'vitest'
import { confirmsHostPolicy, hostPolicyGroup, isHostPolicy } from './host-policy'
const mac = '02:00:00:00:00:01'
const policy = { mac, monitor: false, isolated: false, emergency: true, family: false, tags: ['20', '10'], known: { monitor: true, isolation: true, emergency: true, family: true, tags: true } }
it('treats omitted known tags as an empty reported set rather than stale catalog membership', () => {
  expect(hostPolicyGroup({ ...policy, tags: undefined }, ['stale'])).toBe('')
  expect(hostPolicyGroup({ ...policy, tags: [] }, ['stale'])).toBe('')
  expect(hostPolicyGroup(policy, ['stale'])).toBe('20')
  expect(hostPolicyGroup({ ...policy, tags: undefined, known: {} }, ['stale'])).toBe('stale')
})
it('requires exact identity, field presence, value and implied emergency changes', () => {
  expect(confirmsHostPolicy(policy, mac, { emergency: true })).toBe(true)
  expect(confirmsHostPolicy({ ...policy, monitor: true }, mac, { emergency: true })).toBe(false)
  expect(confirmsHostPolicy({ ...policy, known: { emergency: true } }, mac, { emergency: true })).toBe(false)
  expect(confirmsHostPolicy({ ...policy, known: {} }, mac, { family: false })).toBe(false)
  expect(confirmsHostPolicy({ ...policy, mac: '02:00:00:00:00:02' }, mac, { family: false })).toBe(false)
  expect(confirmsHostPolicy(policy, mac, { family: true })).toBe(false)
  expect(confirmsHostPolicy(policy, mac, { family: false })).toBe(true)
})
it('compares complete tag sets without order, delimiter collision or duplicate loss', () => {
  expect(confirmsHostPolicy(policy, mac, { tags: ['10', '20'] })).toBe(true)
  expect(confirmsHostPolicy(policy, mac, { tags: ['10'] })).toBe(false)
  expect(confirmsHostPolicy(policy, mac, { tags: ['10', '10'] })).toBe(false)
  expect(confirmsHostPolicy({ ...policy, tags: ['a\0b'] }, mac, { tags: ['a', 'b'] })).toBe(false)
})
it('rejects malformed success and keeps valid unknown observations distinct', () => {
  for (const value of [null, {}, { ...policy, tags: '10' }, { ...policy, tags: [10] }, { ...policy, monitor: 'false' }, { ...policy, known: { family: 'true' } }]) expect(isHostPolicy(value, mac)).toBe(false)
  expect(isHostPolicy({ ...policy, known: {} }, mac)).toBe(true)
  expect(confirmsHostPolicy({ ...policy, known: {} }, mac, { isolation: false })).toBe(false)
})

it('does not treat a known marker as proof of an absent boolean value', () => {
  for (const key of ['emergency', 'adblock', 'family']) {
    expect(isHostPolicy({ ...policy, [key]: undefined, known: { [key]: true } }, mac)).toBe(false)
    expect(isHostPolicy({ ...policy, [key]: null }, mac)).toBe(false)
  }
  expect(isHostPolicy({ ...policy, known: null }, mac)).toBe(true)
  expect(isHostPolicy({ ...policy, note: null }, mac)).toBe(false)
  expect(isHostPolicy({ ...policy, tags: null }, mac)).toBe(false)
})
