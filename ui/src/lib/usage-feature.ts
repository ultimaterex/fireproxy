export type UsageFeatureView = {enabled?:boolean;override?:boolean;alarm_feature_enabled?:boolean;can_enable:boolean;revision:string}
export function usageFeatureDraft(view:UsageFeatureView){return view.override==null?'':view.override?'on':'off'}
export function usageFeatureChanges(view:UsageFeatureView,draft:string){return {changed:draft!==usageFeatureDraft(view),valid:['on','off'].includes(draft)&&(draft==='off'||view.can_enable),patch:{revision:view.revision,enabled:draft==='on'}}}
