import type { ProtectionView } from '@/tabs/ProtectionWorkspace'

export type QueueConfigView = { queue: NonNullable<ProtectionView['queue']>; revision: string; writable: boolean }
export type QueueDraft = { enabled: string; mode: string; discipline: string; upload: string; download: string }
export type QueuePatch = { revision: string; enabled?: boolean; mode?: string; discipline?: string; upload_mbps?: number; download_mbps?: number }

export function initialQueueDraft(view: QueueConfigView): QueueDraft {
  const q = view.queue
  return { enabled: q.enabled == null ? '' : q.enabled ? 'on' : 'off', mode: q.mode || '', discipline: q.discipline || '', upload: q.upload_mbps == null ? '' : String(q.upload_mbps), download: q.download_mbps == null ? '' : String(q.download_mbps) }
}

export function queueDraftChanges(view: QueueConfigView, draft: QueueDraft) {
  const original = initialQueueDraft(view)
  const patch: QueuePatch = { revision: view.revision }
  const rows: { label: string; before: string; after: string }[] = []
  let valid = true
  const qosChange = draft.enabled !== original.enabled || draft.mode !== original.mode || draft.discipline !== original.discipline
  const ratesChange = draft.upload !== original.upload || draft.download !== original.download
  if (qosChange && !['on', 'off'].includes(draft.enabled)) valid = false
  for (const key of ['enabled', 'mode', 'discipline', 'upload', 'download'] as const) {
    if (draft[key] === original[key]) continue
    const labels = { enabled: 'Global state', mode: 'Mode', discipline: 'Queue discipline', upload: 'Configured upload (Mbps)', download: 'Configured download (Mbps)' }
    rows.push({ label: labels[key], before: original[key] || 'Unknown', after: draft[key] || 'Unspecified' })
    if (key === 'enabled') { if (!['on', 'off'].includes(draft[key])) valid = false; patch.enabled = draft.enabled === 'on' }
    else if (key === 'mode') { if (!['adaptive', 'static'].includes(draft.mode)) valid = false; patch.mode = draft.mode }
    else if (key === 'discipline') { if (!['fq_codel', 'cake'].includes(draft.discipline)) valid = false; patch.discipline = draft.discipline }
    else patch[key === 'upload' ? 'upload_mbps' : 'download_mbps'] = Number(draft[key])
  }
  if (ratesChange && ![draft.upload, draft.download].every(value => value.trim() !== '' && Number.isInteger(Number(value)) && Number(value) >= 1 && Number(value) <= 10240)) valid = false
  return { patch, rows, valid, changed: rows.length > 0 }
}
