import type { AlarmSample } from './types'

export type AlarmArchiveView = { alarms: AlarmSample[]; response_rows: number; omitted: number; limit_reached: boolean; read_at: number }
export function isAlarmArchiveView(value: unknown): value is AlarmArchiveView {
  if (!value || typeof value !== 'object') return false
  const view = value as AlarmArchiveView
  return Array.isArray(view.alarms) && view.alarms.length <= 500 && view.alarms.every(row => row && Number.isSafeInteger(row.aid) && row.aid > 0 && row.event == null
    && ['type', 'message', 'device_mac', 'device_ip', 'device_name'].every(key => (row as unknown as Record<string, unknown>)[key] == null || typeof (row as unknown as Record<string, unknown>)[key] === 'string')
    && (row.timestamp == null || Number.isFinite(row.timestamp) && row.timestamp > 0 && row.timestamp < 253402300800))
    && new Set(view.alarms.map(row => row.aid)).size === view.alarms.length
    && Number.isSafeInteger(view.response_rows) && view.response_rows >= 0 && Number.isSafeInteger(view.omitted) && view.omitted >= 0
    && view.response_rows === view.alarms.length + view.omitted && typeof view.limit_reached === 'boolean'
    && view.limit_reached === (view.response_rows >= 500) && Number.isSafeInteger(view.read_at) && view.read_at > 0 && view.read_at < 253402300800
}
