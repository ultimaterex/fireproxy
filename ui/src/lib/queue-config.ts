import type { ProtectionView } from '@/tabs/ProtectionWorkspace'

export type QueueConfigView = { queue: NonNullable<ProtectionView['queue']>; revision: string; writable: boolean; wan_editability?: Record<string, { policy: boolean; rates: boolean }> }
export type QueueWANDraft = { id: string; uploadEnabled: string; downloadEnabled: string; upload: string; download: string }
export type QueueDraft = { wans?: QueueWANDraft[]; enabled: string; mode: string; discipline: string; upload: string; download: string }
export type QueueWANPatch = { id: string; upload_enabled?: boolean; download_enabled?: boolean; upload_mbps?: number; download_mbps?: number }
export type QueuePatch = { wans?: QueueWANPatch[]; revision: string; enabled?: boolean; mode?: string; discipline?: string; upload_mbps?: number; download_mbps?: number }

const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value)
export function isQueueConfigView(value: unknown): value is QueueConfigView {
  if (!object(value) || !object(value.queue) || typeof value.revision !== 'string' || !value.revision.trim() || typeof value.writable !== 'boolean') return false
  const q = value.queue
  const fields = (row: Record<string, unknown>, flags: string[]) => flags.every(key => row[key] === undefined || typeof row[key] === 'boolean') && ['upload_mbps', 'download_mbps'].every(key => row[key] === undefined || typeof row[key] === 'number' && Number.isFinite(row[key]) && row[key] >= 0 && row[key] <= Number.MAX_SAFE_INTEGER)
  if (!fields(q, ['enabled', 'default_rules', 'dscp_override']) || !['mode', 'discipline'].every(key => q[key] === undefined || typeof q[key] === 'string') || !['reported_rules', 'wans_omitted'].every(key => q[key] === undefined || Number.isSafeInteger(q[key]) && (q[key] as number) >= 0)) return false
  const ids = new Set<string>()
  if (q.wans !== undefined && (!Array.isArray(q.wans) || !q.wans.every(row => {
    if (!object(row) || typeof row.id !== 'string' || !row.id.trim() || ids.has(row.id) || !fields(row, ['upload_enabled', 'download_enabled'])) return false
    ids.add(row.id)
    return true
  }))) return false
  return value.wan_editability === undefined || object(value.wan_editability) && Object.entries(value.wan_editability).every(([id, row]) => ids.has(id) && object(row) && typeof row.policy === 'boolean' && typeof row.rates === 'boolean')
}

export function queuePatchConfirmed(view: QueueConfigView, patch: QueuePatch): boolean {
  const match = (row: object, changes: object, omitted: string) => Object.entries(changes).every(([key, value]) => key === omitted || (row as Record<string, unknown>)[key] === value)
  return match(view.queue, Object.fromEntries(Object.entries(patch).filter(([key]) => key !== 'wans')), 'revision') && (patch.wans ?? []).every(change => {
    const wan = view.queue.wans?.find(row => row.id === change.id)
    return !!wan && match(wan, change, 'id')
  })
}

export function initialQueueDraft(view: QueueConfigView): QueueDraft {
  const q = view.queue
  return { wans: (q.wans ?? []).map(wan => ({ id: wan.id, uploadEnabled: wan.upload_enabled == null ? '' : wan.upload_enabled ? 'on' : 'off', downloadEnabled: wan.download_enabled == null ? '' : wan.download_enabled ? 'on' : 'off', upload: wan.upload_mbps == null ? '' : String(wan.upload_mbps), download: wan.download_mbps == null ? '' : String(wan.download_mbps) })), enabled: q.enabled == null ? '' : q.enabled ? 'on' : 'off', mode: q.mode || '', discipline: q.discipline || '', upload: q.upload_mbps == null ? '' : String(q.upload_mbps), download: q.download_mbps == null ? '' : String(q.download_mbps) }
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
  const seen = new Set<string>()
  for (const wan of draft.wans ?? []) {
    const before = original.wans?.find(item => item.id === wan.id)
    if (!before || seen.has(wan.id)) { valid = false; continue }
    seen.add(wan.id)
    const change: QueueWANPatch = { id: wan.id }
    for (const key of ['uploadEnabled', 'downloadEnabled', 'upload', 'download'] as const) {
      if (wan[key] === before[key]) continue
      const policy = key === 'uploadEnabled' || key === 'downloadEnabled'
      const direction = key.startsWith('upload') ? 'upload' : 'download'
      rows.push({ label: `${wan.id} · ${direction} ${policy ? 'policy' : '(Mbps)'}`, before: before[key] || 'Unknown', after: wan[key] || 'Unspecified' })
      if (policy) {
        if (!view.wan_editability?.[wan.id]?.policy || !['on', 'off'].includes(wan[key])) valid = false
        change[direction === 'upload' ? 'upload_enabled' : 'download_enabled'] = wan[key] === 'on'
      } else {
        if (!view.wan_editability?.[wan.id]?.rates || !wan[key].trim() || !Number.isInteger(Number(wan[key])) || Number(wan[key]) < 1 || Number(wan[key]) > 10240) valid = false
        change[direction === 'upload' ? 'upload_mbps' : 'download_mbps'] = Number(wan[key])
      }
    }
    if (Object.keys(change).length > 1) (patch.wans ??= []).push(change)
  }
  return { patch, rows, valid, changed: rows.length > 0 }
}
