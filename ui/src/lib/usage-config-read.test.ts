import { expect, it } from 'vitest'
import { isUsagePlanView, usagePlanConfirmed, type UsagePlanView } from './usage-plan'
import { isUsageFeatureView } from './usage-feature'
const plan:UsagePlanView={total_bytes:1000,reset_day:15,wans:[{id:'synthetic-wan',total_bytes:200,reset_day:3,alarm_enabled:false}],revision:'reported',writable:true}
it('validates unique typed plan identities and preserves unknown feature fields',()=>{
 expect(isUsagePlanView(plan)).toBe(true)
 for(const value of [null,{}, {...plan,wans:[...plan.wans,...plan.wans]},{...plan,total_bytes:Number.MAX_SAFE_INTEGER+1},{...plan,wans:[{id:'synthetic-wan',alarm_enabled:'false'}]},{...plan,reported_wans:[null]}])expect(isUsagePlanView(value)).toBe(false)
 expect(isUsageFeatureView({revision:'reported',can_enable:false})).toBe(true)
 for(const value of [null,{}, {revision:'reported',can_enable:true,enabled:'false'},{revision:'reported',can_enable:true,override:null}])expect(isUsageFeatureView(value)).toBe(false)
})
it('confirms exact plan changes, inheritance removals and retained alarm flags',()=>{
 const inherited={...plan,wans:[{id:'synthetic-wan',reset_day:3,alarm_enabled:false}]}
 expect(usagePlanConfirmed(plan,inherited,{revision:'old',wans:[{id:'synthetic-wan',inherit_total:true}]})).toBe(true)
 expect(usagePlanConfirmed(plan,plan,{revision:'old',wans:[{id:'synthetic-wan',inherit_total:true}]})).toBe(false)
 expect(usagePlanConfirmed(plan,{...plan,total_bytes:2000},{revision:'old',total_bytes:2000})).toBe(true)
 expect(usagePlanConfirmed(plan,{...plan,wans:[]},{revision:'old',total_bytes:1000})).toBe(false)
 expect(usagePlanConfirmed(plan,{...plan,wans:[{...plan.wans[0]!,alarm_enabled:true}]},{revision:'old'})).toBe(false)
 const created={...plan,wans:[...plan.wans,{id:'new-wan',total_bytes:300,reset_day:4,alarm_enabled:false}]}
 expect(usagePlanConfirmed(plan,created,{revision:'old',wans:[{id:'new-wan',create:true,total_bytes:300,reset_day:4}]})).toBe(true)
 expect(usagePlanConfirmed(plan,{...created,wans:[...plan.wans,{...created.wans[1]!,alarm_enabled:true}]},{revision:'old',wans:[{id:'new-wan',create:true,total_bytes:300,reset_day:4}]})).toBe(false)
})
