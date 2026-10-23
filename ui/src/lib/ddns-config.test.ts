import { describe, expect, it } from 'vitest'
import { ddnsDraftChanges, initialDDNSDraft, type DDNSConfigView } from './ddns-config'
const view: DDNSConfigView = { enabled: true, v4_enabled: false, revision: 'a'.repeat(64), writable: true }
describe('DDNS policy drafts', () => {
  it('retains unspecified family state and emits only explicit changed fields', () => {
    const draft = initialDDNSDraft(view)
    expect(draft).toEqual({ enabled: 'on', v4_enabled: 'off', v6_enabled: '', wan: 'keep', clearAddressOverride: false })
    expect(ddnsDraftChanges(view, draft).changed).toBe(false)
    const changes = ddnsDraftChanges(view, { ...draft, v6_enabled: 'off' })
    expect(changes.patch).toEqual({ revision: view.revision, v6_enabled: false })
    expect(changes.rows).toEqual([{ label: 'IPv6 publication', before: 'Unspecified', after: 'off' }])
    expect(changes.valid).toBe(true)
  })
  it('rejects invalid state and does not turn a blank selection into a valid disable', () => {
    expect(ddnsDraftChanges(view, { ...initialDDNSDraft(view), enabled: '' }).valid).toBe(false)
    expect(ddnsDraftChanges(view, { ...initialDDNSDraft(view), v6_enabled: 'unexpected' }).valid).toBe(false)
  })
})


describe('DDNS WAN selection', () => {
  const wanView: DDNSConfigView = { ...view, wan_mode: 'unreported', address_override: true, wan_selection_available: true, wans: [{ id: 'wan-one', name: 'eth0' }] }
  it('preserves unreported selectors on boolean-only edits', () => {
    const changes = ddnsDraftChanges(wanView, { ...initialDDNSDraft(wanView), enabled: 'off' })
    expect(changes.patch).toEqual({ revision: view.revision, enabled: false })
    expect(changes.valid).toBe(true)
  })
  it('requires explicit override removal and exact reported WAN', () => {
    const draft = { ...initialDDNSDraft(wanView), wan: 'wan-one' }
    expect(ddnsDraftChanges(wanView, draft).valid).toBe(false)
    const changes = ddnsDraftChanges(wanView, { ...draft, clearAddressOverride: true })
    expect(changes.valid).toBe(true)
    expect(changes.patch).toEqual({ revision: view.revision, wan_selection: { mode: 'wan', id: 'wan-one' }, clear_address_override: true })
    expect(changes.rows).toContainEqual({ label: 'Explicit address override', before: 'Configured (address withheld)', after: 'Removed' })
    expect(ddnsDraftChanges(wanView, { ...draft, wan: 'missing', clearAddressOverride: true }).valid).toBe(false)
    expect(ddnsDraftChanges({ ...wanView, wan_selection_available: false }, { ...draft, clearAddressOverride: true }).valid).toBe(false)
  })
  it('reviews automatic selector removal without inventing an ID', () => {
    const changes = ddnsDraftChanges(wanView, { ...initialDDNSDraft(wanView), wan: 'automatic', clearAddressOverride: true })
    expect(changes.valid).toBe(true)
    expect(changes.patch.wan_selection).toEqual({ mode: 'automatic' })
  })
})
