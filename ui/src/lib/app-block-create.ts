import type { RegionScope, RegionRule } from './regions'

export type AppBlockCreationView = { apps: string[]; scopes: RegionScope[]; revision: string; writable: boolean; capability_available: boolean; match_unknown: boolean; scopes_omitted?: number; missing_inventories?: string[] }
export type AppBlockDraft = { app: string; scope: string; direction: string }
export type AppBlockCreateResult = { rule?: RegionRule; view: AppBlockCreationView }
export const appBlockScopeKey = (scope: RegionScope) => JSON.stringify([scope.kind, scope.id, scope.tag_type ?? ''])
export function appBlockDraftChanges(view: AppBlockCreationView, draft: AppBlockDraft) {
  const scopes = view.scopes.filter(entry => appBlockScopeKey(entry) === draft.scope)
  const scope = scopes.length === 1 ? scopes[0] : undefined
  const identityUnique = !!scope && view.scopes.filter(entry => entry.kind === scope.kind && entry.id === scope.id).length === 1
  return {
    scope,
    valid: view.writable && view.capability_available && !view.match_unknown && !view.scopes_omitted && /^[a-f0-9]{64}$/.test(view.revision) && view.apps.includes(draft.app) && draft.app !== 'internet' && !!scope && identityUnique && ['outbound', 'bidirection'].includes(draft.direction),
    patch: { app: draft.app, kind: scope?.kind, id: scope?.id, direction: draft.direction, revision: view.revision },
  }
}
