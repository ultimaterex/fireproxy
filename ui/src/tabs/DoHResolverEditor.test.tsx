import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { DoHResolverEditor, ResolverReview, resolverDraftChanges } from './DoHResolverEditor'

describe('resolver draft scope', () => {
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
