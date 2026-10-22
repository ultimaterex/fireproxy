import type { FwAppRule } from './types'
export type QueueRuleConfigView = { rule: FwAppRule; revision: string; writable: boolean }
export type QueueRuleDraft = { priority: string; rate: string; discipline: string; scheduleMode?: string; cron?: string; duration?: string }
export function initialQueueRuleDraft(view: QueueRuleConfigView): QueueRuleDraft { return { priority: view.rule.priority == null ? '' : String(view.rule.priority), rate: view.rule.rateLimitMbps == null ? '' : String(view.rule.rateLimitMbps), discipline: view.rule.qdisc || '', scheduleMode: 'keep', cron: view.rule.cronTime || '', duration: view.rule.durationSeconds == null ? '' : String(view.rule.durationSeconds) } }
export function queueRuleDraftChanges(view: QueueRuleConfigView, draft: QueueRuleDraft) {
 const original = initialQueueRuleDraft(view)
 const patch: { revision: string; priority?: number; rate_limit_mbps?: number; discipline?: string; schedule?: { cron_time: string; duration_seconds: number } } = { revision: view.revision }
 const rows: { label: string; before: string; after: string }[] = []
 let valid = true
 for (const key of ['priority', 'rate', 'discipline'] as const) {
  if (draft[key] === original[key]) continue
  const labels = { priority: 'Priority code', rate: 'Configured cap (Mbps)', discipline: 'Queue discipline' }
  rows.push({ label: labels[key], before: original[key] || 'Unknown', after: draft[key] || 'Unspecified' })
  if (key === 'priority') { if (!['2', '4', '6'].includes(draft.priority)) valid = false; patch.priority = Number(draft.priority) }
  else if (key === 'rate') { const rate = Number(draft.rate); if (!draft.rate.trim() || !Number.isFinite(rate) || rate <= 0 || rate > 10240) valid = false; patch.rate_limit_mbps = rate }
  else { if (!['fq_codel', 'cake'].includes(draft.discipline)) valid = false; patch.discipline = draft.discipline }
 }
 if (draft.scheduleMode && draft.scheduleMode !== 'keep') {
  const remove = draft.scheduleMode === 'remove'
  const cron = draft.cron || '', duration = Number(draft.duration)
  if (!remove && (!validQueueSchedule(cron) || !Number.isSafeInteger(duration) || duration < 60 || duration > 604800)) valid = false
  if (!remove && draft.scheduleMode !== 'set') valid = false
  patch.schedule = { cron_time: remove ? '' : cron, duration_seconds: remove ? 0 : duration }
  rows.push({ label: 'Recurring schedule', before: view.rule.cronTime ? `${view.rule.cronTime} · ${view.rule.durationSeconds ?? 'unknown'} seconds` : 'Not reported', after: remove ? 'Remove recurrence and duration; preserve expiry and pause' : `${cron} · ${draft.duration || 'unknown'} seconds per start` })
 }
 return { patch, rows, valid, changed: rows.length > 0 }
}

export function validQueueSchedule(cron: string): boolean {
 const parts = cron.split(' ')
 if (parts.length !== 5 || parts[2] !== '*' || parts[3] !== '*') return false
 for (const [index, max] of [[0, 59], [1, 23]] as const) {
  const number = Number(parts[index]); if (!Number.isInteger(number) || number < 0 || number > max || String(number) !== parts[index]) return false
 }
 return parts[4] === '*' || parts[4]!.split(',').every(day => {
  const bounds = day.split('-'); if (bounds.length > 2) return false
  let previous = -1
  return bounds.every(bound => { const number = Number(bound); const valid = Number.isInteger(number) && number >= 0 && number <= 6 && number > previous && String(number) === bound; previous = number; return valid })
 })
}
