import { describe, expect, it } from 'vitest'
import { normalizeQueueTarget, queueCreationChanges, type QueueCreationView } from './queue-create'
const view: QueueCreationView = { rules: [], scopes: [{kind:'network',id:'lan-one',label:'Synthetic LAN'}],revision:'a'.repeat(64),writable:true }
const draft = {type:'dns',target:'SYNTHETIC.invalid',scope:'network/lan-one',traffic:'upload',priority:'4',rate:'12.5',discipline:'cake'}
describe('new queue rules',()=>{
 it('normalizes concrete match values for review and rejects wildcard syntax',()=>{
  expect(normalizeQueueTarget('dns',' Example.TEST ')).toBe('example.test')
  expect(normalizeQueueTarget('dns','*.example.test')).toBeNull()
  expect(normalizeQueueTarget('ip','192.0.2.99/24')).toBe('192.0.2.0/24')
  expect(normalizeQueueTarget('ip','2001:db8:0:0::1234/64')).toBe('2001:db8::/64')
  expect(normalizeQueueTarget('ip','::ffff:192.0.2.1')).toBe('192.0.2.1')
  expect(normalizeQueueTarget('ip','192.0.2.1/33')).toBeNull()
  expect(normalizeQueueTarget('ip','2001:db8::/129')).toBeNull()
 })
 it('requires explicit known scope and positive supported shaping configuration',()=>{
  expect(queueCreationChanges(view,draft)).toMatchObject({valid:true,patch:{target:'synthetic.invalid',kind:'network',id:'lan-one',traffic_direction:'upload',priority:4,rate_limit_mbps:12.5,discipline:'cake'}})
  for(const change of [{scope:''},{rate:'0'},{priority:'3'},{traffic:'bidirection'},{discipline:'netem'}]) expect(queueCreationChanges(view,{...draft,...change}).valid).toBe(false)
 })
 it('blocks paused duplicates regardless of caps and unknown selectors',()=>{
  const row = {rule:{id:'42',action:'qos',type:'dns',target:'synthetic.invalid',trafficDirection:'upload',section:'other' as const,disabled:true,hitCount:0,priority:2,rateLimitMbps:99},scope_known:true,scopes:view.scopes}
  expect(queueCreationChanges({...view,rules:[row]},draft)).toMatchObject({valid:false,duplicate:true})
  expect(queueCreationChanges({...view,rules:[{...row,scope_known:false,scopes:[]}]},draft).duplicate).toBe(true)
  expect(queueCreationChanges({...view,rules:[row]},{...draft,traffic:'download'}).valid).toBe(true)
 })
})

it('compares recognized selectors separately from missing inventory labels',()=>{
 const row={rule:{id:'999',target:'synthetic.invalid',type:'dns',action:'qos',trafficDirection:'upload',section:'other' as const,disabled:true,hitCount:0},scope_known:false,selector_known:true,scopes:[{kind:'device' as const,id:'02:00:00:00:00:99',label:'02:00:00:00:00:99'}]}
 expect(queueCreationChanges({...view,rules:[row]},draft).valid).toBe(true)
 expect(queueCreationChanges({...view,rules:[{...row,selector_known:false}]},draft).valid).toBe(false)
})


it('requires a reported country and blocks matching paused country QoS rules',()=>{
 const countryView={...view,countries:['CA','US'],country_vocabulary:true}
 const countryDraft={...draft,type:'country',target:'us'}
 expect(queueCreationChanges(countryView,countryDraft)).toMatchObject({valid:true,target:'US',patch:{type:'country',target:'US'}})
 for(const changes of [{countries:[]},{country_vocabulary:false},{country_match_unknown:true}]) expect(queueCreationChanges({...countryView,...changes},countryDraft).valid).toBe(false)
 expect(queueCreationChanges(countryView,{...countryDraft,target:'ZZ'}).valid).toBe(false)
 const row={rule:{id:'42',action:'qos',type:'country',target:'US',trafficDirection:'upload',section:'other' as const,disabled:true,hitCount:0},scope_known:true,scopes:view.scopes}
 expect(queueCreationChanges({...countryView,rules:[row]},countryDraft)).toMatchObject({valid:false,duplicate:true})
 expect(queueCreationChanges({...countryView,rules:[row]},{...countryDraft,target:'CA'}).valid).toBe(true)
})
