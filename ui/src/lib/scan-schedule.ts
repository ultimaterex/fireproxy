export type WeeklyScanSchedule = { weekday: number; hour: number; minute: number }
export type ScanScheduleView = {
  cron?: string; schedule?: WeeklyScanSchedule; timezone?: string
  default_inclusion?: boolean; include_vpn_networks?: boolean; runtime_enabled?: boolean
  writable: boolean; revision: string; scope_coverage: 'reported_inputs_only'; limitations: string[]; read_at: string
}
export type ScanScheduleDraft = { weekday: string; hour: string; minute: string }
export type ScanScheduleResult = { view: ScanScheduleView; changed: boolean; attempted: boolean; outcome: 'unchanged' | 'stored_schedule_observed' | 'uncertain' }
export const SCAN_WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value)
const integer = (value: unknown, maximum: number) => typeof value === 'number' && Number.isInteger(value) && value >= 0 && value <= maximum
function validTimezone(value: unknown): value is string {
  if (typeof value !== 'string' || !value || value.length > 128) return false
  try { new Intl.DateTimeFormat('en', { timeZone: value }).format(0); return true } catch { return false }
}
export function isScanScheduleView(value: unknown): value is ScanScheduleView {
  if (!object(value) || typeof value.writable !== 'boolean' || typeof value.revision !== 'string'
    || !/^[a-f0-9]{64}$/.test(value.revision)
    || value.scope_coverage !== 'reported_inputs_only' || typeof value.read_at !== 'string' || !Number.isFinite(Date.parse(value.read_at))
    || !Array.isArray(value.limitations) || !value.limitations.every(line => typeof line === 'string' && line.length <= 512)
    || !['default_inclusion', 'include_vpn_networks', 'runtime_enabled'].every(key => value[key] === undefined || typeof value[key] === 'boolean')
    || value.cron !== undefined && (typeof value.cron !== 'string' || value.cron.length > 512)
    || value.timezone !== undefined && !validTimezone(value.timezone)) return false
  if (value.schedule !== undefined && (!object(value.schedule) || !integer(value.schedule.weekday, 6) || !integer(value.schedule.hour, 23) || !integer(value.schedule.minute, 59))) return false
  if (value.schedule !== undefined) {
    if (typeof value.cron !== 'string') return false
    let parts = value.cron.trim().split(/\s+/)
    if (parts.length === 6 && parts[0] === '0') parts = parts.slice(1)
    const schedule = value.schedule as WeeklyScanSchedule
    if (parts.length !== 5 || parts[2] !== '*' || parts[3] !== '*' || ![parts[0], parts[1], parts[4]].every(part => /^\d+$/.test(part))
      || Number(parts[0]) !== schedule.minute || Number(parts[1]) !== schedule.hour || Number(parts[4]) !== schedule.weekday) return false
  }
  return !value.writable || typeof value.cron === 'string' && value.cron.length > 0 && validTimezone(value.timezone)
}
export function initialScanScheduleDraft(view: ScanScheduleView): ScanScheduleDraft {
  return view.schedule ? { weekday: String(view.schedule.weekday), hour: String(view.schedule.hour), minute: String(view.schedule.minute) } : { weekday: '', hour: '', minute: '' }
}
export function scanScheduleChanges(view: ScanScheduleView, draft: ScanScheduleDraft) {
  const initial = initialScanScheduleDraft(view)
  const valid = [[draft.weekday, 6], [draft.hour, 23], [draft.minute, 59]].every(([text, maximum]) => typeof text === 'string' && /^(0|[1-9][0-9]*)$/.test(text) && integer(Number(text), Number(maximum)))
  const changed = (['weekday', 'hour', 'minute'] as const).some(key => draft[key] !== initial[key])
  return { valid, changed, patch: { revision: view.revision, weekday: Number(draft.weekday), hour: Number(draft.hour), minute: Number(draft.minute) } }
}
export function scanScheduleConfirmed(before: ScanScheduleView, after: unknown, draft: ScanScheduleDraft): after is ScanScheduleResult {
  const changes = scanScheduleChanges(before, draft)
  if (!changes.valid || !object(after) || !isScanScheduleView(after.view) || !after.view.writable || typeof after.changed !== 'boolean' || typeof after.attempted !== 'boolean'
    || !(after.outcome === 'stored_schedule_observed' && changes.changed && after.changed && after.attempted && after.view.revision !== before.revision || after.outcome === 'unchanged' && !changes.changed && !after.changed && !after.attempted && after.view.revision === before.revision && after.view.cron === before.cron)) return false
  const schedule = after.view.schedule
  return !!schedule && schedule.weekday === Number(draft.weekday) && schedule.hour === Number(draft.hour) && schedule.minute === Number(draft.minute)
    && before.timezone === after.view.timezone && before.default_inclusion === after.view.default_inclusion
    && before.include_vpn_networks === after.view.include_vpn_networks && before.runtime_enabled === after.view.runtime_enabled
}
export function weeklyScanLabel(schedule: WeeklyScanSchedule, timezone: string): string {
  return `${SCAN_WEEKDAYS[schedule.weekday]} at ${String(schedule.hour).padStart(2, '0')}:${String(schedule.minute).padStart(2, '0')} · ${timezone}`
}
