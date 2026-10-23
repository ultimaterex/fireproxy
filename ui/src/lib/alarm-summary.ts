import type { AlarmSample } from './types'

export function alarmZone(zone?: string): string {
  try { if (zone) { new Intl.DateTimeFormat('en', { timeZone: zone }); return zone } } catch { /* Unknown box timezone. */ }
  return 'UTC'
}

export function alarmDay(timestamp: number | undefined, zone: string): string | null {
  if (timestamp == null || !Number.isFinite(timestamp) || timestamp <= 0) return null
  const date = new Date(timestamp > 1e12 ? timestamp : timestamp * 1000)
  if (!Number.isFinite(date.getTime())) return null
  const parts = new Intl.DateTimeFormat('en', { timeZone: alarmZone(zone), year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(date)
  const part = (type: string) => parts.find((p) => p.type === type)?.value
  return `${part('year')}-${part('month')}-${part('day')}`
}

export function alarmDays(nowMs: number, days: number, zone: string): string[] {
  const today = alarmDay(nowMs, zone)!
  const anchor = Date.parse(`${today}T12:00:00Z`)
  return Array.from({ length: days }, (_, i) => new Date(anchor - (days - 1 - i) * 86400000).toISOString().slice(0, 10))
}

export function summarizeAlarms(alarms: AlarmSample[], days: string[], zone: string) {
  const counts = new Map(days.map((day) => [day, 0]))
  const rows = alarms.filter((alarm) => {
    const day = alarmDay(alarm.timestamp, zone)
    if (!day || !counts.has(day)) return false
    counts.set(day, counts.get(day)! + 1)
    return true
  })
  return { rows, bins: days.map((day) => ({ day, count: counts.get(day)! })) }
}

export function alarmDayLabel(day: string): string {
  return new Date(`${day}T12:00:00Z`).toLocaleDateString(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' })
}

// Chart bins describe the period; the selected day narrows every displayed count
// and the list together. Undated records stay in All loaded, outside the chart.
export function selectAlarmSummary(alarms: AlarmSample[], range: 'loaded' | '7' | '30', nowMs: number, zone: string, selectedDay = '') {
  const days = range === 'loaded'
    ? [...new Set(alarms.map((alarm) => alarmDay(alarm.timestamp, zone)).filter((day): day is string => !!day))].sort()
    : alarmDays(nowMs, Number(range), zone)
  const summary = summarizeAlarms(alarms, days, zone)
  const periodRows = range === 'loaded' ? alarms : summary.rows
  const day = days.includes(selectedDay) ? selectedDay : ''
  const rows = day ? periodRows.filter((alarm) => alarmDay(alarm.timestamp, zone) === day) : periodRows
  return { ...summary, rows, day, undated: rows.filter((alarm) => !alarmDay(alarm.timestamp, zone)).length }
}
