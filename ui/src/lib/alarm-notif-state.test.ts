import { describe, expect, it } from 'vitest'
import {
  alarmNotifData,
  alarmNotifReducer,
  INITIAL_ALARM_NOTIF_STATE,
} from './alarm-notif-state'

describe('alarmNotifReducer', () => {
  it('transitions across idle -> loading -> ready -> error while preserving prior payload and resets cleanly on AUTH_EVENT', () => {
    expect(INITIAL_ALARM_NOTIF_STATE).toEqual({ status: 'idle' })
    expect(alarmNotifData(INITIAL_ALARM_NOTIF_STATE)).toBeNull()

    let state = alarmNotifReducer(INITIAL_ALARM_NOTIF_STATE, { type: 'LOAD_START' })
    expect(state).toEqual({ status: 'loading', previous: undefined })

    const sample = [{ aid: 1, type: '1', timestamp: 1000 }]
    state = alarmNotifReducer(state, {
      type: 'LOAD_SUCCESS',
      count: 3,
      limited: false,
      preview: sample,
    })
    expect(state.status).toBe('ready')
    expect(alarmNotifData(state)).toEqual({ count: 3, limited: false, preview: sample })

    // Transient error preserves previous payload.
    state = alarmNotifReducer(state, { type: 'LOAD_ERROR' })
    expect(state.status).toBe('error')
    expect(alarmNotifData(state)).toEqual({ count: 3, limited: false, preview: sample })

    // RESET clears all session-scoped notification state back to idle.
    state = alarmNotifReducer(state, { type: 'RESET' })
    expect(state).toEqual({ status: 'idle' })
    expect(alarmNotifData(state)).toBeNull()
  })
})
