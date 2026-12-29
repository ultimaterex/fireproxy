import type { RegionRule, RegionScope } from './regions'
import { regionScopeKey } from './regions'
import { isDNSLiteralIP } from './dns-records'
export type QueueCreationView = { match_type?: string; countries?: string[]; country_vocabulary?: boolean; country_match_unknown?: boolean; rules: RegionRule[]; scopes: RegionScope[]; revision: string; writable: boolean; rules_omitted?: number; scopes_omitted?: number; missing_inventories?: string[] }
export type QueueCreationDraft = { type: string; target: string; scope: string; traffic: string; priority: string; rate: string; discipline: string }
export function normalizeQueueTarget(type: string, input: string): string | null {
 const value = input.trim().toLowerCase()
 if (type === 'country') return /^[a-z]{2}$/.test(value) ? value.toUpperCase() : null
 if (type === 'dns') return value.length > 0 && value.length <= 253 && !isDNSLiteralIP(value) && value.split('.').every(label => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label)) ? value : null
 if (type !== 'ip') return null
 const [address, rawPrefix, ...extra] = value.split('/')
 if (extra.length || !address || !isDNSLiteralIP(address)) return null
 const ipv6 = address.includes(':'), bits = ipv6 ? 128 : 32
 const prefix = rawPrefix == null ? bits : Number(rawPrefix)
 if (!Number.isInteger(prefix) || prefix < 0 || prefix > bits || rawPrefix != null && String(prefix) !== rawPrefix) return null
 let number = 0n
 if (ipv6) {
  const canonical = new URL(`http://[${address}]/`).hostname.slice(1, -1)
  const halves = canonical.split('::'), left = halves[0] ? halves[0].split(':') : [], right = halves[1] ? halves[1].split(':') : []
  const words = halves.length === 2 ? [...left, ...Array(8 - left.length - right.length).fill('0'), ...right] : left
  for (const word of words) number = number << 16n | BigInt(parseInt(word, 16))
 } else for (const part of address.split('.')) number = number << 8n | BigInt(part)
 const shift = BigInt(bits - prefix); number = number >> shift << shift
 if (ipv6 && prefix >= 96 && number >> 32n === 65535n) {
  const mapped = Array.from({ length: 4 }, (_, i) => String(Number(number >> BigInt((3 - i) * 8) & 255n))).join('.')
  return rawPrefix == null ? mapped : `${mapped}/${prefix - 96}`
 }
 let canonical: string
 if (ipv6) {
  const words = Array.from({ length: 8 }, (_, i) => (number >> BigInt((7 - i) * 16) & 65535n).toString(16))
  canonical = new URL(`http://[${words.join(':')}]/`).hostname.slice(1, -1)
 } else canonical = Array.from({ length: 4 }, (_, i) => String(Number(number >> BigInt((3 - i) * 8) & 255n))).join('.')
 return rawPrefix == null ? canonical : `${canonical}/${prefix}`
}
export function queueCreationChanges(view: QueueCreationView, draft: QueueCreationDraft) {
 const target = normalizeQueueTarget(draft.type, draft.target), scope = view.scopes.find(item => regionScopeKey(item) === draft.scope), rate = Number(draft.rate)
 const duplicate = view.rules.some(row => row.rule.type === draft.type && normalizeQueueTarget(row.rule.type, row.rule.target) === target && (!row.rule.trafficDirection || row.rule.trafficDirection === draft.traffic) && (!(row.selector_known ?? row.scope_known) || row.scopes.length === 1 && row.scopes[0]!.kind === scope?.kind && row.scopes[0]!.id === scope?.id))
 const supported = draft.type !== 'country' || view.country_vocabulary === true && !view.country_match_unknown && !!target && !!view.countries?.includes(target)
 const valid = view.writable && supported && !!target && !!scope && !duplicate && ['upload', 'download'].includes(draft.traffic) && ['2','4','6'].includes(draft.priority) && !!draft.rate.trim() && Number.isFinite(rate) && rate > 0 && rate <= 10240 && ['fq_codel','cake'].includes(draft.discipline)
 return { valid, duplicate, scope, target, patch: { revision: view.revision, type: draft.type, target, kind: scope?.kind, id: scope?.id, traffic_direction: draft.traffic, priority: Number(draft.priority), rate_limit_mbps: rate, discipline: draft.discipline } }
}
