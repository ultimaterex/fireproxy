import { describe, expect, it } from 'vitest'
import { creationConfirmed } from './creation-confirmation'
const scope = {kind:'network',id:'synthetic-lan',label:'Synthetic LAN'}
const base = {revision:'reported',writable:true,scopes:[scope],rules:[]}
const selected = {kind:scope.kind,id:scope.id,revision:'previous'}
const rule = (action:string,type:string,target:string,direction:string) => ({rule:{id:'99',action,type,target,direction,disabled:false},scope_known:true,scopes:[scope]})
describe('creation responses match reviewed intent',()=>{
 it('confirms country and app blocks only with their exact target and scope',()=>{
  const row=rule('block','country','US','outbound'), patch={...selected,country:'US',direction:'outbound'}
  const result={rule:row,view:{...base,rules:[row],countries:['US'],vocabulary_available:true}}
  expect(creationConfirmed('region',result,patch)).toBe(true)
  expect(creationConfirmed('region',result,{...patch,country:'GB'})).toBe(false)
  expect(creationConfirmed('region',result,patch,['99'])).toBe(false)
  const app={rule:rule('block','category','TLX-fw-video','outbound'),view:{...base,apps:['video'],capability_available:true,match_unknown:false}}
  expect(creationConfirmed('app',app,{...selected,app:'video',direction:'outbound'})).toBe(true)
  expect(creationConfirmed('app',app,{...selected,app:'other',direction:'outbound'})).toBe(false)
  expect(creationConfirmed('app',{...app,rule:{...app.rule,scopes:[]}},{...selected,app:'video',direction:'outbound'})).toBe(false)
 })
 it('requires exact queue direction, cap, priority and discipline',()=>{
  const row={...rule('qos','dns','synthetic.test','bidirection'),rule:{...rule('qos','dns','synthetic.test','bidirection').rule,trafficDirection:'upload',priority:4,rateLimitMbps:20,qdisc:'cake'}}
  const patch={...selected,type:'dns',target:'synthetic.test',traffic_direction:'upload',priority:4,rate_limit_mbps:20,discipline:'cake'}
  const result={rule:row,view:{...base,rules:[row]}}
  expect(creationConfirmed('queue',result,patch)).toBe(true)
  for(const change of [{rate_limit_mbps:30},{priority:6},{traffic_direction:'download'},{discipline:'fq_codel'},{id:'other'}]) expect(creationConfirmed('queue',result,{...patch,...change})).toBe(false)
 })
 it('requires a complete matching DNS record and corresponding new inventory row',()=>{
  const row=rule('address','dns','synthetic.test','outbound'),patch={...selected,domain:'synthetic.test',answer:'2001:db8::1',notes:'draft'}
  const result={record:{id:'99',domain:patch.domain,answer:'2001:0db8:0:0::1',notes:'draft',action:'address',type:'dns',revision:'reported',writable:true,scope_known:true,scopes:[scope]},view:{...base,rules:[row]}}
  expect(creationConfirmed('dns',result,patch)).toBe(true)
  expect(creationConfirmed('dns',{...result,record:{...result.record,answer:'192.0.2.1'}},patch)).toBe(false)
  expect(creationConfirmed('dns',{...result,view:base},patch)).toBe(false)
  expect(creationConfirmed('dns',result,patch,['99'])).toBe(false)
  expect(creationConfirmed('dns',{record:{id:'99'}},patch)).toBe(false)
 })
})
