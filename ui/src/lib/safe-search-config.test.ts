import { describe, expect, it } from 'vitest'
import { initialSearchDraft, searchDraftChanges, type SafeSearchConfigView } from './safe-search-config'
const view: SafeSearchConfigView = { revision: 'a'.repeat(64), writable: true, platforms: [{ id: 'google', mode: 'on' }, { id: 'youtube', mode: 'on' }, { id: 'bing' }] }
describe('Safe Search platform drafts', () => {
  it('retains unknown and legacy values without default choices or no-op patches', () => {
    const draft = initialSearchDraft(view)
    expect(draft.bing).toBe(''); expect(draft.brave).toBe(''); expect(draft.youtube).toBe('on')
    expect(searchDraftChanges(view, draft)).toMatchObject({ changed: false, valid: true, patch: { platforms: {} } })
  })
  it('submits only explicitly changed supported platforms', () => {
    const changes = searchDraftChanges(view, { ...initialSearchDraft(view), google: 'off', youtube: 'moderate' })
    expect(changes.patch).toEqual({ revision: view.revision, platforms: { google: 'off', youtube: 'moderate' } })
    expect(changes.rows).toEqual([{ id: 'google', before: 'on', after: 'off' }, { id: 'youtube', before: 'on', after: 'moderate' }])
    expect(changes.valid).toBe(true)
  })
  it('rejects unsupported choices and clearing known values', () => {
    expect(searchDraftChanges(view, { ...initialSearchDraft(view), google: 'strict' }).valid).toBe(false)
    expect(searchDraftChanges(view, { ...initialSearchDraft(view), youtube: '' }).valid).toBe(false)
  })
})
