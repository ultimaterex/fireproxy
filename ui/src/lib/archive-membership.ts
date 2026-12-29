import { isCaptureBinding, type CaptureBinding } from './capture-binding'
type Row = { id: number; archive_score: number }
export type ArchiveMembership = { generation: number; capture_binding: CaptureBinding; snapshot: { source: 'agent_redis_alarm_archive'; coverage: 'retained_archive_membership'; captured_at: number; exists: boolean; count: number; overflow: boolean; records: Row[] } }
const obj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const count = (v: unknown): v is number => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0
export function isArchiveMembership(v: unknown): v is ArchiveMembership {
  if (!obj(v) || !count(v.generation) || v.generation < 1 || !isCaptureBinding(v.capture_binding) || !obj(v.snapshot)) return false
  if (v.capture_binding.state !== 'unknown' && v.capture_binding.agent_generation !== v.generation) return false
  const s = v.snapshot
  if ('source_identity' in s || s.source !== 'agent_redis_alarm_archive' || s.coverage !== 'retained_archive_membership' || !count(s.captured_at) || s.captured_at <= 0 || s.captured_at >= 253402300800000 || typeof s.exists !== 'boolean' || !count(s.count) || !s.exists && s.count !== 0 || typeof s.overflow !== 'boolean' || s.overflow !== (s.count > 2000) || !Array.isArray(s.records)) return false
  if (s.overflow ? s.records.length !== 0 : s.records.length !== s.count) return false
  if (!s.records.every(row => obj(row) && count(row.id) && row.id > 0 && typeof row.archive_score === 'number' && Number.isFinite(row.archive_score) && row.archive_score > 0 && row.archive_score < 253402300800)) return false
  return new Set(s.records.map(row => row.id)).size === s.records.length
}
