import type { FwAppRule } from './types'
import type { ProtectionScopeKind } from './protection-scopes'

export type RegionScope = { kind: ProtectionScopeKind; id: string; label: string; tag_type?: string }
export type RegionRule = { rule: FwAppRule; scope_known: boolean; selector_known?: boolean; scopes: RegionScope[] }
export type RegionsView = { countries: string[]; vocabulary_available: boolean; rules: RegionRule[]; scopes: RegionScope[]; revision: string; writable: boolean; rules_omitted?: number; scopes_omitted?: number; missing_inventories?: string[] }
export type RegionDraft = { country: string; scope: string; direction: string }
export const regionScopeKey = (scope: RegionScope) => `${scope.kind}/${scope.id}`
export function regionDraftChanges(view: RegionsView, draft: RegionDraft) {
  const scope = view.scopes.find(scope => regionScopeKey(scope) === draft.scope)
  const duplicate = view.rules.some(row => row.rule.action === 'block' && row.rule.target === draft.country && (!(row.selector_known ?? row.scope_known) || row.scopes.length === 1 && row.scopes[0]!.kind === scope?.kind && row.scopes[0]!.id === scope?.id))
  return { scope, duplicate, valid: view.writable && view.vocabulary_available && view.countries.includes(draft.country) && !!scope && !duplicate && ['inbound', 'outbound', 'bidirection'].includes(draft.direction), patch: { country: draft.country, kind: scope?.kind, id: scope?.id, direction: draft.direction, revision: view.revision } }
}
export const regionDirectionLabel = (direction?: string) => ({ inbound: 'Inbound only', outbound: 'Outbound only', bidirection: 'Both directions' }[direction || ''] || 'Direction not reported')
