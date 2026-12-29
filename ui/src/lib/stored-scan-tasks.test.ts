import { describe, expect, it } from 'vitest'
import { isStoredScanReply, type StoredScanReply } from './stored-scan-tasks'
const reply: StoredScanReply = { generation: 1, snapshot: { source: 'agent_redis_stored_tasks', coverage: 'all_stored_task_metadata', captured_at: 1700000000000, exists: true, tasks_present: true, source_bytes: 200, overflow: false, task_rows: 2, tasks: [{ id: 'a'.repeat(64), scope: 'device', device: '02:00:00:00:00:01', state: 'queued', started: 1700000000, pending_hosts: 1, result_rows: 0 }, { id: 'b'.repeat(64), scope: 'scheduled', state: 'complete', started: 1699999990, ended: 1699999995 }], invalid_tasks: 0, omitted: 0, tasks_complete: true, status_present: true, status: 'complete', invalid_metadata: 0 } }
describe('stored task source coverage', () => {
  it('binds a reported comparison to this response generation and refuses raw identity metadata', () => {
    const binding = { state: 'match', reason: 'captured-identifiers-equal', agent_generation: 1, controller_generation: 1, read_at: '2026-10-27T10:00:00Z' }
    expect(isStoredScanReply({ ...reply, capture_binding: binding })).toBe(true)
    expect(isStoredScanReply({ ...reply, capture_binding: { ...binding, agent_generation: 2 } })).toBe(false)
    expect(isStoredScanReply({ ...reply, snapshot: { ...reply.snapshot, source_identity: { digest: 'private' } } })).toBe(false)
  })
  it('accepts all stored metadata without conflating global status with task states', () => {
    expect(isStoredScanReply(reply)).toBe(true)
    expect(reply.snapshot.status).toBe('complete')
    expect(reply.snapshot.tasks[0].state).toBe('queued')
  })
  it('keeps missing, explicit empty, overflow and partial invalid rows distinct', () => {
    const empty = { ...reply.snapshot, tasks: [], task_rows: 0, source_bytes: 2 }
    expect(isStoredScanReply({ ...reply, snapshot: empty })).toBe(true)
    const missing = { ...empty, exists: false, tasks_present: false, source_bytes: 0, tasks_complete: false, task_rows: undefined }
    expect(isStoredScanReply({ ...reply, snapshot: missing })).toBe(true)
    expect(isStoredScanReply({ ...reply, snapshot: { ...missing, tasks_complete: true } })).toBe(false)
    expect(isStoredScanReply({ ...reply, snapshot: { ...missing, exists: true, tasks_present: true, overflow: true, source_bytes: 2097153 } })).toBe(true)
    expect(isStoredScanReply({ ...reply, snapshot: { ...reply.snapshot, tasks_complete: false, task_rows: 3, omitted: 1, invalid_tasks: 1 } })).toBe(true)
  })
  it('rejects forged completeness, duplicate identities and malformed lifecycle metadata', () => {
    for (const change of [{ source: 'control' }, { coverage: 'all_jobs' }, { task_rows: 1 }, { source_bytes: 0 }, { omitted: 1 }, { tasks_complete: false }, { status: 'idle' }, { invalid_metadata: 3 }, { status_present: false }, { last_completed: null }, { captured_at: NaN }, { tasks: [reply.snapshot.tasks[0], reply.snapshot.tasks[0]] }]) expect(isStoredScanReply({ ...reply, snapshot: { ...reply.snapshot, ...change } })).toBe(false)
    for (const change of [{ id: 'RAW' }, { scope: 'device', device: undefined }, { device: 'SECRET' }, { scope: 'unknown' }, { state: 'running' }, { started: 0 }, { ended: 1 }, { pending_hosts: -1 }]) expect(isStoredScanReply({ ...reply, snapshot: { ...reply.snapshot, tasks: [{ ...reply.snapshot.tasks[0], ...change }, reply.snapshot.tasks[1]] } })).toBe(false)
    expect(isStoredScanReply({ ...reply, generation: 0 })).toBe(false)
  })
})
