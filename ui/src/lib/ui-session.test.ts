import { afterEach, describe, expect, it, vi } from 'vitest'
import { decodeUiSession, encodeUiSession, readUiSession, writeUiSession } from './ui-session'

afterEach(() => vi.unstubAllGlobals())

function storage(raw: string | null = null) {
  let saved = raw
  vi.stubGlobal('sessionStorage', {
    getItem: () => saved,
    setItem: (_key: string, value: string) => { saved = value },
  })
  return () => saved
}

describe('reload UI session', () => {
  it('preserves retained alarm provenance and rejects invented source selectors', () => {
    storage()
    const session = readUiSession()
    for (const kind of ['alarm', 'archived-alarm'] as const) {
      session.stack = [{ kind: 'tab', tab: 'alarms' }, { kind, aid: 42, label: 'Captured record', source: 'retained' }]
      writeUiSession(session)
      expect(readUiSession().stack).toEqual(session.stack)
      storage(encodeUiSession({ ...session, stack: [session.stack[0], { ...session.stack[1], source: 'invented' }] }))
      expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
    }
  })

  it('restores archived alarm origins without accepting fractional identities', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'alarms' }, { kind: 'alarm-archive', label: 'Archived alarms' }, { kind: 'archived-alarm', aid: 42, label: 'Archived alarm' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
    storage(encodeUiSession({ ...session, stack: [session.stack[0], session.stack[1], { kind: 'archived-alarm', aid: 1.5, label: 'Invalid' }] }))
    expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
  })
  it('restores exact scan results and device drilldown, rejecting malformed IDs', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'protection' }, { kind: 'scan-result', id: 'a'.repeat(64), label: 'Scan result' }, { kind: 'device', mac: '02:00:00:00:00:01', label: 'Test' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
    storage(encodeUiSession({ ...session, stack: [{ kind: 'tab', tab: 'protection' }, { kind: 'scan-result', id: '../wrong', label: 'Scan result' }] }))
    expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
  })
  it('restores app creation and retained exact selections without restoring review', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'protection' }, { kind: 'category-controls', label: 'Category rules' }, { kind: 'app-block-create', label: 'Add app block' }]
    session.viewStates = new Map([['app-block-create', new Map<string, unknown>([['app-block.app', 'video'], ['app-block.scope', '["tag","7","user"]'], ['app-block.needsReload', true]])]])
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
    expect(readUiSession().viewStates).toEqual(session.viewStates)
  })
  it('restores category metadata under its original filtered list', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'protection' }, { kind: 'category-controls', label: 'Category rules' }, { kind: 'category-config', id: '42', label: 'Category metadata' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
  })
  it('retains a device and its nested flow explorer on reload', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'devices' }, { kind: 'device', mac: '02:00:00:00:00:01', label: 'Test' }, { kind: 'device-flows', mac: '02:00:00:00:00:01', label: 'Device flows' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
  })
  it('restores frozen flow details only with a valid snapshot identity', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'flows' }, { kind: 'flow', provider: 'agent-snapshot', snapshotID: 'b'.repeat(32), id: 'a'.repeat(64), scope: 'network', outcome: 'all', device: '', begin: 1700000000000, end: 1700000900000, label: 'Flow observation' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
    storage(encodeUiSession({ ...session, stack: [{ kind: 'tab', tab: 'flows' }, { ...session.stack[1], snapshotID: '../wrong' }] }))
    expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
  })
  it('restores upstream event details using a bounded opaque identity', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'events' }, { kind: 'upstream-event', id: 'a'.repeat(64), source: 'activity', begin: 1700000000000, end: 1700086400000, label: 'Event' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
  })
  it('round-trips list preferences including collapsed group Sets', () => {
    const states = new Map([['devices', new Map<string, unknown>([
      ['devices.sort', { key: 'download', dir: 'desc' }], ['devices.collapsed', new Set(['LAN'])],
    ])]])
    const restored = decodeUiSession(encodeUiSession(states)) as typeof states
    expect(restored.get('devices')?.get('devices.sort')).toEqual({ key: 'download', dir: 'desc' })
    expect(restored.get('devices')?.get('devices.collapsed')).toEqual(new Set(['LAN']))
  })

  it('keeps the originating list frame when reloading a detail', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'devices' }, { kind: 'group', id: '1', label: 'Lab' }, { kind: 'device', mac: '00:00:00:00:00:01', label: 'Test' }]
    session.query = 'test'
    session.wirelessMode = 'clients'
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
    expect(readUiSession().query).toBe('test')
    expect(readUiSession().wirelessMode).toBe('clients')
  })

  it('preserves Audit as the origin of UniFi settings', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'audit' }, { kind: 'settings-module', module: 'unifi-sync', label: 'UniFi' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
  })

  it('restores an alarm and its device drilldown under the Alarms origin', () => {
    storage()
    const session = readUiSession()
    session.stack = [{ kind: 'tab', tab: 'alarms' }, { kind: 'alarm', aid: 240, label: 'Security activity' }, { kind: 'device', mac: '02:00:00:00:00:01', label: 'Test' }]
    writeUiSession(session)
    expect(readUiSession().stack).toEqual(session.stack)
  })

  it('falls back safely on corrupt JSON and invalid route frames', () => {
    storage('{bad json')
    expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
    storage(JSON.stringify({ stack: [{ kind: 'tab', tab: 'made-up-screen' }] }))
    expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
    storage(JSON.stringify({ stack: [{ kind: 'tab', tab: 'devices' }, { kind: 'device' }] }))
    expect(readUiSession().stack).toEqual([{ kind: 'tab', tab: 'metrics' }])
  })

  it('continues working when storage is unavailable', () => {
    vi.stubGlobal('sessionStorage', { getItem: () => { throw new Error('blocked') }, setItem: () => { throw new Error('quota') } })
    expect(() => writeUiSession(readUiSession())).not.toThrow()
  })
})

it('retains shared policy uncertainty while rejecting malformed identities or lock values', () => {
  storage(encodeUiSession({ hostPolicyLocks: { '02:00:00:00:00:01': true, '02:00:00:00:00:02': false, '02:00:00:00:00:03': 'true', 'invalid': true } }))
  expect(readUiSession().hostPolicyLocks).toEqual({ '02:00:00:00:00:01': true })
})
it('migrates view-local policy locks once without restoring a cleared shared lock', () => {
  const views = new Map([
    [JSON.stringify([{ kind: 'tab', tab: 'devices' }, { kind: 'device', mac: '02:00:00:00:00:01' }]), new Map<string, unknown>([['device.policyUncertain', true]])],
    ['inventory', new Map<string, unknown>([['devices.policyLocks', { '02:00:00:00:00:02': true }]])],
    ['groups', new Map<string, unknown>([['groups.policyLocks', { '02:00:00:00:00:03': true }]])],
  ])
  storage(encodeUiSession({ viewStates: views }))
  expect(Object.keys(readUiSession().hostPolicyLocks)).toHaveLength(3)
  storage(encodeUiSession({ viewStates: views, hostPolicyLocks: {} }))
  expect(readUiSession().hostPolicyLocks).toEqual({})
})
