import { describe, expect, it } from 'vitest'
import { isDNSCreationView, isQueueCreationView, isRegionsView, isAppBlockCreationView } from './creation-inventory'

const scope = {kind:'network',id:'synthetic-lan',label:'Synthetic LAN'}
const rule = {rule:{id:'42',action:'block',type:'dns',target:'synthetic.test'},scope_known:true,scopes:[scope]}
const base = {revision:'reported-revision',writable:true,scopes:[scope],rules:[rule]}
describe('creation inventory read contracts',()=>{
 it('accepts empty known inventories without inventing source capabilities',()=>{
  expect(isDNSCreationView(base)).toBe(true)
  expect(isQueueCreationView({...base,rules:[]})).toBe(true)
  expect(isRegionsView({...base,countries:[],vocabulary_available:false,writable:false})).toBe(true)
  expect(isAppBlockCreationView({...base,apps:[],capability_available:false,match_unknown:true,writable:false})).toBe(true)
 })
 it('rejects incomplete identity, capability, rule and scope observations',()=>{
  for(const value of [null,{}, {...base,revision:''},{...base,writable:'true'},{...base,scopes:[null]},{...base,scopes:[scope,scope]},{...base,rules:[rule,rule]},{...base,rules:[{...rule,rule:{...rule.rule,target:42}}]},{...base,rules:[{...rule,scope_known:'false'}]},{...base,scopes_omitted:-1},{...base,missing_inventories:[{}]}]) expect(isDNSCreationView(value)).toBe(false)
 })
 it('keeps country and app capabilities typed and country queue requests source-specific',()=>{
  expect(isQueueCreationView(base,true)).toBe(false)
  expect(isQueueCreationView({...base,match_type:'country',countries:['US'],country_vocabulary:true},true)).toBe(true)
  expect(isQueueCreationView({...base,countries:['US','US']})).toBe(false)
  expect(isRegionsView({...base,countries:['US'],vocabulary_available:'true'})).toBe(false)
  expect(isAppBlockCreationView({...base,apps:['video','video'],capability_available:true,match_unknown:false})).toBe(false)
 })
})
