import { expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { AppBlockCreate } from '@/tabs/AppBlockCreate'
import { appBlockDraftChanges, appBlockScopeKey, type AppBlockCreationView } from './app-block-create'
const group = { kind: 'tag' as const, id: '7', label: 'Lab', tag_type: 'group' }
const view: AppBlockCreationView = { apps: ['video'], scopes: [group], revision: 'a'.repeat(64), writable: true, capability_available: true, match_unknown: false }
const draft = { app: 'video', scope: appBlockScopeKey(group), direction: 'outbound' }
it('creates an exact reported app and typed scope patch', () => {
 expect(appBlockDraftChanges(view, draft)).toMatchObject({ valid: true, patch: { app: 'video', kind: 'tag', id: '7', direction: 'outbound', revision: view.revision } })
 expect(appBlockDraftChanges(view, { ...draft, direction: 'bidirection' }).valid).toBe(true)
 expect(appBlockScopeKey({ ...group, tag_type: 'user' })).not.toBe(draft.scope)
})
it('refuses unsupported apps, directions, unavailable or ambiguous identities', () => {
 for (const next of [{ ...draft, app: 'invented' }, { ...draft, app: 'internet' }, { ...draft, direction: 'inbound' }, { ...draft, scope: 'tag/7' }]) expect(appBlockDraftChanges(view, next).valid).toBe(false)
 for (const next of [{ ...view, writable: false }, { ...view, capability_available: false }, { ...view, match_unknown: true }, { ...view, scopes_omitted: 1 }, { ...view, revision: '' }, { ...view, scopes: [] }, { ...view, scopes: [group, { ...group, tag_type: 'user' }] }]) expect(appBlockDraftChanges(next, draft).valid).toBe(false)
})
it('renders no editor or private app identities under anonymity', () => {
 const html = renderToStaticMarkup(<AppBlockCreate anon={createAnon('synthetic')} onCancel={() => {}} onRule={() => {}} />)
 expect(html).toContain('unavailable in anonymity mode')
 expect(html).not.toContain('App to block')
 expect(html).not.toContain('Review app block')
})
