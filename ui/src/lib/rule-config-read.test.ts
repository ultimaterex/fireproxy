import { describe, expect, it } from 'vitest'
import { isRuleConfigView, ruleConfigConfirmed } from './rule-config-read'
const view={rule:{id:'42',section:'other' as const,action:'qos',type:'dns',target:'synthetic.test',disabled:false,hitCount:0,notes:'original',priority:4,rateLimitMbps:20,qdisc:'cake',scope:['synthetic-client'],expireSeconds:1234},revision:'reported',writable:true}
describe('selected rule observation contract',()=>{
 it('requires selected identity and typed optional metadata',()=>{
  expect(isRuleConfigView(view,'42')).toBe(true)
  expect(isRuleConfigView(view,'99')).toBe(false)
  for(const bad of [null,{}, {...view,rule:null},{...view,revision:''},{...view,rule:{...view.rule,disabled:undefined}},{...view,rule:{...view.rule,priority:'4'}},{...view,rule:{...view.rule,scope:[{}]}}])expect(isRuleConfigView(bad,'42')).toBe(false)
 })
 it('confirms only requested metadata while preserving match, scope, pause and expiry',()=>{
  const next={...view,rule:{...view.rule,notes:'draft',rateLimitMbps:30}}
  expect(ruleConfigConfirmed(view,next,{revision:'old',notes:'draft',rate_limit_mbps:30})).toBe(true)
  for(const rule of [{...next.rule,id:'99'},{...next.rule,target:'other.test'},{...next.rule,scope:[]},{...next.rule,expireSeconds:4321},{...next.rule,disabled:true},{...next.rule,priority:6},{...next.rule,rateLimitMbps:20}])expect(ruleConfigConfirmed(view,{...next,rule},{notes:'draft',rate_limit_mbps:30})).toBe(false)
 })
 it('checks schedule set and removal without interpreting omitted duration as zero for set',()=>{
  expect(ruleConfigConfirmed(view,{...view,rule:{...view.rule,cronTime:'0 9 * * *',durationSeconds:3600}},{schedule:{cron_time:'0 9 * * *',duration_seconds:3600}})).toBe(true)
  expect(ruleConfigConfirmed(view,{...view,rule:{...view.rule,cronTime:'0 9 * * *'}},{schedule:{cron_time:'0 9 * * *',duration_seconds:3600}})).toBe(false)
  expect(ruleConfigConfirmed(view,view,{schedule:{cron_time:'',duration_seconds:0}})).toBe(true)
 })
})
