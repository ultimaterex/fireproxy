import type { Device } from './types'
import type { ProtectionScope, ProtectionScopesView, ProtectionScopeSelection, ProtectionService } from './protection-scopes'

export type DevicePolicyMembership = Pick<Device, 'mac' | 'intf_uuid' | 'tag_ids' | 'user_tag_ids' | 'device_tag_ids'>
export type DevicePolicyInput = {
  key: string
  relation: 'System default' | 'Direct device' | 'Network membership' | 'Group membership' | 'User membership' | 'Device-tag membership'
  label: string
  state?: string
  selection?: ProtectionScopeSelection
}
const scopeID = /^[A-Za-z0-9._:-]{1,128}$/
export const policyInputMAC = (value: string) => /^(?:[a-f0-9]{2}:){5}[a-f0-9]{2}$/i.test(value) ? value.toUpperCase() : ''
const maxInputs = 128

export function isPolicyInputsView(value: unknown, service: ProtectionService): value is ProtectionScopesView {
  if (!value || typeof value !== 'object') return false
  const view = value as Partial<ProtectionScopesView>
  return view.service === service && Array.isArray(view.scopes) && view.scopes.length <= 2048
    && view.scopes.every(scope => scope && ['system', 'device', 'network', 'tag'].includes(scope.kind)
      && typeof scope.id === 'string' && scopeID.test(scope.id)
      && typeof scope.label === 'string' && scope.label.length <= 2048
      && typeof scope.state === 'string' && scope.state.length <= 64
      && (scope.tag_type == null || typeof scope.tag_type === 'string' && scope.tag_type.length <= 64))
    && (view.omitted == null || Number.isSafeInteger(view.omitted) && view.omitted >= 0)
    && (view.missing_inventories == null || Array.isArray(view.missing_inventories) && view.missing_inventories.length <= 16 && view.missing_inventories.every(value => typeof value === 'string'))
}

// These are exact catalog membership joins, not policy matching, precedence or
// effective enforcement. Never expand names, subnet matches or transitive tags.
export function devicePolicyInputs(device: DevicePolicyMembership, view: ProtectionScopesView) {
  const rows: DevicePolicyInput[] = []
  const unknownMemberships: string[] = []
  let omittedMemberships = 0
  let invalidMemberships = 0
  const add = (relation: DevicePolicyInput['relation'], kind: ProtectionScope['kind'], id: string, tagType = '') => {
    if (rows.length >= maxInputs) { omittedMemberships++; return }
    const candidates = view.scopes.filter(scope => scope.kind === kind && (kind === 'device' ? policyInputMAC(scope.id) === id : scope.id === id)
      && (kind !== 'tag' || scope.tag_type === tagType))
    const scope = candidates.length === 1 ? candidates[0] : undefined
    const navigable = scope && view.scopes.filter(candidate => candidate.kind === scope.kind && candidate.id === scope.id).length === 1
    rows.push({ key: `${kind}/${tagType}/${id}`, relation, label: scope?.label || (kind === 'system' ? 'System default' : id), state: scope?.state,
      selection: scope && navigable ? { service: view.service, scopeKind: scope.kind, id: scope.id } : undefined })
  }
  add('System default', 'system', '0.0.0.0')
  const mac = policyInputMAC(device.mac)
  if (mac) add('Direct device', 'device', mac)
  else unknownMemberships.push('Device identity')
  if (device.intf_uuid && scopeID.test(device.intf_uuid)) add('Network membership', 'network', device.intf_uuid)
  else unknownMemberships.push('Network')
  for (const [values, tagType, relation, label] of [
    [device.tag_ids, 'group', 'Group membership', 'Groups'],
    [device.user_tag_ids, 'user', 'User membership', 'Users'],
    [device.device_tag_ids, 'device', 'Device-tag membership', 'Device tags'],
  ] as const) {
    if (!values) { unknownMemberships.push(label); continue }
    for (const id of [...new Set(values)].sort()) {
      if (!scopeID.test(id)) { invalidMemberships++; continue }
      add(relation, 'tag', id, tagType)
    }
  }
  return { rows, unknownMemberships, omittedMemberships, invalidMemberships, unresolved: rows.filter(row => !row.selection).length }
}

export const policyInputServices: ProtectionService[] = ['adblock', 'safe_search']
