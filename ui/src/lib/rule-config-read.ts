import type { FwAppRule } from './types'
export type RuleConfigView = {rule:FwAppRule;revision:string;writable:boolean}
const object=(v:unknown):v is Record<string,unknown>=>!!v&&typeof v==='object'&&!Array.isArray(v)
export function isRuleConfigView(v:unknown,id:string):v is RuleConfigView {
 if(!object(v)||!object(v.rule)||typeof v.revision!=='string'||!v.revision.trim()||typeof v.writable!=='boolean')return false
 const r=v.rule
 return r.id===id&&['action','type','target'].every(key=>typeof r[key]==='string')&&typeof r.disabled==='boolean'
 && ['section','notes','name','direction','trafficDirection','qdisc','cronTime','scheduleTimezone','scopeLabel','purpose','method','activatedTime','timestamp'].every(key=>r[key]===undefined||typeof r[key]==='string')
 && ['priority','rateLimitMbps','durationSeconds','expireSeconds','hitCount','lastHitTs','thresholdMinutes','offsetSeconds'].every(key=>r[key]===undefined||typeof r[key]==='number'&&Number.isFinite(r[key]))
 && ['scope','tags'].every(key=>r[key]===undefined||Array.isArray(r[key])&&r[key].every(item=>typeof item==='string'))
 && (r.readOnly===undefined||typeof r.readOnly==='boolean')
}
export function ruleConfigConfirmed(before:RuleConfigView,after:RuleConfigView,patch:Record<string,unknown>):boolean {
 const a=after.rule,b=before.rule
 for(const key of ['id','action','type','target','direction','trafficDirection','disabled','expireSeconds','purpose','method','readOnly'] as const)if(a[key]!==b[key])return false
 for(const key of ['scope','tags'] as const)if(JSON.stringify([...(a[key]??[])].sort())!==JSON.stringify([...(b[key]??[])].sort()))return false
 for(const [request,field] of [['notes','notes'],['priority','priority'],['rate_limit_mbps','rateLimitMbps'],['discipline','qdisc']] as const){
  const expected=patch[request]===undefined?b[field]:patch[request]
  if(field==='notes'?(a.notes??'')!==(expected??''):(a[field]!==expected))return false
 }
 if(patch.schedule!==undefined){
  if(!object(patch.schedule))return false
  return (a.cronTime??'')===patch.schedule.cron_time&&(patch.schedule.duration_seconds===0?a.durationSeconds==null||a.durationSeconds===0:a.durationSeconds===patch.schedule.duration_seconds)
 }
 return a.cronTime===b.cronTime&&a.durationSeconds===b.durationSeconds
}
