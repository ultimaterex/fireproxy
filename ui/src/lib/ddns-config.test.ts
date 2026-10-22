import { describe, expect, it } from 'vitest'
import { ddnsDraftChanges, initialDDNSDraft, type DDNSConfigView } from './ddns-config'
const view: DDNSConfigView = { enabled: true, v4_enabled: false, revision: 'a'.repeat(64), writable: true }
describe('DDNS policy drafts', () => {
  it('retains unspecified family state and emits only explicit changed fields', () => {
    const draft = initialDDNSDraft(view)
    expect(draft).toEqual({ enabled: 'on', v4_enabled: 'off', v6_enabled: '' })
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
