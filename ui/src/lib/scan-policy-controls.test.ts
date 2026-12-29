import { describe, expect, it } from 'vitest'
import { isScanPolicyControls, scanPolicyConfirmed, type ScanPolicyControls } from './scan-policy-controls'

const view: ScanPolicyControls = {
  context: { cron: '0 3 * * 1', schedule: { weekday: 1, hour: 3, minute: 0 }, timezone: 'UTC', default_inclusion: false, include_vpn_networks: true, runtime_enabled: false, writable: true, revision: 'a'.repeat(64), scope_coverage: 'reported_inputs_only', limitations: [], read_at: '2026-10-27T12:00:00Z' },
  scopes: [{ kind: 'device', id: '02:00:00:00:00:01', label: 'Device', state: 'include', writable: true }], revision: 'b'.repeat(64), omitted: 0, missing_inventories: [], runtime_writable: true, runtime_override: false,
}
describe('scan policy confirmation', () => {
  it('rejects duplicate and malformed scope inventories', () => {
    expect(isScanPolicyControls(view)).toBe(true)
    expect(isScanPolicyControls({ ...view, scopes: [...view.scopes, view.scopes[0]] })).toBe(false)
    expect(isScanPolicyControls({ ...view, revision: 'bad' })).toBe(false)
    expect(isScanPolicyControls({ ...view, context: { ...view.context, writable: false, schedule: undefined, cron: undefined, timezone: undefined } })).toBe(true)
  })
  it('requires a changed revision and exact scoped readback without unrelated drift', () => {
    const change = { kind: 'override' as const, scope: view.scopes[0], state: 'exclude' as const }
    const after = { ...view, revision: 'c'.repeat(64), scopes: [{ ...view.scopes[0], state: 'exclude' as const }] }
    const result = { view: after, changed: true, attempted: true, outcome: 'stored_override_observed' }
    expect(scanPolicyConfirmed(view, result, change)).toBe(true)
    expect(scanPolicyConfirmed(view, { ...result, view: { ...after, revision: view.revision } }, change)).toBe(false)
    expect(scanPolicyConfirmed(view, { ...result, attempted: false }, change)).toBe(false)
    expect(scanPolicyConfirmed(view, { ...result, view: { ...after, runtime_override: true } }, change)).toBe(false)
  })
})
