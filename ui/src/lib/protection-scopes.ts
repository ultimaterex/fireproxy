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

const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
export function isProtectionScope(v: unknown): v is ProtectionScope {
 return object(v) && ['system','device','tag','network'].includes(String(v.kind)) && typeof v.id === 'string' && typeof v.label === 'string' && ['on','off','inherit','exclude','unset','unknown'].includes(String(v.state)) && typeof v.revision === 'string' && !!v.revision.trim() && typeof v.writable === 'boolean' && (v.tag_type === undefined || typeof v.tag_type === 'string')
}
export function isProtectionScopesView(v: unknown, service: ProtectionService): v is ProtectionScopesView {
 if (!object(v) || v.service !== service || !Array.isArray(v.scopes) || v.runtime_enabled !== undefined && typeof v.runtime_enabled !== 'boolean' || v.omitted !== undefined && (!Number.isSafeInteger(v.omitted) || (v.omitted as number) < 0) || v.missing_inventories !== undefined && (!Array.isArray(v.missing_inventories) || !v.missing_inventories.every(item => typeof item === 'string'))) return false
 const ids = new Set<string>()
 return v.scopes.every(row => { if (!isProtectionScope(row)) return false; const key=JSON.stringify([row.kind,row.id]); if(ids.has(key)) return false; ids.add(key); return true })
}
