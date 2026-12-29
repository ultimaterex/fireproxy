import { isCaptureBinding, type CaptureBinding } from './capture-binding'
export type StoredScanTask = {
  id: string; scope: 'device' | 'system' | 'scheduled' | 'network' | 'tag' | 'unknown'; device?: string
  state: 'queued' | 'scanning' | 'complete' | 'stopped'; started: number; ended?: number; pending_hosts?: number; result_rows?: number
}
export type StoredScanSnapshot = {
  source: 'agent_redis_stored_tasks'; coverage: 'all_stored_task_metadata'; captured_at: number
  exists: boolean; tasks_present: boolean; source_bytes: number; overflow: boolean; task_rows?: number
  tasks: StoredScanTask[]; invalid_tasks: number; omitted: number; tasks_complete: boolean
  status_present: boolean; status?: 'scanning' | 'complete'; last_completed?: number; invalid_metadata: number
}
export type StoredScanReply = { snapshot: StoredScanSnapshot; generation: number; capture_binding?: CaptureBinding }
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value)
const count = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
const time = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value) && value > 0 && value < 253402300800
const mac = (value: unknown) => typeof value === 'string' && /^(?:[A-F0-9]{2}:){5}[A-F0-9]{2}$/.test(value)
function task(value: unknown): value is StoredScanTask {
  return object(value) && typeof value.id === 'string' && /^[a-f0-9]{64}$/.test(value.id)
    && ['queued', 'scanning', 'complete', 'stopped'].includes(String(value.state)) && time(value.started)
    && (value.ended === undefined || time(value.ended) && value.ended >= value.started)
    && [value.pending_hosts, value.result_rows].every(value => value === undefined || count(value))
    && (value.scope === 'device' ? mac(value.device) : ['system', 'scheduled', 'network', 'tag', 'unknown'].includes(String(value.scope)) && value.device === undefined)
}
export function isStoredScanReply(value: unknown): value is StoredScanReply {
  if (!object(value) || value.capture_binding !== undefined && !isCaptureBinding(value.capture_binding) || !count(value.generation) || value.generation < 1 || !object(value.snapshot)) return false
  if (value.capture_binding !== undefined && (value.capture_binding as CaptureBinding).state !== 'unknown' && (value.capture_binding as CaptureBinding).agent_generation !== value.generation) return false
  const s = value.snapshot
  if ('source_identity' in s || s.source !== 'agent_redis_stored_tasks' || s.coverage !== 'all_stored_task_metadata'
    || !count(s.captured_at) || s.captured_at <= 0 || s.captured_at >= 253402300800000
    || !['exists', 'tasks_present', 'overflow', 'tasks_complete', 'status_present'].every(key => typeof s[key] === 'boolean')
    || !['source_bytes', 'invalid_tasks', 'omitted', 'invalid_metadata'].every(key => count(s[key]))
    || Number(s.invalid_metadata) > 2 || Number(s.omitted) < Number(s.invalid_tasks)
    || !Array.isArray(s.tasks) || s.tasks.length > 2048 || !s.tasks.every(task) || new Set(s.tasks.map(task => task.id)).size !== s.tasks.length
    || s.status !== undefined && !['scanning', 'complete'].includes(String(s.status)) || !s.status_present && s.status !== undefined
    || s.last_completed !== undefined && !time(s.last_completed) || !s.exists && (s.tasks_present || s.last_completed !== undefined)) return false
  if (!s.tasks_present) return s.task_rows === undefined && !s.tasks.length && !s.tasks_complete && !s.overflow && s.source_bytes === 0 && s.omitted === 0 && s.invalid_tasks === 0
  if (s.overflow) return Number(s.source_bytes) > 2097152 && s.task_rows === undefined && !s.tasks.length && !s.tasks_complete && s.omitted === 0 && s.invalid_tasks === 0
  return Number(s.source_bytes) >= 2 && Number(s.source_bytes) <= 2097152 && count(s.task_rows) && s.task_rows === s.tasks.length + Number(s.omitted) && s.tasks_complete === (s.omitted === 0)
}
export const storedTaskState = (state: StoredScanTask['state']) => ({ queued: 'Queued', scanning: 'Scanning', complete: 'Complete', stopped: 'Stopped' }[state])
export const storedTaskScope = (scope: StoredScanTask['scope']) => ({ device: 'Device', system: 'System-selected targets', scheduled: 'Scheduled targets', network: 'Network targets', tag: 'Group targets', unknown: 'Unknown target scope' }[scope])
