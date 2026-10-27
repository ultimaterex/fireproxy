export type MSPAlarm = { aid: number; type_code: number; message: string; timestamp: number; reported_status?: number; device_mac?: string; device_ip?: string; device_name?: string }
export type MSPCapture = { source: 'msp_paginated_alarms'; coverage: 'cursor_traversal_only'; period: string; state: string; begin: number; end: number; alarms: MSPAlarm[]; pages: number; source_rows: number; duplicate_rows: number; traversal_complete: boolean; failure_reason?: string; started_at: string; read_at: string; max_records: 10000; max_pages: 20 }
const reasons = new Set(['configuration-unavailable', 'source-auth-denied', 'source-rate-limited', 'source-timeout', 'source-unavailable', 'source-redirect-denied', 'invalid-response', 'scope-mismatch', 'duplicate-conflict', 'cursor-loop', 'page-limit-exceeded', 'record-limit-exceeded', 'response-limit-exceeded'])
const integer = (x: unknown): x is number => Number.isSafeInteger(x)
const object = (x: unknown): x is Record<string, unknown> => x != null && typeof x === 'object' && !Array.isArray(x)
export function isMSPCapture(value: unknown, period: string, state: string): value is MSPCapture {
  if (!object(value)) return false
  const v = value
  const duration = { '24h': 86400, '7d': 604800, '30d': 2592000 }[period]
  if (!duration || !['active', 'archived'].includes(state) || v.source !== 'msp_paginated_alarms' || v.coverage !== 'cursor_traversal_only' || v.period !== period || v.state !== state || !integer(v.begin) || !integer(v.end) || v.begin <= 0 || v.end > 253402300799 || v.end - v.begin !== duration || !Array.isArray(v.alarms) || v.alarms.length > 10000 || v.max_records !== 10000 || v.max_pages !== 20 || !integer(v.pages) || v.pages < 0 || v.pages > 20 || !integer(v.source_rows) || !integer(v.duplicate_rows) || v.duplicate_rows < 0 || v.source_rows !== v.alarms.length + v.duplicate_rows || v.source_rows > v.pages * 500 || typeof v.started_at !== 'string' || !Number.isFinite(Date.parse(v.started_at)) || typeof v.read_at !== 'string' || !Number.isFinite(Date.parse(v.read_at))) return false
  if (typeof v.traversal_complete !== 'boolean' || (v.traversal_complete ? !!v.failure_reason || v.pages < 1 : !reasons.has(String(v.failure_reason)))) return false
  const ids = new Set<number>()
  return v.alarms.every(a => {
    if (!object(a) || !integer(a.aid) || a.aid < 1 || ids.has(a.aid) || !integer(a.type_code) || a.type_code < 1 || typeof a.timestamp !== 'number' || !Number.isFinite(a.timestamp) || a.timestamp < (v.begin as number) || a.timestamp >= (v.end as number) || typeof a.message !== 'string' || a.message.length > 4096 || a.reported_status !== undefined && a.reported_status !== (state === 'active' ? 1 : 2)) return false
    for (const key of ['device_mac', 'device_ip', 'device_name']) if (a[key] !== undefined && (typeof a[key] !== 'string' || (a[key] as string).length > 256)) return false
    ids.add(a.aid); return true
  })
}

// Official MSP numeric alarm types; unknown future codes remain visible.
const typeNames: Record<number, string> = { 1: 'Security Activity', 2: 'Abnormal Upload', 3: 'Large Bandwidth Usage', 4: 'Monthly Data Plan', 5: 'New Device', 6: 'Device Back Online', 7: 'Device Offline', 8: 'Video Activity', 9: 'Gaming Activity', 10: 'Porn Activity', 11: 'VPN Activity', 12: 'VPN Connection Restored', 13: 'VPN Connection Error', 14: 'Open Port', 15: 'Internet Connectivity Update', 16: 'Large Upload' }
export const mspTypeName = (code: number) => typeNames[code] ?? `Unknown type ${code}`
export const mspDay = (timestamp: number) => new Date(timestamp * 1000).toISOString().slice(0, 10)
export function mspBreakdown(rows: MSPAlarm[]) {
  const types = new Map<number, number>(), days = new Map<string, number>()
  for (const row of rows) { types.set(row.type_code, (types.get(row.type_code) ?? 0) + 1); const day = mspDay(row.timestamp); days.set(day, (days.get(day) ?? 0) + 1) }
  return { types: [...types].sort((a, b) => b[1] - a[1] || a[0] - b[0]), days: [...days].sort((a, b) => a[0].localeCompare(b[0])) }
}
