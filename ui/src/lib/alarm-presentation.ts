import { alarmZone } from './alarm-summary'

const labels: Record<string, string> = {
    INTEL: 'Security activity', MALWARE: 'Security activity', BRO_NOTICE: 'Security notice',
    LARGE_UPLOAD: 'Abnormal upload', LARGE_UPLOAD_2: 'Abnormal upload',
    OVER_DATA_PLAN_USAGE: 'Data usage', BANDWIDTH_USAGE: 'Large bandwidth usage',
    LARGE_BANDWIDTH_USAGE: 'Large bandwidth usage', ABNORMAL_BANDWIDTH_USAGE: 'Large bandwidth usage',
    NEW_DEVICE: 'New device', PORN: 'Adult content', VIDEO: 'Video activity',
    GAME: 'Gaming activity', VPN_CLIENT_CONNECTION: 'VPN connection',
}

export function knownAlarmType(type?: string): boolean {
  return Object.hasOwn(labels, type?.replace(/^ALARM_/i, '').toUpperCase() || '')
}

export function alarmTypeLabel(type?: string): string {
  const key = type?.replace(/^ALARM_/i, '').toUpperCase() || ''
  return labels[key] || (key ? key.toLowerCase().replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase()) : 'Alarm')
}

export function alarmTime(timestamp?: number, timeZone?: string): string {
  if (timestamp == null || !Number.isFinite(timestamp) || timestamp <= 0) return 'Time unavailable'
  const date = new Date(timestamp > 1e12 ? timestamp : timestamp * 1000)
  return Number.isNaN(date.getTime()) ? 'Time unavailable' : date.toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', ...(timeZone === undefined ? {} : { timeZone: alarmZone(timeZone) }) })
}
