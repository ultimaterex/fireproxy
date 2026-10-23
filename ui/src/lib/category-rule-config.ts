import type { FwAppRule } from './types'
import { validQueueSchedule } from './queue-rule-config'
export type CategoryRuleConfigView = { rule: FwAppRule; revision: string; writable: boolean }
export type CategoryRuleDraft = { notes: string; scheduleMode: string; cron: string; duration: string }
export function initialCategoryRuleDraft(view: CategoryRuleConfigView): CategoryRuleDraft { return { notes: view.rule.notes || '', scheduleMode: 'keep', cron: view.rule.cronTime || '', duration: view.rule.durationSeconds == null ? '' : String(view.rule.durationSeconds) } }
export function categoryRuleDraftChanges(view: CategoryRuleConfigView, draft: CategoryRuleDraft) {
 const patch: { revision: string; notes?: string; schedule?: { cron_time: string; duration_seconds: number } } = { revision: view.revision }
 const rows: { label: string; before: string; after: string }[] = []
 let valid = true
 if (draft.notes !== (view.rule.notes || '')) {
  patch.notes = draft.notes
  valid = new TextEncoder().encode(draft.notes).length <= 200 && !draft.notes.includes('\0') && !draft.notes.includes('\r')
  rows.push({ label: 'Notes', before: view.rule.notes || 'None', after: draft.notes || 'None' })
 }
 if (draft.scheduleMode !== 'keep') {
  const remove = draft.scheduleMode === 'remove', duration = Number(draft.duration)
  if (!remove && (draft.scheduleMode !== 'set' || !validQueueSchedule(draft.cron) || !Number.isSafeInteger(duration) || duration < 60 || duration > 604800)) valid = false
  patch.schedule = { cron_time: remove ? '' : draft.cron, duration_seconds: remove ? 0 : duration }
  rows.push({ label: 'Recurring schedule', before: view.rule.cronTime ? `${view.rule.cronTime} · ${view.rule.durationSeconds ?? 'unknown'} seconds` : 'Not reported', after: remove ? 'Remove recurrence and duration; preserve expiry and pause' : `${draft.cron} · ${draft.duration || 'unknown'} seconds per start` })
 }
 return { patch, rows, valid, changed: rows.length > 0 }
}
