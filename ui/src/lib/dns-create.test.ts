import { describe, expect, it } from 'vitest'
import { dnsCreationChanges, type DNSCreationView } from './dns-create'
const view: DNSCreationView = { rules: [], scopes:[{kind:'network',id:'lan-one',label:'Synthetic LAN'}],revision:'a'.repeat(64),writable:true }
const draft = {domain:'SYNTHETIC.invalid',answer:'2001:db8:0:0::10',notes:'Synthetic note',scope:'network/lan-one'}
describe('DNS mapping creation',()=>{
 it('provides concrete field errors for hostname, address and UTF-8 notes',()=>{
  const invalid=dnsCreationChanges(view,{...draft,domain:'*.synthetic.invalid',answer:'192.0.2.10/24',notes:'é'.repeat(101)})
  expect(invalid.errors.domain).toContain('without a wildcard')
  expect(invalid.errors.answer).toContain('without a port or network prefix')
  expect(invalid.errors.notes).toContain('UTF-8 bytes')
  expect(dnsCreationChanges(view,draft).errors).toEqual({domain:undefined,answer:undefined,notes:undefined})
 })
 it('reviews normalized values and requires explicit scope',()=>{
  expect(dnsCreationChanges(view,draft)).toMatchObject({valid:true,patch:{domain:'synthetic.invalid',answer:'2001:db8::10',kind:'network',id:'lan-one'}})
  for(const change of [{scope:''},{domain:'*.synthetic.invalid'},{answer:'192.0.2.0/24'},{answer:'resolver.invalid'},{notes:'é'.repeat(101)}]) expect(dnsCreationChanges(view,{...draft,...change}).valid).toBe(false)
 })
 it('blocks paused and resolver duplicates regardless of answer or wildcard spelling',()=>{
  const rule = {rule:{id:'42',action:'resolve',type:'domain',target:'*.synthetic.invalid',section:'other' as const,disabled:true,hitCount:0},scope_known:true,scopes:view.scopes}
  expect(dnsCreationChanges({...view,rules:[rule]},draft)).toMatchObject({valid:false,duplicate:true})
  expect(dnsCreationChanges({...view,rules:[{...rule,scope_known:false,scopes:[]}]},draft).duplicate).toBe(true)
 })
})

it('compares recognized selectors separately from missing inventory labels',()=>{
 const row={rule:{id:'999',target:'synthetic.invalid',type:'dns',action:'address',section:'other' as const,disabled:true,hitCount:0},scope_known:false,selector_known:true,scopes:[{kind:'device' as const,id:'02:00:00:00:00:99',label:'02:00:00:00:00:99'}]}
 expect(dnsCreationChanges({...view,rules:[row]},draft).valid).toBe(true)
 expect(dnsCreationChanges({...view,rules:[{...row,selector_known:false}]},draft).valid).toBe(false)
})

it('distinguishes resolver creation without bypassing address duplicate guards',()=>{
 const changes=dnsCreationChanges(view,{...draft,action:'resolve'})
 expect(changes).toMatchObject({valid:true,patch:{action:'resolve',answer:'2001:db8::10'}})
 expect(changes.patch).not.toHaveProperty('ipOnly')
 expect(dnsCreationChanges(view,{...draft,action:'unknown'}).valid).toBe(false)
 const row={rule:{id:'42',target:'synthetic.invalid',type:'dns',action:'address',section:'other' as const,disabled:true,hitCount:0},scope_known:true,scopes:view.scopes}
 expect(dnsCreationChanges({...view,rules:[row]},{...draft,action:'resolve'})).toMatchObject({valid:false,duplicate:true})
})
