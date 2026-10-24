import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import type { ProtectionScopesView } from '@/lib/protection-scopes'
import { DevicePolicyInputs, DevicePolicyInputRows } from './DevicePolicyInputs'

const device = { mac: '02:00:00:00:00:AA', intf_uuid: 'synthetic-private-network', tag_ids: ['7'], user_tag_ids: [], device_tag_ids: [] }
const view: ProtectionScopesView = { service: 'adblock', runtime_enabled: true, scopes: [
  { kind: 'system', id: '0.0.0.0', label: 'System default', state: 'on', writable: true, revision: 'a' },
  { kind: 'device', id: device.mac, label: 'Synthetic private device', state: 'inherit', writable: true, revision: 'b' },
  { kind: 'tag', tag_type: 'group', id: '7', label: 'Synthetic private group', state: 'exclude', writable: true, revision: 'c' },
], omitted: 2, missing_inventories: ['networkProfiles'] }

describe('device policy input presentation', () => {
  it('shows direct/inherited candidate settings and absent inventory without asserting protection', () => {
    const html = renderToStaticMarkup(<DevicePolicyInputRows device={device} view={view} readAt={1700000000} timeZone="UTC" onOpenScope={() => {}} />)
    expect(html).toContain('Direct device')
    expect(html).toContain('Inherit')
    expect(html).toContain('Group membership')
    expect(html).toContain('Excluded')
    expect(html).toContain('Scope not in the returned policy inventory')
    expect(html).toContain('effective enforcement unknown')
    expect(html).toContain('2 policy scopes omitted')
    expect(html).toContain('Absent inputs are not evidence')
    expect(html).toContain('Open scope')
    expect(html).toContain('aria-label="Open scope: Ad Block · Direct device · Synthetic private device"')
    expect(html).toContain('aria-label="Open scope: Ad Block · Group membership · Synthetic private group"')
    expect(html).not.toContain('Protected')
    expect(html).not.toContain('PATCH')
  })
  it('uses named initial skeletons and keeps policy inputs separate from DAP and enforcement', () => {
    const html = renderToStaticMarkup(<DevicePolicyInputs device={device} anon={null} catalogStale />)
    expect(html).toContain('Loading Ad Block policy inputs')
    expect(html).toContain('Loading Safe Search policy inputs')
    expect(html).toContain('previous catalog response')
    expect(html).toContain('do not establish matching precedence or effective enforcement')
    expect(html).toContain('DAP target outcomes')
  })
  it('unmounts the identity reader under anonymity and rejects unvalidated device identities', () => {
    const hidden = renderToStaticMarkup(<DevicePolicyInputs device={device} anon={createAnon('policy-inputs-test')} />)
    expect(hidden).toContain('hidden in anonymity mode')
    for (const value of [device.mac, device.intf_uuid, 'Loading', 'Open scope']) expect(hidden).not.toContain(value)
    const invalid = renderToStaticMarkup(<DevicePolicyInputs device={{ mac: 'SECRET_ID' }} anon={null} />)
    expect(invalid).toContain('require a reported device identity')
    expect(invalid).not.toContain('SECRET_ID')
  })
})
