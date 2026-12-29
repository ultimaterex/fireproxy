export type SnapshotResourceState<TData> =
  | { status: 'empty' }
  | { status: 'capturing'; key: string; previous?: TData; previousDeadline?: number | null }
  | { status: 'loading'; key: string; previous?: TData; previousDeadline?: number | null }
  | { status: 'ready'; key: string; data: TData; deadline: number | null }
  | { status: 'expired'; key: string; message: string }
  | {
      status: 'error'
      key: string
      message: string
      source: 'capture' | 'read'
      previous?: TData
      previousDeadline?: number | null
    }

export type SnapshotResourceAction<TData> =
  | { type: 'CAPTURE_START'; key: string }
  | { type: 'CAPTURE_HYDRATE'; key: string; data: TData; deadline: number | null }
  | { type: 'CAPTURE_ERROR'; key: string; message: string }
  | { type: 'CAPTURE_DONE_NO_HYDRATE' }
  | { type: 'LOAD_START'; key: string }
  | { type: 'LOAD_SUCCESS'; key: string; data: TData; deadline: number | null }
  | { type: 'LOAD_ERROR'; key: string; message: string }
  | { type: 'EXPIRE'; key: string; message: string }
  | { type: 'RESET' }

export const EMPTY_SNAPSHOT_RESOURCE: SnapshotResourceState<never> = { status: 'empty' }

function retainData<TData>(
  state: SnapshotResourceState<TData>,
): { previous?: TData; previousDeadline?: number | null } {
  if (state.status === 'ready') {
    return { previous: state.data, previousDeadline: state.deadline }
  }
  if (state.status === 'capturing' || state.status === 'loading' || state.status === 'error') {
    return { previous: state.previous, previousDeadline: state.previousDeadline }
  }
  return {}
}

export function snapshotResourceReducer<TData>(
  state: SnapshotResourceState<TData>,
  action: SnapshotResourceAction<TData>,
): SnapshotResourceState<TData> {
  switch (action.type) {
    case 'CAPTURE_START': {
      const retained = retainData(state)
      return { status: 'capturing', key: action.key, ...retained }
    }
    case 'CAPTURE_HYDRATE':
      return { status: 'ready', key: action.key, data: action.data, deadline: action.deadline }
    case 'CAPTURE_ERROR': {
      const retained = retainData(state)
      return {
        status: 'error',
        key: action.key,
        message: action.message,
        source: 'capture',
        ...retained,
      }
    }
    case 'CAPTURE_DONE_NO_HYDRATE': {
      if (state.status !== 'capturing') return state
      return { status: 'empty' }
    }
    case 'LOAD_START': {
      const sameKey = 'key' in state && state.key === action.key
      const retained = sameKey ? retainData(state) : {}
      return { status: 'loading', key: action.key, ...retained }
    }
    case 'LOAD_SUCCESS':
      return { status: 'ready', key: action.key, data: action.data, deadline: action.deadline }
    case 'LOAD_ERROR':
      return { status: 'error', key: action.key, message: action.message, source: 'read' }
    case 'EXPIRE':
      if (state.status !== 'ready' || state.key !== action.key) return state
      return { status: 'expired', key: action.key, message: action.message }
    case 'RESET':
      return { status: 'empty' }
  }
}

export function snapshotResourceData<TData>(
  state: SnapshotResourceState<TData>,
  expectedKey: string,
): { data?: TData; deadline?: number | null } {
  if (state.status === 'ready' && state.key === expectedKey) {
    return { data: state.data, deadline: state.deadline }
  }
  if (state.status === 'capturing' && state.previous !== undefined) {
    return { data: state.previous, deadline: state.previousDeadline }
  }
  if (state.status === 'loading' && state.key === expectedKey && state.previous !== undefined) {
    return { data: state.previous, deadline: state.previousDeadline }
  }
  if (state.status === 'error' && state.source === 'capture' && state.previous !== undefined) {
    return { data: state.previous, deadline: state.previousDeadline }
  }
  return {}
}
