export type PlanScope = { total_bytes?: number; reset_day?: number }
export type PlanWAN = PlanScope & { id: string; alarm_enabled?:boolean }
export type UsagePlanView = PlanScope & { wans: PlanWAN[]; reported_wans?: {id:string;name:string}[]; wan_inventory_available?:boolean; feature_enabled?: boolean; revision: string; writable: boolean; blocked_reason?: string }
export type PlanDraftScope = { total: string; day: string; inheritTotal?: boolean; inheritDay?: boolean; alarm?:string }
export type UsagePlanDraft = PlanDraftScope & { wans: (PlanDraftScope & { id: string; create?:boolean })[] }
export type UsagePlanPatch = PlanScope & { revision: string; wans?: (PlanWAN & {inherit_total?:boolean;inherit_reset_day?:boolean;create?:boolean})[] }
export function initialUsagePlanDraft(view: UsagePlanView): UsagePlanDraft {
  const scope = (item: PlanScope): PlanDraftScope => ({ total: item.total_bytes == null ? '' : String(item.total_bytes), day: item.reset_day == null ? '' : String(item.reset_day) })
  return { ...scope(view), wans: view.wans.map(wan => ({ id: wan.id, ...scope(wan), inheritTotal: wan.total_bytes == null, inheritDay: wan.reset_day == null, alarm:wan.alarm_enabled==null?'':wan.alarm_enabled?'on':'off' })) }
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
    if (seen.has(wan.id)) {valid=false;continue}
    if(wan.create){
     seen.add(wan.id)
     if(before||!view.wan_inventory_available||!view.reported_wans?.some(item=>item.id===wan.id)||draft.wans.length>64||wan.inheritTotal||wan.inheritDay||!wan.total||!wan.day){valid=false;continue}
     const fields=compare(wan.id,{total:'',day:''},wan)
     rows.push({label:`${wan.id} · new WAN plan`,before:'No stored entry',after:'Create with alarm activation off; other WANs retained'})
     ;(patch.wans??=[]).push({id:wan.id,create:true,...fields});continue
    }
    if (!before) { valid = false; continue }
    seen.add(wan.id)
    const comparison={...wan,total:wan.inheritTotal?before.total:wan.total,day:wan.inheritDay?before.day:wan.day}
    const fields: PlanScope & {alarm_enabled?:boolean;inherit_total?:boolean;inherit_reset_day?:boolean;create?:boolean}=compare(wan.id, before, comparison)
    if(wan.alarm!==before.alarm){
     if(!['on','off'].includes(wan.alarm||'')||(wan.alarm==='on'&&(!view.wan_inventory_available||!view.reported_wans?.some(item=>item.id===wan.id))))valid=false
     if(wan.alarm==='on'){
      const total=wan.inheritTotal||!wan.total||Number(wan.total)===0?Number(draft.total):Number(wan.total)
      const day=wan.inheritDay||!wan.day?Number(draft.day):Number(wan.day)
      if(!Number.isSafeInteger(total)||total<=0||!Number.isSafeInteger(day)||day<1||day>31)valid=false
     }
     fields.alarm_enabled=wan.alarm==='on'
     rows.push({label:`${wan.id} · quota alarm checks`,before:before.alarm||'Unspecified',after:wan.alarm||'Unspecified'})
    }
    if(wan.inheritTotal && before.total!=='') {fields.inherit_total=true;rows.push({label:`${wan.id} · limit (bytes)`,before:before.total,after:`Use global (${draft.total || 'unspecified'})`})}
    if(wan.inheritDay && before.day!=='') {fields.inherit_reset_day=true;rows.push({label:`${wan.id} · reset day`,before:before.day,after:`Use global (${draft.day || 'unspecified'})`})}
    if (Object.keys(fields).length) (patch.wans ??= []).push({ id: wan.id, ...fields })
  }
  return { patch, rows, valid, changed: rows.length > 0 }
}

const object=(v:unknown):v is Record<string,unknown>=>!!v&&typeof v==='object'&&!Array.isArray(v)
export function isUsagePlanView(v:unknown):v is UsagePlanView {
 if(!object(v)||typeof v.revision!=='string'||!v.revision.trim()||typeof v.writable!=='boolean'||!Array.isArray(v.wans)||!['feature_enabled','wan_inventory_available'].every(key=>v[key]===undefined||typeof v[key]==='boolean')||v.blocked_reason!==undefined&&typeof v.blocked_reason!=='string')return false
 const scope=(row:Record<string,unknown>)=>['total_bytes','reset_day'].every(key=>row[key]===undefined||Number.isSafeInteger(row[key])&&(row[key] as number)>=0)
 if(!scope(v))return false
 const ids=new Set<string>()
 if(!v.wans.every(row=>{if(!object(row)||typeof row.id!=='string'||!row.id.trim()||ids.has(row.id)||!scope(row)||row.alarm_enabled!==undefined&&typeof row.alarm_enabled!=='boolean')return false;ids.add(row.id);return true}))return false
 const reported=new Set<string>()
 return v.reported_wans===undefined||Array.isArray(v.reported_wans)&&v.reported_wans.every(row=>{if(!object(row)||typeof row.id!=='string'||!row.id.trim()||reported.has(row.id)||typeof row.name!=='string')return false;reported.add(row.id);return true})
}
export function usagePlanConfirmed(before:UsagePlanView,after:UsagePlanView,patch:UsagePlanPatch):boolean {
 for(const key of ['total_bytes','reset_day'] as const)if(after[key] !== (patch[key]===undefined?before[key]:patch[key]))return false
 const expected=new Map(before.wans.map(wan=>[wan.id,{...wan}]))
 for(const change of patch.wans??[]){
  const current=expected.get(change.id)??(change.create?{id:change.id,alarm_enabled:false}:undefined)
  if(!current)return false
  for(const key of ['total_bytes','reset_day','alarm_enabled'] as const)if(change[key]!==undefined)Object.assign(current,{[key]:change[key]})
  if(change.inherit_total)delete current.total_bytes
  if(change.inherit_reset_day)delete current.reset_day
  expected.set(change.id,current)
 }
 return after.wans.length===expected.size&&after.wans.every(wan=>{const current=expected.get(wan.id);return !!current&&['total_bytes','reset_day','alarm_enabled'].every(key=>wan[key as keyof PlanWAN]===current[key as keyof PlanWAN])})
}
