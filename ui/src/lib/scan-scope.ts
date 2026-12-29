import { isScanScheduleView, type ScanScheduleView } from './scan-schedule'
export type ScanScopeView = ScanScheduleView
export type ScanScopeDraft = { defaultInclusion: string; includeVPNNetworks: string }
export type ScanScopeResult = { view: ScanScopeView; changed: boolean; attempted: boolean; outcome: 'unchanged' | 'stored_scope_observed' }
export function isScanScopeView(value: unknown): value is ScanScopeView {
  return isScanScheduleView(value) && (!value.writable || !!value.schedule && typeof value.default_inclusion === 'boolean' && typeof value.include_vpn_networks === 'boolean')
}
export function initialScanScopeDraft(v: ScanScopeView): ScanScopeDraft { return { defaultInclusion: v.default_inclusion === undefined ? '' : String(v.default_inclusion), includeVPNNetworks: v.include_vpn_networks === undefined ? '' : String(v.include_vpn_networks) } }
export function scanScopeChanges(v: ScanScopeView, d: ScanScopeDraft) {
  const initial = initialScanScopeDraft(v)
  return { valid: [d.defaultInclusion, d.includeVPNNetworks].every(x => x === 'true' || x === 'false'), changed: d.defaultInclusion !== initial.defaultInclusion || d.includeVPNNetworks !== initial.includeVPNNetworks, patch: { revision: v.revision, default_inclusion: d.defaultInclusion === 'true', include_vpn_networks: d.includeVPNNetworks === 'true' } }
}
export function scanScopeConfirmed(before: ScanScopeView, value: unknown, draft: ScanScopeDraft): value is ScanScopeResult {
  if (!scanScopeChanges(before, draft).valid || !value || typeof value !== 'object') return false
  const v = value as ScanScopeResult
  const changes = scanScopeChanges(before, draft)
  return isScanScopeView(v.view) && v.view.writable && (v.outcome === 'stored_scope_observed' && changes.changed && v.changed === true && v.attempted === true && v.view.revision !== before.revision || v.outcome === 'unchanged' && !changes.changed && v.changed === false && v.attempted === false && v.view.revision === before.revision) && v.view.default_inclusion === (draft.defaultInclusion === 'true') && v.view.include_vpn_networks === (draft.includeVPNNetworks === 'true') && v.view.cron === before.cron && v.view.timezone === before.timezone && v.view.runtime_enabled === before.runtime_enabled
}
export const defaultScanSelection = (value?: boolean) => value === undefined ? 'Unknown' : value ? 'Include by system default' : 'Not included by the system default; scoped selections still apply'
