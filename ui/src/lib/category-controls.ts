import { isScopedControlRules } from './creation-inventory'
import type { RegionRule } from './regions'
import type { CategoryAppCapabilities } from './category-app-capabilities'

export type CategoryCustomDefinition = { id: string; name?: string; element_count?: number }
export type CategoryCustomDefinitions = { categories: CategoryCustomDefinition[]; omitted?: number; invalid?: number }
export type CategoryControlsView = { custom_definitions?: CategoryCustomDefinitions; rules: RegionRule[]; app_capabilities?: CategoryAppCapabilities; inventory_rules?: number; rules_omitted?: number; scopes_omitted?: number; missing_inventories?: string[] }
// Display labels for source identifiers. This is not a supported-category picker.
const CATEGORY_LABELS: Record<string,string> = { porn: 'Adult content', gamble: 'Gambling', games: 'Gaming', social: 'Social', av: 'Video', shopping: 'Shopping', p2p: 'Peer-to-peer', vpn: 'VPN', doh: 'DNS over HTTPS', lookalike_domain: 'Lookalike domains', nrd: 'NRD category', default_c: 'Active Protect category' }
export const categoryLabel = (id: string) => Object.hasOwn(CATEGORY_LABELS,id) ? CATEGORY_LABELS[id]! : id
export function configuredCategoryLabel(view: CategoryControlsView, id: string) {
  return view.custom_definitions?.categories.find(entry => entry.id === id)?.name || categoryLabel(id)
}
export function categoryRules(view: CategoryControlsView, query: string, target: string, state: string, scope: string) {
  const search = query.trim().toLowerCase()
  return view.rules.filter(row => {
    const scopeMatches = !scope || (scope === 'unknown' ? !row.scope_known : row.scope_known && row.scopes.some(item => `${item.kind}/${item.id}` === scope))
    return (!target || row.rule.target === target) && (!state || (state === 'paused' ? row.rule.disabled : !row.rule.disabled)) && scopeMatches && (!search || [row.rule.id, row.rule.target, categoryLabel(row.rule.target), configuredCategoryLabel(view, row.rule.target), row.rule.action, row.rule.scopeLabel, ...row.scopes.map(item => item.id)].join(' ').toLowerCase().includes(search))
  })
}

export function isCategoryControlsView(value: unknown): value is CategoryControlsView {
 const object=(v:unknown):v is Record<string,unknown>=>!!v&&typeof v==='object'&&!Array.isArray(v)
 const counts=(v:Record<string,unknown>,keys:string[])=>keys.every(key=>v[key]===undefined||Number.isSafeInteger(v[key])&&(v[key] as number)>=0)
 if(!object(value)||!isScopedControlRules(value.rules)||!Array.isArray(value.rules)||!value.rules.every(row=>typeof row.rule.disabled==='boolean'&&Number.isFinite(row.rule.hitCount)&&row.rule.hitCount>=0)||!counts(value,['inventory_rules','rules_omitted','scopes_omitted'])||value.missing_inventories!==undefined&&(!Array.isArray(value.missing_inventories)||!value.missing_inventories.every(item=>typeof item==='string')))return false
 for(const [key,listKey] of [['app_capabilities','apps'],['custom_definitions','categories']] as const){
  const view=value[key];if(view===undefined)continue
  if(!object(view)||!counts(view,['omitted','invalid'])||!Array.isArray(view[listKey]))return false
  const ids=new Set<string>()
  for(const row of view[listKey]){
   if(!object(row)||typeof row.id!=='string'||!row.id.trim()||ids.has(row.id))return false
   ids.add(row.id)
   if(key==='app_capabilities'?!['acl','time_usage'].every(field=>row[field]===undefined||typeof row[field]==='boolean'):(row.name!==undefined&&typeof row.name!=='string'||!counts(row,['element_count'])))return false
  }
 }
 return true
}
