import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import {
  INITIAL_SCAN_MANAGEMENT_STATE,
  ScanManagement,
  scanManagementReducer,
} from './ScanManagement'
import { createAnon } from '@/lib/anonymity'
import type { ScanManagementView } from '@/lib/scan-management'

const sampleView: ScanManagementView = {
  review_token: 'tok-123',
  review_expires_at: new Date(Date.now() + 60_000).toISOString(),
  devices: [{ mac: '02:00:00:00:00:01', label: 'Server' }],
  snapshot: { latest: { state: 'complete' } },
  coverage: 'latest_reported_task_only',
  stop_scope: 'all_queued_and_scanning_tasks',
} as ScanManagementView

describe('scan controls entry', () => {
  it('offers explicit loading and describes authentication attempts before any operation', () => {
    const html = renderToStaticMarkup(<ScanManagement anon={null} />)
    expect(html).toContain('Load scan controls')
    expect(html).toContain('attempt authentication with known credentials')
    expect(html).toContain('No scan controls loaded; no scan operation requested')
    expect(html).not.toContain('Start reviewed scan')
  })
  it('omits all target controls in anonymity mode', () => {
    const html = renderToStaticMarkup(<ScanManagement anon={createAnon('synthetic-scan-controls')} />)
    expect(html).toContain('unavailable in anonymity mode')
    expect(html).not.toContain('Load scan controls')
    expect(html).not.toContain('Scan target device')
  })
})

describe('scanManagementReducer', () => {
  it('exits reviewing mode cleanly when EXPIRED fires instead of trapping the user', () => {
    let state = scanManagementReducer(INITIAL_SCAN_MANAGEMENT_STATE, { type: 'LOAD_START' })
    expect(state.kind).toBe('loading')

    state = scanManagementReducer(state, { type: 'LOAD_SUCCESS', view: sampleView, expired: false })
    expect(state.kind).toBe('ready')

    state = scanManagementReducer(state, { type: 'ENTER_REVIEW' })
    expect(state.kind).toBe('reviewing')

    state = scanManagementReducer(state, { type: 'EXPIRED' })
    expect(state.kind).toBe('needs_reload')
    if (state.kind === 'needs_reload') {
      expect(state.reason).toBe('expired')
      expect(state.view).toBe(sampleView)
    }

    // Cannot enter review again until reloaded.
    expect(scanManagementReducer(state, { type: 'ENTER_REVIEW' })).toBe(state)
  })

  it('transitions submitting -> needs_reload with reason submitted', () => {
    let state = scanManagementReducer(INITIAL_SCAN_MANAGEMENT_STATE, {
      type: 'LOAD_SUCCESS',
      view: sampleView,
      expired: false,
    })
    state = scanManagementReducer(state, { type: 'ENTER_REVIEW' })
    state = scanManagementReducer(state, { type: 'SUBMIT_START' })
    expect(state.kind).toBe('submitting')

    state = scanManagementReducer(state, {
      type: 'SUBMIT_DONE',
      result: null,
      message: 'Scan requested',
    })
    expect(state.kind).toBe('needs_reload')
    if (state.kind === 'needs_reload') {
      expect(state.reason).toBe('submitted')
      expect(state.message).toBe('Scan requested')
    }
  })
})
