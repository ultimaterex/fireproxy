import { describe, expect, it } from 'vitest'
import { snapshotLeaseDeadline } from './snapshot-lease'

describe('snapshot lease deadline', () => {
  it('anchors remaining lease to the request start regardless of browser wall time', () => {
    expect(snapshotLeaseDeadline(600_000, 100)).toBe(600_100)
    expect(snapshotLeaseDeadline(0, 100)).toBe(100)
  })
  it('does not guess a lease when an older server omits it or the value is invalid', () => {
    expect(snapshotLeaseDeadline(undefined, 100)).toBeNull()
    expect(snapshotLeaseDeadline(-1, 100)).toBeNull()
    expect(snapshotLeaseDeadline(600_001, 100)).toBeNull()
    expect(snapshotLeaseDeadline(1.5, 100)).toBeNull()
  })
})
