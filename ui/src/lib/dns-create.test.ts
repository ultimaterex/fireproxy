import { describe, expect, it } from 'vitest'
import { dnsCreationChanges, type DNSCreationView } from './dns-create'
const view: DNSCreationView = { rules: [], scopes:[{kind:'network',id:'lan-one',label:'Synthetic LAN'}],revision:'a'.repeat(64),writable:true }
const draft = {domain:'SYNTHETIC.invalid',answer:'2001:db8:0:0::10',notes:'Synthetic note',scope:'network/lan-one'}
describe('DNS mapping creation',()=>{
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
