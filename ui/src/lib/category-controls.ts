import type { RegionRule } from './regions'
import type { CategoryAppCapabilities } from './category-app-capabilities'

export type CategoryCustomDefinition = { id: string; name?: string; element_count?: number }
export type CategoryCustomDefinitions = { categories: CategoryCustomDefinition[]; omitted?: number; invalid?: number }
export type CategoryControlsView = { custom_definitions?: CategoryCustomDefinitions; rules: RegionRule[]; app_capabilities?: CategoryAppCapabilities; inventory_rules?: number; rules_omitted?: number; scopes_omitted?: number; missing_inventories?: string[] }
// Display labels for source identifiers. This is not a supported-category picker.
export const categoryLabel = (id: string) => ({ porn: 'Adult content', gamble: 'Gambling', games: 'Gaming', social: 'Social', av: 'Video', shopping: 'Shopping', p2p: 'Peer-to-peer', vpn: 'VPN', doh: 'DNS over HTTPS', lookalike_domain: 'Lookalike domains', nrd: 'NRD category', default_c: 'Active Protect category' }[id] || id)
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
