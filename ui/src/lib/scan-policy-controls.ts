import { isScanScopeView, type ScanScopeView } from './scan-scope'

export type ScanOverride = { kind: 'device' | 'network' | 'tag'; id: string; label: string; state: 'unset' | 'include' | 'inherit' | 'exclude' | 'unknown'; writable: boolean }
export type ScanPolicyControls = { context: ScanScopeView; scopes: ScanOverride[]; revision: string; omitted: number; missing_inventories: string[]; runtime_override?: boolean; runtime_writable: boolean }
export type ScanPolicyChange = { kind: 'override'; scope: ScanOverride; state: 'include' | 'inherit' | 'exclude' } | { kind: 'runtime'; enabled: boolean }
const object = (x: unknown): x is Record<string, unknown> => !!x && typeof x === 'object' && !Array.isArray(x)
export function isScanPolicyControls(x: unknown): x is ScanPolicyControls {
  if (!object(x) || !isScanScopeView(x.context) || typeof x.revision !== 'string' || !/^[a-f0-9]{64}$/.test(x.revision) || !Number.isSafeInteger(x.omitted) || (x.omitted as number) < 0 || !Array.isArray(x.missing_inventories) || !x.missing_inventories.every(v => typeof v === 'string') || typeof x.runtime_writable !== 'boolean' || x.runtime_override !== undefined && typeof x.runtime_override !== 'boolean' || !Array.isArray(x.scopes) || x.scopes.length > 2048) return false
  const keys = new Set<string>()
  return x.scopes.every(row => {
    if (!object(row) || !['device', 'network', 'tag'].includes(String(row.kind)) || typeof row.id !== 'string' || !row.id || row.id.length > 128 || typeof row.label !== 'string' || row.label.length > 512 || !['unset', 'include', 'inherit', 'exclude', 'unknown'].includes(String(row.state)) || typeof row.writable !== 'boolean') return false
    const key = `${row.kind}/${row.id}`
    if (keys.has(key)) return false
    keys.add(key)
    return true
  })
}
export function scanPolicyConfirmed(before: ScanPolicyControls, value: unknown, change: ScanPolicyChange): value is { view: ScanPolicyControls } {
  if (!object(value) || !isScanPolicyControls(value.view) || value.changed !== true || value.attempted !== true || value.view.revision === before.revision) return false
  const after = value.view
  const context = (v: ScanPolicyControls) => [v.context.cron, v.context.timezone, v.context.default_inclusion, v.context.include_vpn_networks, v.omitted, v.missing_inventories]
  if (JSON.stringify(context(before)) !== JSON.stringify(context(after))) return false
  if (change.kind === 'runtime') return value.outcome === 'reported_runtime_observed' && after.runtime_override === change.enabled && after.context.runtime_enabled === change.enabled && JSON.stringify(before.scopes) === JSON.stringify(after.scopes)
  const old = before.scopes.find(s => s.kind === change.scope.kind && s.id === change.scope.id)
  const row = after.scopes.find(s => s.kind === change.scope.kind && s.id === change.scope.id)
  const expected = before.scopes.map(s => s.kind === change.scope.kind && s.id === change.scope.id ? { ...s, state: change.state } : s)
  return value.outcome === 'stored_override_observed' && !!old?.writable && old.state !== change.state && !(old.state === 'unset' && change.state === 'inherit') && !!row && row.state === change.state && JSON.stringify(expected) === JSON.stringify(after.scopes) && before.runtime_override === after.runtime_override && before.context.runtime_enabled === after.context.runtime_enabled
}
