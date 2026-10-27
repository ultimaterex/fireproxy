import { describe, expect, it } from 'vitest'
import { defaultScanSelection, initialScanScopeDraft, isScanScopeView, scanScopeChanges, scanScopeConfirmed, type ScanScopeView } from './scan-scope'
const view: ScanScopeView = { cron: '0 3 * * 1', schedule: { weekday: 1, hour: 3, minute: 0 }, timezone: 'UTC', default_inclusion: false, include_vpn_networks: true, runtime_enabled: false, writable: true, revision: 'a'.repeat(64), scope_coverage: 'reported_inputs_only', limitations: [], read_at: '2026-10-27T12:00:00Z' }
describe('scan target selection review', () => {
  it('keeps false default inclusion separate from runtime disable and missing inputs', () => {
    expect(isScanScopeView(view)).toBe(true)
    expect(initialScanScopeDraft(view)).toEqual({ defaultInclusion: 'false', includeVPNNetworks: 'true' })
    expect(defaultScanSelection(false)).toContain('scoped selections still apply')
    expect(isScanScopeView({ ...view, default_inclusion: undefined })).toBe(false)
    expect(isScanScopeView({ ...view, schedule: undefined })).toBe(false)
    expect(isScanScopeView({ ...view, writable: false, schedule: undefined })).toBe(true)
  })
  it('requires explicit choices and confirms only exact flags with retained recurrence/runtime', () => {
    const draft = { defaultInclusion: 'true', includeVPNNetworks: 'false' }
    expect(scanScopeChanges(view, draft).patch).toEqual({ revision: view.revision, default_inclusion: true, include_vpn_networks: false })
    expect(scanScopeChanges(view, { ...draft, defaultInclusion: '' }).valid).toBe(false)
    const result = { view: { ...view, revision: 'b'.repeat(64), default_inclusion: true, include_vpn_networks: false }, attempted: true, changed: true, outcome: 'stored_scope_observed' }
    expect(scanScopeConfirmed(view, result, draft)).toBe(true)
    expect(scanScopeConfirmed(view, { ...result, changed: false, attempted: false, outcome: 'unchanged' }, draft)).toBe(false)
    expect(scanScopeConfirmed(view, { ...result, view: { ...result.view, revision: view.revision } }, draft)).toBe(false)
    const unchanged = { view, changed: false, attempted: false, outcome: 'unchanged' }
    expect(scanScopeConfirmed(view, unchanged, initialScanScopeDraft(view))).toBe(true)
    expect(scanScopeConfirmed(view, { ...unchanged, view: { ...view, revision: 'b'.repeat(64) } }, initialScanScopeDraft(view))).toBe(false)
    for (const patch of [{ default_inclusion: false }, { runtime_enabled: true }, { cron: '0 4 * * 1', schedule: { weekday: 1, hour: 4, minute: 0 } }, { timezone: 'America/New_York' }]) expect(scanScopeConfirmed(view, { ...result, view: { ...result.view, ...patch } }, draft)).toBe(false)
    expect(scanScopeConfirmed(view, { ...result, outcome: 'uncertain' }, draft)).toBe(false)
  })
})
