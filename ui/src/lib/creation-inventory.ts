import type { DNSCreationView } from './dns-create'
import type { QueueCreationView } from './queue-create'
import type { RegionsView } from './regions'
import type { AppBlockCreationView } from './app-block-create'
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const strings = (v: unknown): v is string[] => Array.isArray(v) && v.every(item => typeof item === 'string')
const codes = (v: unknown) => strings(v) && v.every(code => /^[A-Z]{2}$/.test(code)) && new Set(v).size === v.length
function base(v: unknown): v is Record<string, unknown> {
 if (!object(v) || typeof v.revision !== 'string' || !v.revision.trim() || typeof v.writable !== 'boolean' || !Array.isArray(v.scopes)) return false
 if (!['rules_omitted','scopes_omitted'].every(key => v[key] === undefined || Number.isSafeInteger(v[key]) && (v[key] as number) >= 0) || v.missing_inventories !== undefined && !strings(v.missing_inventories)) return false
 const ids = new Set<string>()
 return v.scopes.every(scope => {
  if (!object(scope) || !['system','device','tag','network'].includes(String(scope.kind)) || typeof scope.id !== 'string' || typeof scope.label !== 'string' || scope.tag_type !== undefined && typeof scope.tag_type !== 'string') return false
  const key = JSON.stringify([scope.kind,scope.id,scope.tag_type ?? ''])
  if (ids.has(key)) return false
  ids.add(key); return true
 })
}
export function isScopedControlRules(value: unknown): boolean {
 const v={rules:value}
 if (!Array.isArray(v.rules)) return false
 const ids = new Set<string>()
 return v.rules.every(row => {
  if (!object(row) || !object(row.rule) || typeof row.scope_known !== 'boolean' || row.selector_known !== undefined && typeof row.selector_known !== 'boolean' || !Array.isArray(row.scopes)) return false
  const rule = row.rule
  if (!['id','action','type','target'].every(key => typeof rule[key] === 'string')) return false
  if (!(rule.id as string).trim() || ids.has(rule.id as string)) return false
  if (!['section','name','notes','direction','trafficDirection','qdisc','cronTime','scheduleTimezone','purpose','method','scopeLabel'].every(key => rule[key] === undefined || typeof rule[key] === 'string') || !['disabled','readOnly'].every(key => rule[key] === undefined || typeof rule[key] === 'boolean') || !['priority','rateLimitMbps','durationSeconds','expireSeconds','hitCount'].every(key => rule[key] === undefined || typeof rule[key] === 'number' && Number.isFinite(rule[key]))) return false
  if (!row.scopes.every(scope => object(scope) && typeof scope.kind === 'string' && typeof scope.id === 'string' && typeof scope.label === 'string')) return false
  ids.add(rule.id as string); return true
 })
}
export function isDNSCreationView(v: unknown): v is DNSCreationView { return base(v) && isScopedControlRules(v.rules) }
export function isQueueCreationView(v: unknown, country = false): v is QueueCreationView {
 return base(v) && isScopedControlRules(v.rules) && (country ? v.match_type === 'country' : v.match_type === undefined) && (v.countries === undefined || codes(v.countries)) && ['country_vocabulary','country_match_unknown'].every(key => v[key] === undefined || typeof v[key] === 'boolean')
}
export function isRegionsView(v: unknown): v is RegionsView { return base(v) && isScopedControlRules(v.rules) && codes(v.countries) && typeof v.vocabulary_available === 'boolean' }
export function isAppBlockCreationView(v: unknown): v is AppBlockCreationView { return base(v) && strings(v.apps) && new Set(v.apps).size === v.apps.length && typeof v.capability_available === 'boolean' && typeof v.match_unknown === 'boolean' }
