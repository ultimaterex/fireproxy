import { describe, expect, it } from 'vitest'
import { isScanManagementView, isScanManagementResult, scanOutcomeMessage, type ScanManagementResult } from './scan-management'
const view = { devices: [{ mac: '02:00:00:00:00:01', label: 'Synthetic device' }], snapshot: { latest: { state: 'complete', findings: 0 } }, review_token: 'a'.repeat(64), review_expires_at: '2026-10-26T12:00:00Z', coverage: 'latest_reported_task_only', stop_scope: 'all_queued_and_scanning_tasks' }
describe('scan control observation contract', () => {
  it('allows explicit missing task and unavailable token without inventing idle or permission', () => {
    expect(isScanManagementView(view)).toBe(true)
    expect(isScanManagementView({ ...view, snapshot: null, review_token: undefined, review_expires_at: undefined })).toBe(true)
  })
  it('rejects unbounded or wrong scope, malformed targets, lifecycle and review token', () => {
    for (const change of [{ snapshot: undefined }, { coverage: 'all_tasks' }, { stop_scope: 'latest' }, { devices: [view.devices[0], view.devices[0]] }, { devices: [{ mac: 'invented', label: 'Synthetic' }] }, { snapshot: { latest: { state: 'idle' } } }, { snapshot: { latest: { findings: -1 } } }, { review_token: 'unsafe' }, { review_expires_at: undefined }, { review_token: undefined }]) expect(isScanManagementView({ ...view, ...change })).toBe(false)
  })
})
describe('scan outcome evidence', () => {
  const start: ScanManagementResult = { action: 'start', scope: 'single_host', attempted: true, outcome: 'new_matching_task_observed' }
  it('requires matching action, scope and attempted evidence for a successful start', () => {
    expect(isScanManagementResult(start, 'start')).toBe(true)
    for (const change of [{ action: 'stop_all' }, { scope: 'all_queued_and_scanning_tasks' }, { attempted: false }, { outcome: 'complete' }, { snapshot: { latest: { reported_hosts: null } } }]) expect(isScanManagementResult({ ...start, ...change }, 'start')).toBe(false)
    expect(scanOutcomeMessage(start)).toContain('does not prove ownership, completion or clean results')
  })
  it('never accepts a latest-task reply as proof of global stop', () => {
    const stop = { ...start, action: 'stop_all', scope: 'all_queued_and_scanning_tasks' }
    expect(isScanManagementResult(stop, 'stop_all')).toBe(false)
    const uncertain: ScanManagementResult = { ...stop, action: 'stop_all', scope: 'all_queued_and_scanning_tasks', outcome: 'uncertain' }
    expect(isScanManagementResult(uncertain, 'stop_all')).toBe(true)
    expect(scanOutcomeMessage(uncertain)).toContain('cannot establish that every queued and scanning task stopped')
    expect(isScanManagementResult({ ...uncertain, outcome: 'not_attempted' }, 'stop_all')).toBe(false)
    expect(isScanManagementResult({ ...uncertain, outcome: 'not_attempted', attempted: false }, 'stop_all')).toBe(true)
  })
})
