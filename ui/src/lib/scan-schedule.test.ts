import { describe, expect, it } from 'vitest'
import { initialScanScheduleDraft, isScanScheduleView, scanScheduleChanges, scanScheduleConfirmed, weeklyScanLabel, type ScanScheduleView } from './scan-schedule'
const view: ScanScheduleView = { cron: '5 9 * * 1', schedule: { weekday: 1, hour: 9, minute: 5 }, timezone: 'America/New_York', runtime_enabled: false, default_inclusion: false, include_vpn_networks: true, writable: true, revision: 'a'.repeat(64), scope_coverage: 'reported_inputs_only', limitations: [], read_at: '2026-10-26T12:00:00Z' }
describe('weekly scan schedule contract', () => {
  it('keeps custom cadence, missing policy and unknown flags distinct without guessed weekly defaults', () => {
    expect(isScanScheduleView(view)).toBe(true)
    const custom = { ...view, cron: '0 3 * * *', schedule: undefined }
    expect(isScanScheduleView(custom)).toBe(true)
    expect(initialScanScheduleDraft(custom)).toEqual({ weekday: '', hour: '', minute: '' })
    expect(isScanScheduleView({ ...view, writable: false, cron: undefined, schedule: undefined, timezone: undefined, runtime_enabled: undefined, default_inclusion: undefined })).toBe(true)
  })
  it('validates source scope, timezone and lifecycle-free weekly tuple rather than fabricating writability', () => {
    for (const change of [{ timezone: 'Unknown/zone' }, { timezone: undefined }, { cron: undefined }, { scope_coverage: 'all_targets' }, { revision: '' }, { runtime_enabled: 'false' }, { default_inclusion: 0 }, { schedule: { weekday: 7, hour: 1, minute: 1 } }, { schedule: { weekday: 1, hour: 9, minute: 7 } }, { schedule: { weekday: 1, hour: 24, minute: 1 } }]) expect(isScanScheduleView({ ...view, ...change })).toBe(false)
    expect(isScanScheduleView({ ...view, cron: '0 5 9 * * 1' })).toBe(true)
  })
  it('requires all three explicit bounded weekly fields and submits only the narrow schedule patch', () => {
    const draft = { weekday: '0', hour: '0', minute: '0' }
    expect(scanScheduleChanges(view, draft)).toEqual({ valid: true, changed: true, patch: { revision: view.revision, weekday: 0, hour: 0, minute: 0 } })
    expect(scanScheduleChanges(view, initialScanScheduleDraft(view)).changed).toBe(false)
    for (const change of [{ weekday: '' }, { weekday: '7' }, { hour: '24' }, { minute: '60' }, { minute: '1.5' }, { hour: '03' }]) expect(scanScheduleChanges(view, { ...draft, ...change }).valid).toBe(false)
    expect(weeklyScanLabel({ weekday: 0, hour: 0, minute: 0 }, 'America/New_York')).toBe('Sunday at 00:00 · America/New_York')
  })
  it('confirms requested cadence only while all independently reported gates and scope inputs stay unchanged', () => {
    const draft = { weekday: '0', hour: '0', minute: '0' }
    const result = { view: { ...view, cron: '0 0 * * 0', schedule: { weekday: 0, hour: 0, minute: 0 }, revision: 'b'.repeat(64) }, changed: true, attempted: true, outcome: 'stored_schedule_observed' }
    expect(scanScheduleConfirmed(view, result, draft)).toBe(true)
    expect(scanScheduleConfirmed(view, { ...result, outcome: 'unchanged', changed: false, attempted: false }, draft)).toBe(false)
    expect(scanScheduleConfirmed(view, { ...result, view: { ...result.view, revision: view.revision } }, draft)).toBe(false)
    expect(scanScheduleConfirmed(view, result, { weekday: '', hour: '', minute: '' })).toBe(false)
    for (const change of [{ timezone: 'UTC' }, { runtime_enabled: true }, { default_inclusion: true }, { include_vpn_networks: false }, { schedule: { weekday: 1, hour: 0, minute: 0 } }, { cron: '0 0 * * 1' }]) expect(scanScheduleConfirmed(view, { ...result, view: { ...result.view, ...change } }, draft)).toBe(false)
    for (const change of [{ outcome: 'uncertain' }, { attempted: false }, { changed: false }, { view: undefined }]) expect(scanScheduleConfirmed(view, { ...result, ...change }, draft)).toBe(false)
    expect(scanScheduleConfirmed(view, { view, outcome: 'unchanged', changed: false, attempted: false }, initialScanScheduleDraft(view))).toBe(true)
    expect(scanScheduleConfirmed(view, { view: { ...view, revision: 'b'.repeat(64) }, outcome: 'unchanged', changed: false, attempted: false }, initialScanScheduleDraft(view))).toBe(false)
  })
})
