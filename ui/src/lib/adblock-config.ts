export type AdBlockConfigView = { mode?: string; revision: string; writable: boolean }
export type AdBlockConfigPatch = { revision: string; mode: string }
export function adBlockDraftChanges(view: AdBlockConfigView, mode: string) {
 return { changed: mode !== (view.mode ?? ''), valid: mode === 'default' || mode === 'strict', before: view.mode || 'Unknown', after: mode || 'Unspecified', patch: { revision: view.revision, mode } satisfies AdBlockConfigPatch }
}

export function isAdBlockConfigView(value:unknown):value is AdBlockConfigView {
 if(!value||typeof value!=='object'||Array.isArray(value))return false
 const v=value as Record<string,unknown>
 return typeof v.revision==='string'&&!!v.revision.trim()&&typeof v.writable==='boolean'&&(v.mode===undefined||typeof v.mode==='string')
}
