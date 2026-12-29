import { describe, expect, it } from 'vitest'
import { devicePolicyInputs, isPolicyInputsView, policyInputMAC, type DevicePolicyMembership } from './device-policy-inputs'
import type { ProtectionScope, ProtectionScopesView } from './protection-scopes'

const mac = '02:00:00:00:00:AA'
const scope = (kind: ProtectionScope['kind'], id: string, state: string, tag_type?: string): ProtectionScope => ({ kind, id, state, tag_type, label: `Synthetic ${kind} ${id}`, revision: 'a'.repeat(64), writable: true })
const view: ProtectionScopesView = { service: 'adblock', runtime_enabled: true, scopes: [scope('system', '0.0.0.0', 'off'), scope('device', mac, 'inherit'), scope('network', 'lan-one', 'on'), scope('tag', '7', 'exclude', 'group'), scope('tag', '8', 'on', 'user'), scope('tag', '9', 'unset', 'device'), scope('tag', '10', 'on', 'ssid')] }
const device: DevicePolicyMembership = { mac: mac.toLowerCase(), intf_uuid: 'lan-one', tag_ids: ['7'], user_tag_ids: ['8'], device_tag_ids: ['9'] }

describe('reported device policy inputs', () => {
  it('rejects malformed or cross-service responses before joining memberships', () => {
    expect(isPolicyInputsView(view, 'adblock')).toBe(true)
    for (const value of [null, { ...view, service: 'safe_search' }, { ...view, scopes: [null] }, { ...view, scopes: [{ ...view.scopes[0], id: '../unsafe' }] }, { ...view, omitted: -1 }, { ...view, missing_inventories: 'unknown' }]) {
      expect(isPolicyInputsView(value, 'adblock')).toBe(false)
    }
  })
  it('joins exact typed memberships and direct/system settings without resolving precedence', () => {
    const result = devicePolicyInputs(device, view)
    expect(result.rows.map(row => [row.relation, row.state])).toEqual([
      ['System default', 'off'], ['Direct device', 'inherit'], ['Network membership', 'on'], ['Group membership', 'exclude'], ['User membership', 'on'], ['Device-tag membership', 'unset'],
    ])
    expect(result.unresolved).toBe(0)
    expect(result.rows.every(row => row.selection?.service === 'adblock')).toBe(true)
    expect(result).not.toHaveProperty('effective')
    expect(result.rows).not.toContainEqual(expect.objectContaining({ key: 'tag/ssid/10' }))
  })
  it('never guesses membership from matching labels, tag IDs of another kind or name', () => {
    const result = devicePolicyInputs({ ...device, intf_uuid: 'LAN-ONE', tag_ids: ['8'], user_tag_ids: [], device_tag_ids: [] }, view)
    expect(result.rows.find(row => row.relation === 'Network membership')?.state).toBeUndefined()
    expect(result.rows.find(row => row.relation === 'Group membership')?.state).toBeUndefined()
    expect(result.unresolved).toBe(2)
  })
  it('keeps missing scopes and unknown membership distinct from explicit empty arrays', () => {
    const missing = devicePolicyInputs({ mac }, { ...view, scopes: [] })
    expect(missing.rows).toHaveLength(2)
    expect(missing.rows.every(row => row.state == null && row.selection == null)).toBe(true)
    expect(missing.unknownMemberships).toEqual(['Network', 'Groups', 'Users', 'Device tags'])
    expect(devicePolicyInputs({ mac, tag_ids: [], user_tag_ids: [], device_tag_ids: [] }, view).unknownMemberships).toEqual(['Network'])
  })
  it('does not select an arbitrary duplicate policy identity', () => {
    const result = devicePolicyInputs(device, { ...view, scopes: [...view.scopes, scope('tag', '7', 'on', 'group')] })
    expect(result.rows.find(row => row.relation === 'Group membership')?.selection).toBeUndefined()
    expect(result.rows.find(row => row.relation === 'Group membership')?.state).toBeUndefined()
  })
  it('does not open a scope editor when its kind/id would select multiple tag types', () => {
    const result = devicePolicyInputs(device, { ...view, scopes: [...view.scopes, scope('tag', '7', 'on', 'user')] })
    const group = result.rows.find(row => row.relation === 'Group membership')
    expect(group?.state).toBe('exclude')
    expect(group?.selection).toBeUndefined()
  })
  it('bounds membership joins, excludes malformed IDs and deduplicates repeated memberships', () => {
    const result = devicePolicyInputs({ mac, tag_ids: ['7', '7', '../SECRET', ...Array.from({ length: 200 }, (_, i) => `group-${i}`)] }, view)
    expect(result.rows).toHaveLength(128)
    expect(result.rows.filter(row => row.key === 'tag/group/7')).toHaveLength(1)
    expect(result.invalidMemberships).toBe(1)
    expect(result.omittedMemberships).toBe(75)
    expect(JSON.stringify(result)).not.toContain('../SECRET')
    expect(policyInputMAC('unvalidated-private-id')).toBe('')
  })
})
