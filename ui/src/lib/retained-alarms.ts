import type { AlarmSample } from './types'

export type RetainedAlarmState = 'active' | 'archived'
export type RetainedAlarms = {
  state: RetainedAlarmState
  alarms: AlarmSample[]
  inventory_rows: number
  response_rows: number
  missing: number
  unexpected: number
  omitted: number
  complete: boolean
  membership_changed: boolean
  limit: 2000
  read_at: string
}

export function isRetainedAlarms(value: unknown, state: RetainedAlarmState): value is RetainedAlarms {
  if (!value || typeof value !== 'object') return false
  const view = value as RetainedAlarms
  if (view.state !== state || view.limit !== 2000 || typeof view.complete !== 'boolean' || typeof view.membership_changed !== 'boolean'
    || typeof view.read_at !== 'string' || !Number.isFinite(Date.parse(view.read_at))
    || !['inventory_rows', 'response_rows', 'missing', 'unexpected', 'omitted'].every(key => {
      const count = (view as unknown as Record<string, unknown>)[key]
      return typeof count === 'number' && Number.isSafeInteger(count) && count >= 0
    })) return false
  if (!Array.isArray(view.alarms) || view.alarms.length > view.limit || view.response_rows < view.alarms.length
    || !view.alarms.every(row => row && Number.isSafeInteger(row.aid) && row.aid > 0 && row.event == null
      && ['type', 'message', 'device_mac', 'device_ip', 'device_name'].every(key => (row as unknown as Record<string, unknown>)[key] == null || typeof (row as unknown as Record<string, unknown>)[key] === 'string')
      && (row.timestamp == null || Number.isFinite(row.timestamp) && row.timestamp > 0 && row.timestamp < 253402300800))
    || new Set(view.alarms.map(row => row.aid)).size !== view.alarms.length) return false
  // Refuse a completeness assertion that contradicts the supplied coverage.
  return !view.complete || !view.membership_changed && view.missing === 0 && view.unexpected === 0 && view.omitted === 0
    && view.inventory_rows === view.alarms.length && view.response_rows === view.alarms.length
}
