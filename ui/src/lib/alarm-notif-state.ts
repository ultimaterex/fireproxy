import type { AlarmSample } from '@/lib/types'

export interface AlarmNotifPayload {
  count: number
  limited: boolean
  preview: AlarmSample[]
}

export type AlarmNotifState =
  | { status: 'idle' }
  | { status: 'loading'; previous?: AlarmNotifPayload }
  | { status: 'ready'; count: number; limited: boolean; preview: AlarmSample[] }
  | { status: 'error'; previous?: AlarmNotifPayload }

export type AlarmNotifAction =
  | { type: 'LOAD_START' }
  | { type: 'LOAD_SUCCESS'; count: number; limited: boolean; preview: AlarmSample[] }
  | { type: 'LOAD_ERROR' }
  | { type: 'SET_COUNT'; count: number; limited: boolean }
  | { type: 'RESET' }

export const INITIAL_ALARM_NOTIF_STATE: AlarmNotifState = { status: 'idle' }

export function alarmNotifData(state: AlarmNotifState): AlarmNotifPayload | null {
  if (state.status === 'ready') {
    return { count: state.count, limited: state.limited, preview: state.preview }
  }
  if ((state.status === 'loading' || state.status === 'error') && state.previous) {
    return state.previous
  }
  return null
}

export function alarmNotifReducer(
  state: AlarmNotifState,
  action: AlarmNotifAction,
): AlarmNotifState {
  switch (action.type) {
    case 'LOAD_START': {
      const previous = alarmNotifData(state) ?? undefined
      return { status: 'loading', previous }
    }
    case 'LOAD_SUCCESS':
      return {
        status: 'ready',
        count: action.count,
        limited: action.limited,
        preview: action.preview,
      }
    case 'LOAD_ERROR': {
      const previous = alarmNotifData(state) ?? undefined
      return { status: 'error', previous }
    }
    case 'SET_COUNT': {
      const existing = alarmNotifData(state)
      return {
        status: 'ready',
        count: action.count,
        limited: action.limited,
        preview: existing?.preview ?? [],
      }
    }
    case 'RESET':
      return INITIAL_ALARM_NOTIF_STATE
  }
}
