import { describe, expect, it } from 'vitest'
import { isSafeSearchConfigView, searchPatchConfirmed, initialSearchDraft, searchDraftChanges, type SafeSearchConfigView } from './safe-search-config'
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


describe('Safe Search observations',()=>{
 it('accepts missing and legacy string modes without inventing defaults',()=>{
  expect(isSafeSearchConfigView(view)).toBe(true)
  expect(isSafeSearchConfigView({...view,platforms:[]})).toBe(true)
  for(const value of [null,{}, {...view,platforms:[{id:'google',mode:false}]},{...view,platforms:[view.platforms[0],view.platforms[0]]},{...view,writable:'true'}])expect(isSafeSearchConfigView(value)).toBe(false)
 })
 it('confirms requested preferences while preserving untouched platforms',()=>{
  const after={...view,platforms:view.platforms.map(row=>row.id==='google'?{...row,mode:'off'}:row)}
  expect(searchPatchConfirmed(view,after,{google:'off'})).toBe(true)
  expect(searchPatchConfirmed(view,view,{google:'off'})).toBe(false)
  expect(searchPatchConfirmed(view,{...after,platforms:after.platforms.filter(row=>row.id!=='youtube')},{google:'off'})).toBe(false)
  expect(searchPatchConfirmed(view,view,{bing:'off'})).toBe(false)
 })
})
