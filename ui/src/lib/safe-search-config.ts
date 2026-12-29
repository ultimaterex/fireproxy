export const SEARCH_PLATFORMS = ['google', 'bing', 'duckduckgo', 'youtube', 'brave', 'startpage'] as const
export type SearchPlatformID = typeof SEARCH_PLATFORMS[number]
export type SafeSearchConfigView = { platforms: { id: string; mode?: string }[]; revision: string; writable: boolean }
export type SafeSearchDraft = Record<SearchPlatformID, string>
export function searchModes(id: string) { return id === 'youtube' ? ['strict', 'moderate', 'off'] : ['on', 'off'] }
export function initialSearchDraft(view: SafeSearchConfigView): SafeSearchDraft {
  return Object.fromEntries(SEARCH_PLATFORMS.map(id => [id, view.platforms.find(row => row.id === id)?.mode || ''])) as SafeSearchDraft
}
export function searchDraftChanges(view: SafeSearchConfigView, draft: SafeSearchDraft) {
  const original = initialSearchDraft(view)
  const platforms: Record<string, string> = {}
  const rows: { id: string; before: string; after: string }[] = []
  let valid = true
  for (const id of SEARCH_PLATFORMS) {
    if (draft[id] === original[id]) continue
    if (!searchModes(id).includes(draft[id])) valid = false
    platforms[id] = draft[id]
    rows.push({ id, before: original[id] || 'Unknown', after: draft[id] || 'Unspecified' })
  }
  return { patch: { revision: view.revision, platforms }, rows, valid, changed: rows.length > 0 }
}

export function isSafeSearchConfigView(value:unknown):value is SafeSearchConfigView {
 if(!value||typeof value!=='object'||Array.isArray(value))return false
 const v=value as Record<string,unknown>
 if(typeof v.revision!=='string'||!v.revision.trim()||typeof v.writable!=='boolean'||!Array.isArray(v.platforms))return false
 const ids=new Set<string>()
 return v.platforms.every(row=>{if(!row||typeof row!=='object'||typeof row.id!=='string'||!row.id.trim()||ids.has(row.id)||row.mode!==undefined&&typeof row.mode!=='string')return false;ids.add(row.id);return true})
}
export function searchPatchConfirmed(before:SafeSearchConfigView,after:SafeSearchConfigView,patch:Record<string,string>):boolean {
 const reported=new Map(after.platforms.map(row=>[row.id,row.mode]))
 return Object.entries(patch).every(([id,mode])=>reported.get(id)===mode)&&before.platforms.every(row=>reported.get(row.id)===(Object.hasOwn(patch,row.id)?patch[row.id]:row.mode))
}
