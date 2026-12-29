export type UsageFeatureView = {enabled?:boolean;override?:boolean;alarm_feature_enabled?:boolean;can_enable:boolean;revision:string}
export function usageFeatureDraft(view:UsageFeatureView){return view.override==null?'':view.override?'on':'off'}
export function usageFeatureChanges(view:UsageFeatureView,draft:string){return {changed:draft!==usageFeatureDraft(view),valid:['on','off'].includes(draft)&&(draft==='off'||view.can_enable),patch:{revision:view.revision,enabled:draft==='on'}}}

export function isUsageFeatureView(value:unknown):value is UsageFeatureView {
 if(!value||typeof value!=='object'||Array.isArray(value))return false
 const v=value as Record<string,unknown>
 return typeof v.revision==='string'&&!!v.revision.trim()&&typeof v.can_enable==='boolean'&&['enabled','override','alarm_feature_enabled'].every(key=>v[key]===undefined||typeof v[key]==='boolean')
}
