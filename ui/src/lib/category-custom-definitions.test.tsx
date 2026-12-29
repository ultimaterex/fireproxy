import { expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { CategoryCustomDefinitions } from '@/components/CategoryCustomDefinitions'
import { categoryRules, configuredCategoryLabel, type CategoryControlsView } from './category-controls'
it('distinguishes missing definitions, known empty lists and unknown element counts', () => {
 expect(renderToStaticMarkup(<CategoryCustomDefinitions onSelect={() => {}} />)).toContain('unavailable in this response')
 expect(renderToStaticMarkup(<CategoryCustomDefinitions view={{ categories: [] }} onSelect={() => {}} />)).toContain('No custom category definitions in this response')
 const html = renderToStaticMarkup(<CategoryCustomDefinitions view={{ categories: [{ id: 'cc_1', name: 'Synthetic', element_count: 0 }, { id: 'cc_2' }] }} onSelect={() => {}} />)
 expect(html).toContain('0 stored elements'); expect(html).toContain('Element count not reported')
})
it('hides all definition identities under anonymity', () => {
 const html = renderToStaticMarkup(<CategoryCustomDefinitions anonymous view={{ categories: [{ id: 'private-id', name: 'Private name', element_count: 1 }] }} onSelect={() => {}} />)
 expect(html).not.toContain('private-id');expect(html).not.toContain('Private name');expect(html).not.toContain('stored elements')
})
it('resolves a custom name only for exact reported identity and searches it', () => {
 const view: CategoryControlsView = { custom_definitions: { categories: [{ id: 'cc_1', name: 'Synthetic list' }] }, rules: [{ rule: { id: '42', section: 'block', action: 'block', type: 'category', target: 'cc_1', hitCount: 0, disabled: true }, scopes: [], scope_known: false }] }
 expect(configuredCategoryLabel(view,'cc_1')).toBe('Synthetic list');expect(configuredCategoryLabel(view,'cc_10')).toBe('cc_10');expect(categoryRules(view,'synthetic','','','')).toHaveLength(1)
})
