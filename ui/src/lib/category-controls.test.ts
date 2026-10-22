import { describe, expect, it } from 'vitest'
import { categoryLabel, categoryRules, type CategoryControlsView } from './category-controls'
const view: CategoryControlsView = { rules: [
 { rule: { id: '1', type: 'category', target: 'porn', action: 'block', section: 'block', disabled: true, hitCount: 0, scopeLabel: 'Synthetic LAN' }, scope_known: true, scopes: [{ kind: 'network', id: 'lan-one', label: 'Synthetic LAN' }] },
 { rule: { id: '2', type: 'category', target: 'lookalike_domain', action: 'allow', section: 'allow', disabled: false, hitCount: 0 }, scope_known: false, scopes: [] },
] }
describe('configured category rule filters', () => {
 it('keeps category, pause and exact scope independently selectable', () => {
  expect(categoryRules(view, '', '', '', '')).toHaveLength(2)
  expect(categoryRules(view, '', 'porn', 'paused', 'network/lan-one')[0]?.rule.id).toBe('1')
  expect(categoryRules(view, '', 'porn', 'enabled', 'network/lan-one')).toHaveLength(0)
  expect(categoryRules(view, '', '', '', 'unknown')[0]?.rule.id).toBe('2')
  expect(categoryRules(view, '', '', '', 'network/missing')).toHaveLength(0)
 })
 it('searches reported names and identities without generating category support', () => {
  expect(categoryRules(view, 'lan-one', '', '', '')).toHaveLength(1)
  expect(categoryRules(view, 'lookalike domains', '', '', '')[0]?.rule.id).toBe('2')
  expect(categoryLabel('private_category')).toBe('private_category')
  expect(categoryRules(view, '', 'nrd', '', '')).toHaveLength(0)
 })
})
