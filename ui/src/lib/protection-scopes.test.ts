import { describe, expect, it } from 'vitest'
import { isProtectionScope, isProtectionScopesView, protectionOverrideLabel, protectionScopeChanges, type ProtectionScope } from './protection-scopes'

const scope: ProtectionScope = { kind: 'device', id: '02:00:00:00:00:01', label: 'Synthetic client', state: 'inherit', revision: 'a'.repeat(64), writable: true }
describe('scoped protection policy drafts', () => {
  it('keeps inherit, explicit exclusion, unset and unknown distinct', () => {
    expect(new Set(['inherit', 'exclude', 'unset', 'unknown'].map(protectionOverrideLabel)).size).toBe(4)
    expect(protectionScopeChanges('adblock', scope, 'inherit').changed).toBe(false)
    const change = protectionScopeChanges('safe_search', scope, 'exclude')
    expect(change.valid).toBe(true)
    expect(change.patch).toEqual({ service: 'safe_search', kind: 'device', id: scope.id, revision: scope.revision, state: 'exclude' })
  })
  it('does not manufacture a draft/default from missing settings', () => {
    for (const state of ['unset', 'unknown']) {
      const unchanged = protectionScopeChanges('adblock', { ...scope, state }, '')
      expect(unchanged.valid).toBe(false)
      expect(unchanged.changed).toBe(false)
      expect(protectionScopeChanges('adblock', { ...scope, state }, 'on').valid).toBe(true)
    }
  })
  it('restricts system defaults separately from scoped override choices', () => {
    const system = { ...scope, kind: 'system' as const, id: '0.0.0.0', state: 'on' }
    expect(protectionScopeChanges('adblock', system, 'off').valid).toBe(true)
    expect(protectionScopeChanges('adblock', system, 'exclude').valid).toBe(false)
    expect(protectionScopeChanges('adblock', scope, 'off').valid).toBe(false)
    expect(protectionScopeChanges('adblock', { ...scope, writable: false }, 'on').valid).toBe(false)
  })
})


describe('protection scope read identity',()=>{
 const view={service:'adblock',runtime_enabled:false,scopes:[scope]}
 it('accepts explicit false, empty and honest unknown scope states',()=>{
  expect(isProtectionScopesView(view,'adblock')).toBe(true)
  expect(isProtectionScopesView({...view,scopes:[]},'adblock')).toBe(true)
  expect(isProtectionScope({...scope,state:'unknown',writable:false})).toBe(true)
 })
 it('rejects wrong service, duplicate identity and malformed policy metadata',()=>{
  expect(isProtectionScopesView(view,'safe_search')).toBe(false)
  for(const value of [null,{}, {...view,scopes:[scope,scope]}, {...view,runtime_enabled:'false'}, {...view,omitted:-1}, {...view,scopes:[{...scope,writable:'true'}]}, {...view,scopes:[{...scope,state:null}]}, {...view,scopes:[{...scope,revision:''}]}])expect(isProtectionScopesView(value,'adblock')).toBe(false)
 })
})
