export type ProtectionService = 'adblock' | 'safe_search'
export type ProtectionScopeKind = 'system' | 'device' | 'tag' | 'network'
export type ProtectionScopeSelection = { service: ProtectionService; scopeKind: ProtectionScopeKind; id: string }
export type ProtectionScope = { kind: ProtectionScopeKind; id: string; label: string; tag_type?: string; state: string; revision: string; writable: boolean }
export type ProtectionScopesView = { service: ProtectionService; runtime_enabled?: boolean; scopes: ProtectionScope[]; omitted?: number; missing_inventories?: string[] }
export const protectionServiceLabel = (service: ProtectionService) => service === 'adblock' ? 'Ad Block' : 'Safe Search'
export function protectionScopeLabel(scope: ProtectionScope) { return scope.kind === 'system' ? 'System default' : scope.kind === 'device' ? 'Device' : scope.kind === 'network' ? 'Network' : ({ group: 'Group', user: 'User', device: 'Device tag', ssid: 'SSID tag' }[scope.tag_type || ''] || 'Tag') }
export const protectionOverrideLabel = (state: string) => ({ on: 'On override', off: 'Off default', inherit: 'Inherit', exclude: 'Excluded', unset: 'Not configured', unknown: 'Unknown' }[state] || 'Unknown')
export function protectionScopeChanges(service: ProtectionService, scope: ProtectionScope, state: string) {
  const choices = scope.kind === 'system' ? ['on', 'off'] : ['on', 'inherit', 'exclude']
  const baseline = choices.includes(scope.state) ? scope.state : ''
  return { valid: scope.writable && choices.includes(state), changed: state !== baseline, patch: { service, kind: scope.kind, id: scope.id, revision: scope.revision, state } }
}
