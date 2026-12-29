import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { submitDNSRecordCreation } from './DNSRecordCreate'
import {
  createReviewedMutationState,
  reviewedMutationReducer,
} from '@/lib/reviewed-mutation'
import type { DNSCreationView } from '@/lib/dns-create'

const mockView: DNSCreationView = {
  scopes: [{ kind: 'tag', id: '7', label: 'Lab', tag_type: 'group' }],
  rules: [],
  writable: true,
  revision: 'a'.repeat(64),
}

const mockPatch = {
  action: 'address',
  domain: 'example.test',
  answer: '192.0.2.10',
  kind: 'tag',
  id: '7',
  notes: '',
  revision: mockView.revision,
}

describe('DNSRecordCreate submit + reviewedMutationReducer', () => {
  beforeEach(() => {
    vi.stubGlobal('window', new EventTarget())
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('keeps the form editable and does NOT lock needsReload on HTTP 400 validation error', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response('bad request', { status: 400 }))

    let state = createReviewedMutationState<DNSCreationView>(false)
    state = reviewedMutationReducer(state, { type: 'LOAD_SUCCESS', view: mockView })
    state = reviewedMutationReducer(state, { type: 'ENTER_REVIEW' })
    expect(state.phase).toBe('reviewing')

    state = reviewedMutationReducer(state, { type: 'SUBMIT_START' })
    expect(state.phase).toBe('submitting')
    expect(state.needsReload).toBe(false)

    const outcome = await submitDNSRecordCreation(mockPatch, [])
    expect(outcome.createdId).toBeUndefined()
    expect(outcome.action.type).toBe('SUBMIT_VALIDATION_ERROR')

    state = reviewedMutationReducer(state, outcome.action)
    expect(state.phase).toBe('editing')
    expect(state.needsReload).toBe(false)
    expect(state.message).toContain('draft retained')

    // User can immediately re-enter review without reloading.
    state = reviewedMutationReducer(state, { type: 'ENTER_REVIEW' })
    expect(state.phase).toBe('reviewing')
  })

  it('locks needsReload on HTTP 409 conflict, 500 error, and network failure', async () => {
    for (const scenario of [
      () => Promise.resolve(new Response('conflict', { status: 409 })),
      () => Promise.resolve(new Response('server error', { status: 500 })),
      () => Promise.reject(new Error('network down')),
    ]) {
      vi.mocked(fetch).mockImplementationOnce(scenario)
      let state = createReviewedMutationState<DNSCreationView>(false)
      state = reviewedMutationReducer(state, { type: 'LOAD_SUCCESS', view: mockView })
      state = reviewedMutationReducer(state, { type: 'ENTER_REVIEW' })
      state = reviewedMutationReducer(state, { type: 'SUBMIT_START' })

      const outcome = await submitDNSRecordCreation(mockPatch, [])
      expect(outcome.action.type).toBe('SUBMIT_LOCKED')
      state = reviewedMutationReducer(state, outcome.action)
      expect(state.phase).toBe('needs_reload')
      expect(state.needsReload).toBe(true)
    }
  })

  it('only clears needsReload on explicit RELOAD action (StrictMode-safe)', () => {
    let state = createReviewedMutationState<DNSCreationView>(true)
    // Implicit initial load must keep needsReload locked.
    state = reviewedMutationReducer(state, { type: 'LOAD_START', clearMessage: true })
    state = reviewedMutationReducer(state, { type: 'LOAD_SUCCESS', view: mockView })
    expect(state.needsReload).toBe(true)
    expect(state.phase).toBe('needs_reload')

    // Explicit user reload: even if StrictMode runs LOAD_START twice, explicitReload stays true until LOAD_SUCCESS.
    state = reviewedMutationReducer(state, { type: 'RELOAD', explicit: true })
    state = reviewedMutationReducer(state, { type: 'LOAD_START', clearMessage: true })
    state = reviewedMutationReducer(state, { type: 'LOAD_START', clearMessage: true })
    expect(state.explicitReload).toBe(true)

    state = reviewedMutationReducer(state, { type: 'LOAD_SUCCESS', view: mockView })
    expect(state.needsReload).toBe(false)
    expect(state.explicitReload).toBe(false)
    expect(state.phase).toBe('editing')
  })
})
