import { describe, expect, it } from 'vitest'
import {
  EMPTY_SNAPSHOT_RESOURCE,
  snapshotResourceData,
  snapshotResourceReducer,
  type SnapshotResourceState,
} from './snapshot-resource'
import { flowSnapshotPageKey } from '@/tabs/SnapshotFlows'
import { eventCapturePageKey } from '@/components/RetainedEventCapture'
import { snapshotResourceKey } from './flow-snapshots'
import { eventCaptureResourceKey } from './event-snapshots'

describe('snapshotResourceReducer', () => {
  it('hydrates page 1 directly on CAPTURE_HYDRATE and transitions to expired on EXPIRE', () => {
    const init = EMPTY_SNAPSHOT_RESOURCE as SnapshotResourceState<{ id: string }>
    let state = snapshotResourceReducer(init, { type: 'CAPTURE_START', key: 'old' })
    expect(state.status).toBe('capturing')

    const key = flowSnapshotPageKey('snap-1')
    state = snapshotResourceReducer(state, {
      type: 'CAPTURE_HYDRATE',
      key,
      data: { id: 'snap-1' },
      deadline: 5000,
    })
    expect(state.status).toBe('ready')
    expect(snapshotResourceData(state, key)).toEqual({ data: { id: 'snap-1' }, deadline: 5000 })

    // Verify flowSnapshotPageKey matches the view's page-1 resource key so no duplicate fetch runs.
    const expectedViewKey = snapshotResourceKey(
      '/v1/flows/snapshots/snap-1?q=&cursor=&limit=25',
      JSON.stringify({ mode: 'page', id: 'snap-1', filter: '', cursor: '' }),
    )
    expect(key).toBe(expectedViewKey)

    // Stale EXPIRE for another key is ignored.
    expect(snapshotResourceReducer(state, { type: 'EXPIRE', key: 'other', message: 'expired' })).toBe(state)

    // Matching EXPIRE transitions to expired.
    state = snapshotResourceReducer(state, { type: 'EXPIRE', key, message: 'Snapshot expired' })
    expect(state.status).toBe('expired')
    expect(snapshotResourceData(state, key)).toEqual({})
  })

  it('retains previous data across capture errors and computes matching event capture page-1 key', () => {
    const savedQuery = JSON.stringify({ source: 'system', scope: 'retained' })
    const key = eventCapturePageKey('ev-1', savedQuery)
    const expected = eventCaptureResourceKey(
      '/v1/event-snapshots/ev-1/page?q=&cursor=&limit=25',
      savedQuery,
      0,
    )
    expect(key).toBe(expected)

    let state: SnapshotResourceState<{ id: string }> = {
      status: 'ready',
      key,
      data: { id: 'ev-1' },
      deadline: 9000,
    }
    state = snapshotResourceReducer(state, { type: 'CAPTURE_START', key })
    expect(snapshotResourceData(state, key)).toEqual({ data: { id: 'ev-1' }, deadline: 9000 })

    state = snapshotResourceReducer(state, { type: 'CAPTURE_ERROR', key, message: 'capture failed' })
    expect(state.status).toBe('error')
    expect(snapshotResourceData(state, key)).toEqual({ data: { id: 'ev-1' }, deadline: 9000 })
  })
})
