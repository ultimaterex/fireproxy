import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { initialQueueRuleDraft, queueRuleDraftChanges, type QueueRuleConfigView } from './queue-rule-config'
import { QueueRuleEditor } from '@/tabs/QueueRuleEditor'
const view: QueueRuleConfigView = { rule: { id: '42', section: 'other', action: 'qos', type: 'dns', target: 'synthetic.invalid', disabled: true, hitCount: 0, priority: 2, rateLimitMbps: 12.5 }, revision: 'a'.repeat(64), writable: true }
describe('existing queue rule draft', () => {
 it('preserves unknowns and sends only explicitly changed fields', () => {
  const draft = initialQueueRuleDraft(view)
  expect(draft.discipline).toBe('')
  expect(queueRuleDraftChanges(view, draft)).toMatchObject({ changed: false, valid: true })
  expect(queueRuleDraftChanges(view, { ...draft, priority: '6' }).patch).toEqual({ revision: view.revision, priority: 6 })
 })
 it('accepts fractional positive caps, rejecting zero, missing cap removal, and unsupported priority or discipline', () => {
  const draft = initialQueueRuleDraft(view)
  expect(queueRuleDraftChanges(view, { ...draft, rate: '0.25' })).toMatchObject({ valid: true, patch: { rate_limit_mbps: 0.25 } })
  for (const rate of ['', '0', '-1', '10241', 'NaN']) expect(queueRuleDraftChanges(view, { ...draft, rate }).valid).toBe(false)
  expect(queueRuleDraftChanges(view, { ...draft, priority: '3' }).valid).toBe(false)
  expect(queueRuleDraftChanges(view, { ...draft, discipline: 'netem' }).valid).toBe(false)
 })
 it('hides editor and rule details in anonymity mode', () => {
  const html = renderToStaticMarkup(<QueueRuleEditor id="42" anon={createAnon('synthetic-rule-editor')} />)
  expect(html).toContain('unavailable in anonymity mode')
  expect(html).not.toContain('Configured priority')
  expect(html).not.toContain('42')
 })
})

it('validates weekly replacements and preserves arbitrary schedules by default', () => {
 const source = { ...view, rule: { ...view.rule, cronTime: '*/15 * * * *', durationSeconds: 120 } }
 const initial = initialQueueRuleDraft(source)
 expect(queueRuleDraftChanges(source, initial).patch.schedule).toBeUndefined()
 const change = queueRuleDraftChanges(source, { ...initial, scheduleMode: 'set', cron: '0 9 * * 1-5', duration: '3600' })
 expect(change.valid).toBe(true)
 expect(change.patch.schedule).toEqual({ cron_time: '0 9 * * 1-5', duration_seconds: 3600 })
 for (const cron of ['0 25 * * 1-5', '0 9 * * 5-1', '0 9 * * 7', '0 9 * * ', '0 9 31 2 *']) expect(queueRuleDraftChanges(source, { ...initial, scheduleMode: 'set', cron, duration: '3600' }).valid).toBe(false)
 expect(queueRuleDraftChanges(source, { ...initial, scheduleMode: 'remove' }).patch.schedule).toEqual({ cron_time: '', duration_seconds: 0 })
})
