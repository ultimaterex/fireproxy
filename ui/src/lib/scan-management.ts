import type { PassiveScanTask } from './passive-scan'
import { isProtectionEnvelope } from './protection-read'

export type ScanAction = 'start' | 'stop_all'
export type ManagedScanSnapshot = { last_completed?: number; latest?: PassiveScanTask }
export type ScanManagementView = {
  devices: { mac: string; label: string }[]
  snapshot: ManagedScanSnapshot | null
  review_token?: string
  review_expires_at?: string
  coverage: 'latest_reported_task_only'
  stop_scope: 'all_queued_and_scanning_tasks'
}
export type ScanManagementResult = {
  action: ScanAction
  scope: 'single_host' | 'all_queued_and_scanning_tasks'
  outcome: 'not_attempted' | 'uncertain' | 'new_matching_task_observed'
  attempted: boolean
  snapshot?: ManagedScanSnapshot
}
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value)
const mac = (value: unknown) => typeof value === 'string' && /^(?:[A-F0-9]{2}:){5}[A-F0-9]{2}$/.test(value)
function snapshot(value: unknown): value is ManagedScanSnapshot {
  return object(value) && isProtectionEnvelope({ status: { paired: true }, snapshot: { controls: [], scan: value } })
    && (!(value as ManagedScanSnapshot)?.latest?.state || ['queued', 'scanning', 'complete', 'stopped'].includes((value as ManagedScanSnapshot).latest!.state!))
}
export function isScanManagementView(value: unknown): value is ScanManagementView {
  if (!object(value) || value.coverage !== 'latest_reported_task_only' || value.stop_scope !== 'all_queued_and_scanning_tasks'
    || !Array.isArray(value.devices) || value.devices.length > 10000 || !value.devices.every(device => object(device) && mac(device.mac) && typeof device.label === 'string' && device.label.length > 0 && device.label.length <= 256)
    || new Set(value.devices.map(device => device.mac)).size !== value.devices.length || value.snapshot !== null && !snapshot(value.snapshot)) return false
  return value.review_token === undefined && value.review_expires_at === undefined
    || typeof value.review_token === 'string' && /^[a-f0-9]{64}$/.test(value.review_token)
      && typeof value.review_expires_at === 'string' && Number.isFinite(Date.parse(value.review_expires_at))
}
export function isScanManagementResult(value: unknown, action: ScanAction): value is ScanManagementResult {
  if (!object(value) || value.action !== action || value.scope !== (action === 'start' ? 'single_host' : 'all_queued_and_scanning_tasks')
    || typeof value.attempted !== 'boolean' || value.snapshot !== undefined && !snapshot(value.snapshot)) return false
  if (value.outcome === 'not_attempted') return value.attempted === false
  if (value.outcome === 'uncertain') return value.attempted === true
  return action === 'start' && value.outcome === 'new_matching_task_observed' && value.attempted === true
}
export function scanOutcomeMessage(result: ScanManagementResult): string {
  if (result.outcome === 'new_matching_task_observed') return 'A new matching scan task was observed. This does not prove ownership, completion or clean results.'
  if (result.outcome === 'not_attempted') return 'The scan operation was not attempted. Reload controls and review current observations before submitting again.'
  return result.action === 'stop_all'
    ? 'Stop-all outcome is uncertain. A latest-task reply cannot establish that every queued and scanning task stopped. Inspect observations before reviewing another request; do not retry automatically.'
    : 'Scan-start outcome is uncertain. Inspect observations before reviewing another request; do not retry automatically.'
}
