import { describe, expect, it } from 'vitest'
import { regionDraftChanges, type RegionsView } from './regions'
import { countryLabel } from './countries'

const view: RegionsView = { countries: ['US', 'GB'], vocabulary_available: true, rules: [], scopes: [{ kind: 'system', id: '0.0.0.0', label: 'All devices' }, { kind: 'network', id: 'lan-one', label: 'Synthetic LAN' }], revision: 'a'.repeat(64), writable: true }
describe('region block review', () => {
  it('keeps unsupported country-label inputs readable without throwing', () => {
    for (const value of ['12', '??', 'USA', '']) expect(countryLabel(value)).toBe(value)
    expect(countryLabel('us')).toContain('United States')
  })
  it('requires reported supported vocabulary and an explicit exact scope', () => {
    expect(regionDraftChanges(view, { country: 'US', scope: '', direction: 'bidirection' }).valid).toBe(false)
    expect(regionDraftChanges(view, { country: 'ZZ', scope: 'system/0.0.0.0', direction: 'bidirection' }).valid).toBe(false)
    expect(regionDraftChanges({ ...view, vocabulary_available: false }, { country: 'US', scope: 'system/0.0.0.0', direction: 'bidirection' }).valid).toBe(false)
    const change = regionDraftChanges(view, { country: 'US', scope: 'network/lan-one', direction: 'outbound' })
    expect(change.valid).toBe(true)
    expect(change.patch).toEqual({ country: 'US', kind: 'network', id: 'lan-one', direction: 'outbound', revision: view.revision })
  })
  it('blocks existing paused and unknown-scope country blocks from the add path', () => {
    const rule = { rule: { id: '42', section: 'block' as const, type: 'country', target: 'US', action: 'block', direction: 'inbound', disabled: true, hitCount: 0 }, scope_known: true, scopes: [view.scopes[1]!] }
    expect(regionDraftChanges({ ...view, rules: [rule] }, { country: 'US', scope: 'network/lan-one', direction: 'outbound' }).duplicate).toBe(true)
    expect(regionDraftChanges({ ...view, rules: [{ ...rule, scope_known: false }] }, { country: 'US', scope: 'system/0.0.0.0', direction: 'bidirection' }).valid).toBe(false)
    expect(regionDraftChanges({ ...view, rules: [rule] }, { country: 'US', scope: 'system/0.0.0.0', direction: 'bidirection' }).valid).toBe(true)
  })
})

it('compares recognized selectors separately from missing inventory labels',()=>{
 const row={rule:{id:'999',target:'US',type:'country',action:'block',section:'block' as const,disabled:true,hitCount:0},scope_known:false,selector_known:true,scopes:[{kind:'device' as const,id:'02:00:00:00:00:99',label:'02:00:00:00:00:99'}]}
 expect(regionDraftChanges({...view,rules:[row]},{ country: 'US', scope: 'system/0.0.0.0', direction: 'bidirection' }).valid).toBe(true)
 expect(regionDraftChanges({...view,rules:[{...row,selector_known:false}]},{ country: 'US', scope: 'system/0.0.0.0', direction: 'bidirection' }).valid).toBe(false)
})
