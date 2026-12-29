import { describe, expect, it } from 'vitest'
import { INITIAL_LOGS_STATE, logsReducer } from './LogsTab'

describe('logsReducer', () => {
  it('clears refreshPending cleanly even when live connection bumps reload mid-refresh', () => {
    let state = logsReducer(INITIAL_LOGS_STATE, { type: 'FETCH_START' })
    expect(state.snapshot.kind).toBe('fetching')
    expect(state.refreshPending).toBe(true)

    state = logsReducer(state, { type: 'FETCH_DONE', reload: 1, status: null })
    expect(state.snapshot.kind).toBe('reading')
    expect(state.reload).toBe(1)
    expect(state.refreshPending).toBe(true)

    // User toggles live on and live connects, bumping reload to 2 before reload 1 finishes.
    state = logsReducer(state, { type: 'TOGGLE_LIVE' })
    expect(state.live.kind).toBe('connecting')

    state = logsReducer(state, { type: 'LIVE_CONNECTED', nextReload: 2 })
    expect(state.live.kind).toBe('on')
    expect(state.reload).toBe(2)

    // Reload 2 completes -> refreshPending clears without needing manual pendingRefresh forwarding.
    state = logsReducer(state, {
      type: 'READ_SUCCESS',
      key: 'k2',
      reload: 2,
      rows: [{ ts: 100, source: 'unbound', line: 'ok' }],
    })
    expect(state.snapshot.kind).toBe('loaded')
    expect(state.refreshPending).toBe(false)
    expect(state.lines.rows).toHaveLength(1)
  })

  it('tracks live discriminated union without contradictory wantLive/liveState flags', () => {
    let state = logsReducer(INITIAL_LOGS_STATE, { type: 'TOGGLE_LIVE' })
    expect(state.live).toEqual({ kind: 'connecting', serverClock: null })

    state = logsReducer(state, { type: 'LIVE_CLOCK', serverTime: 1700000000 })
    expect(state.live).toEqual({ kind: 'connecting', serverClock: 1700000000 })

    state = logsReducer(state, { type: 'LIVE_ERROR', reason: 'ws error' })
    expect(state.live).toEqual({ kind: 'error', serverClock: 1700000000, reason: 'ws error' })
    expect(state.status).toBe('ws error')

    state = logsReducer(state, {
      type: 'LIVE_BATCH',
      key: 'k1',
      add: [
        { event_id: '1', ts: 1700000001, source: 'dnsmasq', line: 'a' },
        { event_id: '1', ts: 1700000001, source: 'dnsmasq', line: 'a' },
      ],
      range: '6h',
      serverClock: 1700000001,
    })
    expect(state.live.kind).toBe('on')
    expect(state.lines.rows).toHaveLength(1)

    state = logsReducer(state, {
      type: 'LIVE_CLOSED',
      nextReload: 3,
      status: 'closed',
    })
    expect(state.live).toEqual({ kind: 'off' })
    expect(state.reload).toBe(3)
    expect(state.status).toBe('closed')
  })
})
