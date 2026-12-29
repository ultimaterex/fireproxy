import type { RegionRule, RegionScope } from './regions'
import { regionScopeKey } from './regions'
import { normalizeQueueTarget } from './queue-create'
export type DNSCreationView = { rules: RegionRule[]; scopes: RegionScope[]; revision: string; writable: boolean; rules_omitted?: number; scopes_omitted?: number; missing_inventories?: string[] }
export type DNSCreationDraft = { action?: string; domain: string; answer: string; notes: string; scope: string }
export function dnsCreationChanges(view: DNSCreationView, draft: DNSCreationDraft) {
 const domain = normalizeQueueTarget('dns',draft.domain), answer = draft.answer.includes('/') ? null : normalizeQueueTarget('ip',draft.answer), scope = view.scopes.find(item=>regionScopeKey(item)===draft.scope)
 const duplicate = !!domain && view.rules.some(row=>row.rule.target.trim().toLowerCase().replace(/^\*\./,'')===domain&&(!(row.selector_known ?? row.scope_known)||row.scopes.length===1&&row.scopes[0]!.kind===scope?.kind&&row.scopes[0]!.id===scope?.id))
 const action = draft.action || 'address'
 const valid = ['address','resolve'].includes(action) && view.writable && !!domain && !!answer && !!scope && !duplicate && new TextEncoder().encode(draft.notes).length<=200 && !draft.notes.includes('\0') && !draft.notes.includes('\r')
 return { valid, duplicate, scope, domain, answer, patch: { ...(action === 'resolve' ? {action:'resolve'} : {}), revision:view.revision,domain,answer,notes:draft.notes,kind:scope?.kind,id:scope?.id } }
}
