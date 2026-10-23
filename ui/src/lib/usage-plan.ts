export type PlanScope = { total_bytes?: number; reset_day?: number }
export type PlanWAN = PlanScope & { id: string }
export type UsagePlanView = PlanScope & { wans: PlanWAN[]; feature_enabled?: boolean; revision: string; writable: boolean; blocked_reason?: string }
export type PlanDraftScope = { total: string; day: string; inheritTotal?: boolean; inheritDay?: boolean }
export type UsagePlanDraft = PlanDraftScope & { wans: (PlanDraftScope & { id: string })[] }
export type UsagePlanPatch = PlanScope & { revision: string; wans?: (PlanWAN & {inherit_total?:boolean;inherit_reset_day?:boolean})[] }
export function initialUsagePlanDraft(view: UsagePlanView): UsagePlanDraft {
  const scope = (item: PlanScope): PlanDraftScope => ({ total: item.total_bytes == null ? '' : String(item.total_bytes), day: item.reset_day == null ? '' : String(item.reset_day) })
  return { ...scope(view), wans: view.wans.map(wan => ({ id: wan.id, ...scope(wan), inheritTotal: wan.total_bytes == null, inheritDay: wan.reset_day == null })) }
}
export function usagePlanChanges(view: UsagePlanView, draft: UsagePlanDraft) {
  const original = initialUsagePlanDraft(view)
  const patch: UsagePlanPatch = { revision: view.revision }
  const rows: { label: string; before: string; after: string }[] = []
  let valid = view.writable
  const compare = (name: string, before: PlanDraftScope, after: PlanDraftScope): PlanScope => {
    const fields: PlanScope = {}
    for (const key of ['total', 'day'] as const) {
      if (before[key] === after[key]) continue
      const value = after[key].trim()
      if (key === 'total') { if (!/^[1-9][0-9]*$/.test(value) || !Number.isSafeInteger(Number(value))) valid = false; fields.total_bytes = Number(value) }
      else { if (!/^(?:[1-9]|[12][0-9]|3[01])$/.test(value)) valid = false; fields.reset_day = Number(value) }
      rows.push({ label: `${name} · ${key === 'total' ? 'limit (bytes)' : 'reset day'}`, before: before[key] || 'Unspecified', after: after[key] || 'Unspecified' })
    }
    return fields
  }
  Object.assign(patch, compare('Global', original, draft))
  const seen = new Set<string>()
  for (const wan of draft.wans) {
    const before = original.wans.find(item => item.id === wan.id)
    if (!before || seen.has(wan.id)) { valid = false; continue }
    seen.add(wan.id)
    const comparison={...wan,total:wan.inheritTotal?before.total:wan.total,day:wan.inheritDay?before.day:wan.day}
    const fields: PlanScope & {inherit_total?:boolean;inherit_reset_day?:boolean}=compare(wan.id, before, comparison)
    if(wan.inheritTotal && before.total!=='') {fields.inherit_total=true;rows.push({label:`${wan.id} · limit (bytes)`,before:before.total,after:`Use global (${draft.total || 'unspecified'})`})}
    if(wan.inheritDay && before.day!=='') {fields.inherit_reset_day=true;rows.push({label:`${wan.id} · reset day`,before:before.day,after:`Use global (${draft.day || 'unspecified'})`})}
    if (Object.keys(fields).length) (patch.wans ??= []).push({ id: wan.id, ...fields })
  }
  return { patch, rows, valid, changed: rows.length > 0 }
}
