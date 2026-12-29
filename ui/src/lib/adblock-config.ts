export type AdBlockConfigView = { mode?: string; revision: string; writable: boolean }
export type AdBlockConfigPatch = { revision: string; mode: string }
export function adBlockDraftChanges(view: AdBlockConfigView, mode: string) {
 return { changed: mode !== (view.mode ?? ''), valid: mode === 'default' || mode === 'strict', before: view.mode || 'Unknown', after: mode || 'Unspecified', patch: { revision: view.revision, mode } satisfies AdBlockConfigPatch }
}
