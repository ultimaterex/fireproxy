export type DDNSConfigView = { enabled?: boolean; v4_enabled?: boolean; v6_enabled?: boolean; revision: string; writable: boolean; wan_mode?: "automatic" | "wan" | "unreported"; wan_id?: string; address_override?: boolean; wans?: { id: string; name: string }[]; wan_selection_available?: boolean }
export const DDNS_FIELDS = [{ key: 'enabled', label: 'DDNS publication' }, { key: 'v4_enabled', label: 'IPv4 publication' }, { key: 'v6_enabled', label: 'IPv6 publication' }] as const
export type DDNSField = typeof DDNS_FIELDS[number]['key']
export type DDNSDraft = Record<DDNSField, string> & { wan: string; clearAddressOverride: boolean }
export type DDNSPatch = { revision: string; wan_selection?: { mode: "automatic" | "wan"; id?: string }; clear_address_override?: boolean } & Partial<Record<DDNSField, boolean>>
export function initialDDNSDraft(view: DDNSConfigView): DDNSDraft {
  return { wan: 'keep', clearAddressOverride: false, enabled: view.enabled == null ? '' : view.enabled ? 'on' : 'off', v4_enabled: view.v4_enabled == null ? '' : view.v4_enabled ? 'on' : 'off', v6_enabled: view.v6_enabled == null ? '' : view.v6_enabled ? 'on' : 'off' }
}
export function ddnsDraftChanges(view: DDNSConfigView, draft: DDNSDraft) {
  const original = initialDDNSDraft(view)
  const patch: DDNSPatch = { revision: view.revision }
  const rows: { label: string; before: string; after: string }[] = []
  let valid = true
  for (const { key, label } of DDNS_FIELDS) {
    if (draft[key] === original[key]) continue
    if (!['on', 'off'].includes(draft[key])) valid = false
    patch[key] = draft[key] === 'on'
    rows.push({ label, before: original[key] || 'Unspecified', after: draft[key] || 'Unspecified' })
  }
  if (draft.wan !== 'keep') {
    const wan = view.wans?.find(item => item.id === draft.wan)
    if (!view.wan_selection_available || draft.wan !== 'automatic' && !wan || view.address_override && !draft.clearAddressOverride) valid = false
    patch.wan_selection = draft.wan === 'automatic' ? { mode: 'automatic' } : { mode: 'wan', id: draft.wan }
    if (view.address_override && draft.clearAddressOverride) patch.clear_address_override = true
    const current = view.wan_mode === 'wan' ? view.wans?.find(item => item.id === view.wan_id)?.name || 'Unreported WAN' : view.wan_mode === 'automatic' ? 'Automatic' : 'Unreported selection'
    rows.push({ label: 'Outgoing WAN selection', before: current, after: draft.wan === 'automatic' ? 'Automatic' : wan?.name || 'Unavailable WAN' })
    if (view.address_override) rows.push({ label: 'Explicit address override', before: 'Configured (address withheld)', after: 'Removed' })
  }
  return { patch, rows, valid, changed: rows.length > 0 }
}

export function isDDNSConfigView(value: unknown): value is DDNSConfigView {
 if (!value || typeof value !== 'object' || Array.isArray(value)) return false
 const v=value as Record<string,unknown>
 if(typeof v.revision!=='string'||!v.revision.trim()||typeof v.writable!=='boolean'||!['enabled','v4_enabled','v6_enabled','address_override','wan_selection_available'].every(key=>v[key]===undefined||typeof v[key]==='boolean')||v.wan_mode!==undefined&&!['automatic','wan','unreported'].includes(String(v.wan_mode))||v.wan_id!==undefined&&typeof v.wan_id!=='string')return false
 if(v.wan_mode==='wan'&&(typeof v.wan_id!=='string'||!v.wan_id.trim()))return false
 const ids=new Set<string>()
 return v.wans===undefined||Array.isArray(v.wans)&&v.wans.every(row=>{if(!row||typeof row!=='object'||typeof row.id!=='string'||!row.id.trim()||typeof row.name!=='string'||ids.has(row.id))return false;ids.add(row.id);return true})
}
export function ddnsPatchConfirmed(before: DDNSConfigView, after: DDNSConfigView, patch: DDNSPatch): boolean {
 if(!DDNS_FIELDS.every(({key})=>after[key]===(patch[key]===undefined?before[key]:patch[key])))return false
 if(patch.wan_selection){if(after.wan_mode!==patch.wan_selection.mode||patch.wan_selection.mode==='wan'&&after.wan_id!==patch.wan_selection.id)return false}
 else if(after.wan_mode!==before.wan_mode||after.wan_id!==before.wan_id)return false
 return patch.clear_address_override ? after.address_override===false : after.address_override===before.address_override
}
