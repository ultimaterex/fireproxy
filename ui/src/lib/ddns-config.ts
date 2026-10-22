export type DDNSConfigView = { enabled?: boolean; v4_enabled?: boolean; v6_enabled?: boolean; revision: string; writable: boolean }
export const DDNS_FIELDS = [{ key: 'enabled', label: 'DDNS publication' }, { key: 'v4_enabled', label: 'IPv4 publication' }, { key: 'v6_enabled', label: 'IPv6 publication' }] as const
export type DDNSField = typeof DDNS_FIELDS[number]['key']
export type DDNSDraft = Record<DDNSField, string>
export type DDNSPatch = { revision: string } & Partial<Record<DDNSField, boolean>>
export function initialDDNSDraft(view: DDNSConfigView): DDNSDraft {
  return { enabled: view.enabled == null ? '' : view.enabled ? 'on' : 'off', v4_enabled: view.v4_enabled == null ? '' : view.v4_enabled ? 'on' : 'off', v6_enabled: view.v6_enabled == null ? '' : view.v6_enabled ? 'on' : 'off' }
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
  return { patch, rows, valid, changed: rows.length > 0 }
}
