import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { DoHResolverEditor, ResolverReview, resolverDraftChanges, isDoHResolverView } from './DoHResolverEditor'

describe('resolver draft scope', () => {
  it('validates unique typed candidates, revision and preserved count before using observations', () => {
    const row = { id: 'synthetic-resolver', selected: false }
    const valid = { candidates: [row], preserved_selected: 0, revision: 'synthetic-revision', writable: true }
    expect(isDoHResolverView(valid)).toBe(true)
    expect(isDoHResolverView({ ...valid, candidates: [], writable: false })).toBe(true)
    for (const value of [null, {}, { ...valid, candidates: null }, { ...valid, candidates: [row, row] }, { ...valid, candidates: [{ ...row, selected: 'false' }] }, { ...valid, candidates: [null] }, { ...valid, preserved_selected: -1 }, { ...valid, preserved_selected: 0.5 }, { ...valid, revision: '' }, { ...valid, writable: 'true' }]) expect(isDoHResolverView(value)).toBe(false)
  })
  it('derives only candidate additions/removals and reports preserved entries', () => {
    const changes = resolverDraftChanges({ candidates: [{ id: 'cloudflare', selected: true }, { id: 'google', selected: false }], preserved_selected: 1, revision: 'a'.repeat(64), writable: true }, new Set(['google', 'not-a-candidate']))
    expect(changes).toEqual({ add: ['google'], remove: ['cloudflare'] })
    const html = renderToStaticMarkup(<ResolverReview changes={changes} preserved={1} />)
    expect(html).toContain('global resolver changes')
    expect(html).toContain('1 other selected entries retained')
  })
  it('never renders editor or raw candidates in anonymity mode', () => {
    const html = renderToStaticMarkup(<DoHResolverEditor anon={createAnon('synthetic-resolver-test')} />)
    expect(html).toContain('unavailable in anonymity mode')
    expect(html).not.toContain('Apply selection')
  })
})
