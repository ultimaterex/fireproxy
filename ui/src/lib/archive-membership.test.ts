import { describe, expect, it } from 'vitest'
import { isArchiveMembership } from './archive-membership'
const binding = { state: 'match', reason: 'captured-identifiers-equal', agent_generation: 2, controller_generation: 1, read_at: '2026-10-27T10:00:00Z' }
const snapshot = { source: 'agent_redis_alarm_archive', coverage: 'retained_archive_membership', captured_at: 1700000000000, exists: true, count: 2, overflow: false, records: [{ id: 1, archive_score: 1700000300 }, { id: 2, archive_score: 1700000300 }] }
const reply = { generation: 2, capture_binding: binding, snapshot }
describe('bounded archive membership', () => {
  it('accepts tied scores and router times ahead of agent capture', () => { expect(isArchiveMembership(reply)).toBe(true) })
  it('accepts explicit missing and overflow states', () => {
    expect(isArchiveMembership({ ...reply, snapshot: { ...snapshot, exists: false, count: 0, records: [] } })).toBe(true)
    expect(isArchiveMembership({ ...reply, snapshot: { ...snapshot, count: 2001, overflow: true, records: [] } })).toBe(true)
  })
  it('rejects leaked identity, mismatched generations and inconsistent rows', () => {
    for (const value of [
      { ...reply, generation: 3 },
      { ...reply, snapshot: { ...snapshot, source_identity: {} } },
      { ...reply, snapshot: { ...snapshot, count: 3 } },
      { ...reply, snapshot: { ...snapshot, records: [snapshot.records[0], snapshot.records[0]] } },
      { ...reply, snapshot: { ...snapshot, records: [{ id: 1, archive_score: Infinity }, snapshot.records[1]] } },
    ]) expect(isArchiveMembership(value)).toBe(false)
  })
})
