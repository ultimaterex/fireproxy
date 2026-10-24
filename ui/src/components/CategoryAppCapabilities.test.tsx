import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { NavigationViewStateContext } from '@/lib/navigation-view-state'
import { categoryAppFlag, matchingCategoryApps, type CategoryAppCapabilities as Capabilities } from '@/lib/category-app-capabilities'
import { CategoryAppCapabilities } from './CategoryAppCapabilities'

describe('reported app capability metadata', () => {
  const view: Capabilities = { apps: [{ id: 'synthetic-video', acl: true, time_usage: false }, { id: 'synthetic-game', time_usage: true }] }
  it('keeps explicit flags, unknown values and policy availability separate', () => {
    expect(categoryAppFlag(true)).toBe('True')
    expect(categoryAppFlag(false)).toBe('False')
    expect(categoryAppFlag()).toBe('Not reported')
    const html = renderToStaticMarkup(<CategoryAppCapabilities view={view} />)
    expect(html).toContain('ACL capability flag')
    expect(html).toContain('Time-usage flag')
    expect(html).toContain('Not reported')
    expect(html).toContain('not configured protection or effective enforcement')
    expect(html).toContain('not a native-category catalog')
    expect(html).not.toContain('Create')
  })
  it('distinguishes unknown and known-empty metadata and withholds anonymous identities', () => {
    expect(renderToStaticMarkup(<CategoryAppCapabilities />)).toContain('metadata is unavailable')
    expect(renderToStaticMarkup(<CategoryAppCapabilities view={{ apps: [] }} />)).toContain('No app capability entries')
    const hidden = renderToStaticMarkup(<CategoryAppCapabilities view={view} anonymous />)
    expect(hidden).not.toContain('synthetic-video')
    expect(hidden).not.toContain('synthetic-game')
    expect(hidden).toContain('hidden in anonymity mode')
  })
  it('searches IDs literally and restores the reported-list page without inventing support', () => {
    expect(matchingCategoryApps(view, 'VIDEO').map(app => app.id)).toEqual(['synthetic-video'])
    expect(matchingCategoryApps(view, '.*')).toHaveLength(0)
    const many = { apps: Array.from({ length: 61 }, (_, index) => ({ id: `app-${index}` })), omitted: 7, invalid: 2 }
    const html = renderToStaticMarkup(<NavigationViewStateContext.Provider value={new Map<string, unknown>([['categories.apps.page', 2]])}><CategoryAppCapabilities view={many} /></NavigationViewStateContext.Provider>)
    expect(html).toContain('Page 3 of 3')
    expect(html).toContain('app-50')
    expect(html).not.toContain('>app-49<')
    expect(html).toContain('7 entries omitted')
    expect(html).toContain('2 invalid entries')
  })
})
