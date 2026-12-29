import { isDNSCreationView, isQueueCreationView, isRegionsView, isAppBlockCreationView } from './creation-inventory'
import { isDNSRecord } from './dns-records'
import { normalizeQueueTarget } from './queue-create'
import type { RegionRule } from './regions'
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
function scoped(v: unknown): v is RegionRule {
 return object(v) && isDNSCreationView({rules:[v],scopes:[],revision:'validation',writable:false}) && object(v.rule) && /^[0-9]{1,20}$/.test(String(v.rule.id)) && v.rule.disabled === false && v.rule.readOnly !== true && v.scope_known === true
}
function matches(row: RegionRule, patch: Record<string, unknown>, action: string, type: string, target: unknown, direction: unknown): boolean {
 const r = row.rule
 return row.scopes.length === 1 && row.scopes[0]!.kind === patch.kind && row.scopes[0]!.id === patch.id && r.action === action && r.type === type && r.target === target && r.direction === direction && !r.cronTime && r.durationSeconds == null && r.expireSeconds == null
}
export function creationConfirmed(kind: 'dns'|'queue'|'region'|'app', result: unknown, patch: Record<string, unknown>, previousIDs: string[] = []): boolean {
 if (!object(result)) return false
 if (kind === 'dns') {
  if (!isDNSCreationView(result.view) || !isDNSRecord(result.record) || !/^[0-9]{1,20}$/.test(result.record.id) || previousIDs.includes(result.record.id)) return false
  const r = result.record, row = result.view.rules.find(row=>row.rule.id === r.id)
  return !!row && scoped(row) && matches(row,patch,String(patch.action ?? 'address'),'dns',patch.domain,'outbound') && r.action === (patch.action ?? 'address') && r.type === 'dns' && r.domain === patch.domain && typeof r.answer === 'string' && normalizeQueueTarget('ip',r.answer) === patch.answer && (r.notes ?? '') === patch.notes && r.scope_known === true && (patch.kind === 'system' ? r.scopes.length === 0 || r.scopes.length === 1 && r.scopes[0]!.kind === 'system' && r.scopes[0]!.id === patch.id : r.scopes.length === 1 && r.scopes[0]!.kind === patch.kind && r.scopes[0]!.id === patch.id)
 }
 if (!scoped(result.rule) || previousIDs.includes(result.rule.rule.id)) return false
 const row = result.rule, r = row.rule
 if (kind === 'app') return isAppBlockCreationView(result.view) && matches(row,patch,'block','category',`TLX-fw-${patch.app}`,patch.direction)
 if (kind === 'region') return isRegionsView(result.view) && result.view.rules.some(item=>item.rule.id===r.id) && matches(row,patch,'block','country',patch.country,patch.direction)
 return isQueueCreationView(result.view,patch.type === 'country') && result.view.rules.some(item=>item.rule.id===r.id) && matches(row,patch,'qos',String(patch.type),patch.target,'bidirection') && r.trafficDirection === patch.traffic_direction && r.priority === patch.priority && r.rateLimitMbps === patch.rate_limit_mbps && r.qdisc === patch.discipline
}
