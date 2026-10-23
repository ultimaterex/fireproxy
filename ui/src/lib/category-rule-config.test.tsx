import { expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { initialCategoryRuleDraft, categoryRuleDraftChanges, type CategoryRuleConfigView } from './category-rule-config'
import { CategoryRuleEditor } from '@/tabs/CategoryRuleEditor'
const view: CategoryRuleConfigView = { rule: { id: '42', section: 'other', action: 'block', type: 'category', target: 'porn', disabled: true, hitCount: 0, notes: 'original', cronTime: '*/15 * * * *', durationSeconds: 120 }, revision: 'a'.repeat(64), writable: true }
it('preserves arbitrary schedules by default and sends only changed notes', () => {
 const draft = initialCategoryRuleDraft(view)
 expect(categoryRuleDraftChanges(view, draft)).toMatchObject({ changed: false, valid: true })
 expect(categoryRuleDraftChanges(view, { ...draft, notes: 'reviewed' }).patch).toEqual({ revision: view.revision, notes: 'reviewed' })
 expect(categoryRuleDraftChanges(view, { ...draft, notes: 'é'.repeat(101) }).valid).toBe(false)
})
it('validates weekly schedules and allows explicit removal', () => {
 const draft = initialCategoryRuleDraft(view)
 expect(categoryRuleDraftChanges(view, { ...draft, scheduleMode: 'set', cron: '0 9 * * 1-5', duration: '3600' })).toMatchObject({ valid: true, patch: { schedule: { cron_time: '0 9 * * 1-5', duration_seconds: 3600 } } })
 expect(categoryRuleDraftChanges(view, { ...draft, scheduleMode: 'set', cron: '*/5 * * * *', duration: '3600' }).valid).toBe(false)
 expect(categoryRuleDraftChanges(view, { ...draft, scheduleMode: 'remove' }).patch.schedule).toEqual({ cron_time: '', duration_seconds: 0 })
})
it('hides details and forms under anonymity', () => {
 const html = renderToStaticMarkup(<CategoryRuleEditor id="42" anon={createAnon('category-synthetic')} />)
 expect(html).toContain('unavailable in anonymity mode')
 expect(html).not.toContain('Category rule notes')
 expect(html).not.toContain('42')
})
