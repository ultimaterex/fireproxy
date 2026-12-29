import { isRuleConfigView, ruleConfigConfirmed } from '@/lib/rule-config-read'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { ruleScheduleLabel } from '@/lib/rule-metadata'
import { initialQueueRuleDraft, queueRuleDraftChanges, type QueueRuleConfigView, type QueueRuleDraft } from '@/lib/queue-rule-config'
export function QueueRuleEditor({ id, anon, timeZone }: { id: string; anon: Anon | null; timeZone?: string }) {
 const [viewValue, setView] = useState<QueueRuleConfigView | null>(null)
 const view = isRuleConfigView(viewValue,id) ? viewValue : null
 const [draft, setDraft] = useState<QueueRuleDraft>({ priority: '', rate: '', discipline: '' })
 const [loading, setLoading] = useState(true)
 const [saving, setSaving] = useState(false)
 const [review, setReview] = useState(false)
 const [message, setMessage] = useState('')
 const [needsReload, setNeedsReload] = useState(false)
 const [revision, setRevision] = useState(0)
 const reviewFocus = useInlineReviewFocus(review)
 const heading = useRecordHeadingFocus(id)
 const applying = useRef(false)
 const anonymous = !!anon
 const path = `/v1/fw-app/queue/rules/${encodeURIComponent(id)}/config`
 useEffect(() => {
  const controller = new AbortController()
  if (anonymous) return () => controller.abort()
  void (async () => {
   setLoading(true); setMessage('')
   try {
    const response = await api(path, { signal: controller.signal })
    if (!response.ok) throw new Error('unavailable')
    const next: unknown = await response.json()
    if (!isRuleConfigView(next,id)) throw new Error('invalid observations')
    if (!controller.signal.aborted) { setView(next); setDraft(initialQueueRuleDraft(next)); setReview(false); setNeedsReload(false) }
   } catch { if (!controller.signal.aborted) { setMessage('Queue rule configuration could not be loaded.'); setNeedsReload(true) } }
   finally { if (!controller.signal.aborted) setLoading(false) }
  })()
  return () => controller.abort()
 }, [anonymous, path, revision, id])
 const changes = view ? queueRuleDraftChanges(view, draft) : null
 const cancel = () => { if (view) setDraft(initialQueueRuleDraft(view)); setReview(false); setMessage('') }
 const apply = async () => {
  if (!view || !changes?.changed || !changes.valid || applying.current || loading || needsReload || !view.writable || anonymous || !review) return
  applying.current = true; setSaving(true); setMessage('')
  try {
   const response = await api(path, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
   if (!response.ok) {
    if (response.status !== 400) setNeedsReload(true)
    setMessage(response.status === 409 ? 'Rule changed or is no longer editable. Reload before applying; draft retained.' : response.status === 400 ? 'Check the priority, discipline, cap and schedule; draft retained.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
    return
   }
   const result = await response.json() as { view: QueueRuleConfigView }
   if (!isRuleConfigView(result.view,id) || !ruleConfigConfirmed(view,result.view,changes.patch)) throw new Error('unconfirmed rule')
   setView(result.view); setDraft(initialQueueRuleDraft(result.view)); setReview(false); setMessage('Stored queue rule configuration verified by readback.')
  } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
  finally { applying.current = false; setSaving(false) }
 }
 if (anonymous) return <p className="text-sm text-muted-foreground">Queue rule editing is unavailable in anonymity mode.</p>
 return <div {...reviewFocus} className="space-y-3">
  <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Edit queue rule</h1><Button size="sm" variant="secondary" title="Reload discards the current draft" disabled={loading || saving} onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
  <p className="text-xs text-muted-foreground">Priority, positive rate cap, discipline and recurring schedule for this existing rule. Matching, scope, shaping direction, expiry and pause state are retained. Stored readback does not verify shaping or effective throughput.</p>
  {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
  {loading && !view ? <ContentSkeleton label="Loading queue rule" rows={3} /> : view ? <>
   <dl className="grid min-w-0 gap-2 rounded-md border px-4 py-3 text-sm sm:grid-cols-2">{[['Rule', view.rule.id], ['Matching', view.rule.target || 'Unknown'], ['Scope', view.rule.scopeLabel || 'Unknown'], ['Shaping direction', view.rule.trafficDirection || 'Unknown'], ['Schedule', ruleScheduleLabel({ ...view.rule, scheduleTimezone: view.rule.scheduleTimezone || timeZone })], ['Stored pause state', view.rule.disabled ? 'Paused' : 'Not paused']].map(([label, value]) => <div key={label} className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{value}</dd></div>)}</dl>
   {!view.writable ? <p role="status" className="text-sm text-muted-foreground">This rule is not editable here. Only ordinary user QoS rules with an explicit upload/download direction are supported; automatic, device-protection and network-emulation rules remain read-only.</p> : null}
   <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
    {review && changes ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review queue rule changes</h2>{draft.scheduleMode && draft.scheduleMode !== 'keep' ? <p className="text-xs text-muted-foreground">Schedule uses the router timezone ({timeZone || view.rule.scheduleTimezone || 'unavailable'}), including daylight saving. This can change current application; expiry and pause remain unchanged. Stored settings do not prove schedule execution.</p> : null}<dl className="divide-y">{changes.rows.map(row => <div key={row.label} className="grid gap-1 py-2 sm:grid-cols-[12rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{row.label}</dt><dd className="[overflow-wrap:anywhere]">{row.before} → {row.after}</dd></div>)}</dl></div> : <fieldset disabled={loading || saving || !view.writable} className="grid min-w-0 gap-3 px-4 py-3 sm:grid-cols-2">
     <label className="space-y-1 text-sm"><span>Configured priority</span><select aria-label="Rule priority" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.priority} onChange={event => setDraft(current => ({ ...current, priority: event.target.value }))}><option value="" disabled>Unknown</option>{draft.priority && !['2', '4', '6'].includes(draft.priority) ? <option value={draft.priority} disabled>Reported code {draft.priority}</option> : null}<option value="2">High (2)</option><option value="4">Regular (4)</option><option value="6">Low (6)</option></select></label>
     <label className="space-y-1 text-sm"><span>Queue discipline</span><select aria-label="Rule queue discipline" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.discipline} onChange={event => setDraft(current => ({ ...current, discipline: event.target.value }))}><option value="" disabled>Unknown</option>{draft.discipline && !['fq_codel', 'cake'].includes(draft.discipline) ? <option value={draft.discipline} disabled>Reported: {draft.discipline}</option> : null}<option value="fq_codel">FQ-CoDel</option><option value="cake">CAKE</option></select></label>
     <label className="space-y-1 text-sm"><span>Configured cap (Mbps)</span><Input aria-label="Rule cap Mbps" type="number" step="any" min="0" max="10240" placeholder="Unknown" value={draft.rate} onChange={event => setDraft(current => ({ ...current, rate: event.target.value }))} /></label><p className="text-xs text-muted-foreground">Changed caps must be greater than zero and at most 10240 Mbps. Removing a cap is unavailable here. Missing values stay unspecified.</p>
     <label className="min-w-0 space-y-1 text-sm sm:col-span-2"><span>Recurring schedule</span><select aria-label="Queue schedule change" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.scheduleMode || 'keep'} onChange={event => setDraft(current => ({ ...current, scheduleMode: event.target.value }))}><option value="keep">Keep reported schedule</option><option value="set">Set daily / weekly schedule</option><option value="remove">Remove recurring schedule</option></select></label>
     {draft.scheduleMode === 'set' ? <><label className="min-w-0 space-y-1 text-sm"><span>Start expression</span><Input aria-label="Queue schedule expression" maxLength={80} placeholder="0 9 * * 1-5" value={draft.cron || ''} onChange={event => setDraft(current => ({ ...current, cron: event.target.value }))} /></label><label className="min-w-0 space-y-1 text-sm"><span>Duration per start (seconds)</span><Input aria-label="Queue schedule duration seconds" type="number" min="60" max="604800" step="1" value={draft.duration || ''} onChange={event => setDraft(current => ({ ...current, duration: event.target.value }))} /></label><p className="text-xs text-muted-foreground sm:col-span-2">Five fields: minute (0–59), hour (0–23), * *, weekday (* for daily, 0–6 for Sunday–Saturday; lists/ranges allowed). Example: 0 9 * * 1-5 starts at 09:00 weekdays. Duration 60–604800 seconds. Router timezone: {timeZone || view.rule.scheduleTimezone || 'unavailable'}; timezone changes and daylight saving affect starts.</p></> : null}
     {draft.scheduleMode && draft.scheduleMode !== 'keep' ? <p className="text-xs text-muted-foreground sm:col-span-2">Changing recurrence can immediately change when the rule is applied. Existing expiry and pause are retained. Removing recurrence does not remove expiry, resume a paused rule or prove continuous shaping. Readback verifies stored settings only.</p> : null}
    </fieldset>}
    {changes?.changed && !changes.valid ? <p className="px-4 py-2 text-xs text-destructive">Check changed priority, discipline, cap and daily/weekly schedule values.</p> : null}
    <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || loading || needsReload || !view.writable || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply queue rule changes'}</Button></> : <Button size="sm" disabled={saving || loading || needsReload || !view.writable || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
   </CardContent></Card>
  </> : <p className="text-sm text-muted-foreground">Queue rule editing is unavailable from this source.</p>}
 </div>
}
