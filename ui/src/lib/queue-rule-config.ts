import type { FwAppRule } from './types'
export type QueueRuleConfigView = { rule: FwAppRule; revision: string; writable: boolean }
export type QueueRuleDraft = { priority: string; rate: string; discipline: string }
export function initialQueueRuleDraft(view: QueueRuleConfigView): QueueRuleDraft { return { priority: view.rule.priority == null ? '' : String(view.rule.priority), rate: view.rule.rateLimitMbps == null ? '' : String(view.rule.rateLimitMbps), discipline: view.rule.qdisc || '' } }
export function queueRuleDraftChanges(view: QueueRuleConfigView, draft: QueueRuleDraft) {
 const original = initialQueueRuleDraft(view)
 const patch: { revision: string; priority?: number; rate_limit_mbps?: number; discipline?: string } = { revision: view.revision }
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
 return { patch, rows, valid, changed: rows.length > 0 }
}
