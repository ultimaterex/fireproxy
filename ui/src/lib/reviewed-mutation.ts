import { useEffect, useReducer, useRef } from 'react'

export type ReviewedMutationPhase =
  | 'loading'
  | 'editing'
  | 'reviewing'
  | 'submitting'
  | 'needs_reload'

export interface ReviewedMutationState<TView> {
  phase: ReviewedMutationPhase
  view: TView | null
  /** True when the active load was explicitly requested by the user. */
  explicitReload: boolean
  /** Monotonic counter incremented to trigger reload effects. */
  revision: number
  /** True when the most recent load failed (retaining any prior view). */
  loadFailed: boolean
  /** User-facing status or error message. */
  message: string
  /** True when an explicit reload is required before another submission. */
  needsReload: boolean
}

export type ReviewedMutationAction<TView> =
  | { type: 'RELOAD'; explicit: boolean }
  | { type: 'LOAD_START'; clearMessage?: boolean }
  | { type: 'LOAD_SUCCESS'; view: TView; clearMessageOnExplicit?: boolean; clearNeedsReload?: boolean }
  | { type: 'LOAD_ERROR'; message?: string; lockReload?: boolean }
  | { type: 'ENTER_REVIEW' }
  | { type: 'EXIT_REVIEW'; clearMessage?: boolean }
  | { type: 'SUBMIT_START' }
  | { type: 'SUBMIT_VALIDATION_ERROR'; message: string }
  | { type: 'SUBMIT_LOCKED'; message: string }
  | { type: 'SUBMIT_SUCCESS'; view?: TView; message?: string; lockReload: boolean }
  | { type: 'UPDATE_VIEW'; updater: (view: TView | null) => TView | null }
  | { type: 'RESET_DRAFT' }

export function createReviewedMutationState<TView>(
  initialNeedsReload = false,
): ReviewedMutationState<TView> {
  return {
    phase: 'loading',
    view: null,
    explicitReload: false,
    revision: 0,
    loadFailed: false,
    message: '',
    needsReload: initialNeedsReload,
  }
}

export function reviewedMutationReducer<TView>(
  state: ReviewedMutationState<TView>,
  action: ReviewedMutationAction<TView>,
): ReviewedMutationState<TView> {
  switch (action.type) {
    case 'RELOAD':
      return {
        ...state,
        phase: 'loading',
        explicitReload: action.explicit,
        revision: state.revision + 1,
        loadFailed: false,
      }
    case 'LOAD_START':
      return {
        ...state,
        phase: 'loading',
        loadFailed: false,
        message: action.clearMessage ? '' : state.message,
      }
    case 'LOAD_SUCCESS': {
      const nextNeedsReload =
        state.explicitReload || action.clearNeedsReload ? false : state.needsReload
      return {
        ...state,
        phase: nextNeedsReload ? 'needs_reload' : 'editing',
        view: action.view,
        explicitReload: false,
        loadFailed: false,
        needsReload: nextNeedsReload,
        message:
          state.explicitReload && action.clearMessageOnExplicit
            ? ''
            : state.message,
      }
    }
    case 'LOAD_ERROR': {
      const nextNeedsReload = action.lockReload === false ? state.needsReload : true
      return {
        ...state,
        phase: nextNeedsReload ? 'needs_reload' : 'editing',
        explicitReload: false,
        loadFailed: true,
        needsReload: nextNeedsReload,
        message: action.message !== undefined ? action.message : state.message,
      }
    }
    case 'ENTER_REVIEW':
      if (state.phase !== 'editing' || state.needsReload || state.view === null) {
        return state
      }
      return {
        ...state,
        phase: 'reviewing',
      }
    case 'EXIT_REVIEW':
      if (state.phase !== 'reviewing') return state
      return {
        ...state,
        phase: state.needsReload ? 'needs_reload' : 'editing',
        message: action.clearMessage ? '' : state.message,
      }
    case 'SUBMIT_START':
      if (state.phase !== 'reviewing' || state.needsReload) return state
      return {
        ...state,
        phase: 'submitting',
        message: '',
      }
    case 'SUBMIT_VALIDATION_ERROR':
      // Validation errors (HTTP 400) retain the draft and keep the form editable
      // without locking needsReload.
      return {
        ...state,
        phase: 'editing',
        needsReload: false,
        message: action.message,
      }
    case 'SUBMIT_LOCKED':
      return {
        ...state,
        phase: 'needs_reload',
        needsReload: true,
        message: action.message,
      }
    case 'SUBMIT_SUCCESS':
      return {
        ...state,
        phase: action.lockReload ? 'needs_reload' : 'editing',
        needsReload: action.lockReload,
        view: action.view !== undefined ? action.view : state.view,
        message: action.message !== undefined ? action.message : state.message,
      }
    case 'UPDATE_VIEW':
      return {
        ...state,
        view: action.updater(state.view),
      }
    case 'RESET_DRAFT':
      if (state.phase === 'submitting') return state
      return {
        ...state,
        phase:
          state.phase === 'loading'
            ? 'loading'
            : state.needsReload
              ? 'needs_reload'
              : 'editing',
        message: '',
      }
  }
}

export function useReviewedMutation<TView>(options?: {
  initialNeedsReload?: boolean
  onNeedsReloadChange?: (needsReload: boolean) => void
}) {
  const [state, dispatch] = useReducer(
    reviewedMutationReducer<TView>,
    options?.initialNeedsReload ?? false,
    createReviewedMutationState<TView>,
  )
  const onNeedsReloadChange = useRef(options?.onNeedsReloadChange)
  onNeedsReloadChange.current = options?.onNeedsReloadChange
  const previousNeedsReload = useRef(state.needsReload)

  useEffect(() => {
    if (previousNeedsReload.current !== state.needsReload) {
      previousNeedsReload.current = state.needsReload
      onNeedsReloadChange.current?.(state.needsReload)
    }
  }, [state.needsReload])

  return [state, dispatch] as const
}
