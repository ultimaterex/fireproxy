import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { UsageFeatureEditor } from '@/tabs/UsageFeatureEditor'
import { isUsagePlanView, usagePlanConfirmed, initialUsagePlanDraft, usagePlanChanges, type PlanDraftScope, type UsagePlanDraft, type UsagePlanView } from '@/lib/usage-plan'

export function UsagePlanEditor({ anon }: { anon: Anon | null }) {
  const heading = useRecordHeadingFocus('usage-plan')
  const [view, setView] = useState<UsagePlanView | null>(null)
  const [draft, setDraft] = useState<UsagePlanDraft>({ total: '', day: '', wans: [] })
  const [busy, setBusy] = useState(true)
  const [saving, setSaving] = useState(false)
  const [review, setReview] = useState(false)
  const [newWAN,setNewWAN]=useState('')
  const [needsReload, setNeedsReload] = useState(false)
  const [message, setMessage] = useState('')
  const [revision, setRevision] = useState(0)
  const reviewFocus = useInlineReviewFocus(review)
  const applying = useRef(false)
  const anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      setBusy(true); setMessage('')
      try {
        const response = await api('/v1/fw-app/usage/plan', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isUsagePlanView(next)) throw new Error('invalid observations')
        if (!controller.signal.aborted) { setView(next); setDraft(initialUsagePlanDraft(next)); setNewWAN(''); setReview(false); setNeedsReload(false) }
      } catch { if (!controller.signal.aborted) { setMessage('Billing plan could not be loaded.'); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  const changes = view ? usagePlanChanges(view, draft) : null
  const update = (id: string | null, key: keyof PlanDraftScope, value: string) => { setDraft(current => id == null ? { ...current, [key]: value } : { ...current, wans: current.wans.map(wan => wan.id === id ? { ...wan, [key]: value } : wan) }); setMessage('') }
  const cancel = () => { if (view) setDraft(initialUsagePlanDraft(view)); setReview(false); setMessage('') }
  const apply = async () => {
    if (!view || !changes?.changed || !changes.valid || busy || saving || applying.current || needsReload || !view.writable || anonymous || !review) return
    applying.current = true; setSaving(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/usage/plan', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
      if (!response.ok) {
        if (response.status !== 400) setNeedsReload(true)
        setMessage(response.status === 409 ? 'Billing plan changed. Reload before applying; draft retained.' : response.status === 400 ? 'The plan cannot be applied. Reload and check supported fields, positive integer bytes and reset days 1–31.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
        return
      }
      const result = await response.json() as { view: UsagePlanView }
      if (!isUsagePlanView(result.view) || !usagePlanConfirmed(view,result.view,changes.patch)) throw new Error('unconfirmed plan')
      setView(result.view); setDraft(initialUsagePlanDraft(result.view)); setReview(false)
      setMessage('Stored billing plan verified by readback. Billing history rebuild may still be running.')
    } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
    finally { applying.current = false; setSaving(false) }
  }
  if (anonymous) return <p className="text-sm text-muted-foreground">Billing plan editing is unavailable in anonymity mode.</p>
  const scopeFields = (name: string, values: PlanDraftScope, id: string | null, allowInheritance=true) => <div className="grid min-w-0 gap-3 sm:grid-cols-2"><h2 className="min-w-0 text-sm font-medium [overflow-wrap:anywhere] sm:col-span-2">{name}</h2><label className="space-y-1 text-sm"><span>Plan limit (bytes)</span><Input aria-label={`${name} limit bytes`} type="text" inputMode="numeric" placeholder="Unspecified" disabled={!!values.inheritTotal} value={values.total} onChange={event => update(id, 'total', event.target.value)} /></label><label className="space-y-1 text-sm"><span>Billing reset day</span><Input aria-label={`${name} reset day`} type="number" min={1} max={31} step={1} placeholder="Unspecified" disabled={!!values.inheritDay} value={values.day} onChange={event => update(id, 'day', event.target.value)} /></label>{id!=null&&allowInheritance?<><label className="flex items-start gap-2 text-sm"><input type="checkbox" aria-label={`${name} use global limit`} checked={!!values.inheritTotal} onChange={event=>setDraft(current=>({...current,wans:current.wans.map(wan=>wan.id===id?{...wan,inheritTotal:event.target.checked}:wan)}))}/><span>Use global plan limit</span></label><label className="flex items-start gap-2 text-sm"><input type="checkbox" aria-label={`${name} use global reset day`} checked={!!values.inheritDay} onChange={event=>setDraft(current=>({...current,wans:current.wans.map(wan=>wan.id===id?{...wan,inheritDay:event.target.checked}:wan)}))}/><span>Use global reset day</span></label></>:null}</div>
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Edit WAN billing plan</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload discards the current draft" onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
    <p className="text-xs text-muted-foreground">Global defaults and WAN overrides. Limits use exact bytes: 1 GB = 1,000,000,000 bytes. Reset days use the box timezone. Unspecified settings and unrelated WAN fields are retained; The global plan feature is unchanged. Existing WAN alarm settings are retained unless explicitly edited. Newly added WAN entries keep alarms off. Use global removes only that WAN’s selected limit or reset-day override; other WAN settings are retained.</p>
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {view ? <p className="text-xs text-muted-foreground">Reported plan feature: {view.feature_enabled == null ? 'Unknown' : view.feature_enabled ? 'On' : 'Off'} · separate from configured limits</p> : null}
    {view?.blocked_reason ? <p role="status" className="text-sm text-muted-foreground">Editing unavailable: {view.blocked_reason}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading stored billing plan" rows={3} /> : view ? <Card {...reviewFocus} className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && changes ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review billing plan changes</h2>{changes.patch.wans?.some(wan=>wan.alarm_enabled!=null)?<p className="text-xs text-muted-foreground">Changing quota alarm checks updates this WAN’s stored flag. Enabling may generate an alarm at a later check when recorded usage reaches the router’s threshold; deduplication can suppress repeats. Disabling does not remove existing alarms. Checks also require the data-plan and data-plan-alarm features plus router mode; this edit does not enable those prerequisites.</p>:null}<dl className="divide-y">{changes.rows.map(row => <div key={row.label} className="grid gap-1 py-2 sm:grid-cols-[12rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.before} → {row.after}</dd></div>)}</dl><p className="text-xs text-muted-foreground">Applying rebuilds stored billing history, even when only a limit changes. History can be temporarily unavailable during rebuilding. Readback verifies stored configuration only; it does not confirm rebuilding has finished.</p></div> : <fieldset disabled={busy || saving || !view.writable} className="space-y-4 divide-y px-4 py-3">{scopeFields('Global', draft, null)}{draft.wans.map(wan => <div key={wan.id} className="space-y-2 pt-4">{scopeFields(wan.id, wan, wan.id,!wan.create)}{!wan.create?<label className="block space-y-1 text-sm"><span>Quota alarm checks</span><select aria-label={`${wan.id} quota alarm checks`} className="block w-full rounded-md border bg-background px-2 py-1.5" value={wan.alarm||''} onChange={event=>setDraft(current=>({...current,wans:current.wans.map(item=>item.id===wan.id?{...item,alarm:event.target.value}:item)}))}><option value="" disabled>Unspecified</option><option value="off">Off</option><option value="on" disabled={!view.wan_inventory_available||!view.reported_wans?.some(item=>item.id===wan.id)}>On</option></select><span className="block text-xs text-muted-foreground">Stored WAN flag only; global alarm features and router mode determine whether checks run.</span></label>:null}{wan.create?<><p className="text-xs text-muted-foreground">New entry · limit and reset day required · alarm activation off.</p><Button type="button" aria-label={`Discard new WAN ${wan.id}`} size="sm" variant="ghost" onClick={()=>setDraft(current=>({...current,wans:current.wans.filter(item=>item.id!==wan.id)}))}>Discard new WAN entry</Button></>:null}</div>)}
      <div className="space-y-2 pt-4"><label className="block space-y-1 text-sm"><span>Add reported WAN</span><select aria-label="New billing WAN" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5" disabled={!view.wan_inventory_available||draft.wans.length>=64} value={newWAN} onChange={event=>setNewWAN(event.target.value)}><option value="">Choose a WAN without a stored plan entry</option>{view.reported_wans?.filter(wan=>!draft.wans.some(item=>item.id===wan.id)).map(wan=><option key={wan.id} value={wan.id}>{wan.name} · {wan.id}</option>)}</select></label><Button size="sm" variant="secondary" disabled={!view.wan_inventory_available||!newWAN||draft.wans.length>=64||draft.wans.some(wan=>wan.id===newWAN)} onClick={()=>{if(!view.reported_wans?.some(wan=>wan.id===newWAN))return;setDraft(current=>({...current,wans:[...current.wans,{id:newWAN,total:'',day:'',create:true}]}));setNewWAN('')}}>Add WAN to draft</Button>{!view.wan_inventory_available?<p className="text-xs text-muted-foreground">Reported WAN inventory is unavailable; existing entries can still be edited.</p>:null}</div></fieldset>}
      {changes?.changed && !changes.valid ? <p className="px-4 py-2 text-xs text-destructive">Use positive integer bytes up to 9,007,199,254,740,991 and reset days from 1 to 31. New entries and enabling quota checks require a reported WAN identity and a valid limit/reset day. Use the explicit global-setting controls to remove WAN overrides; global settings cannot be cleared here.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply billing plan'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">Billing plan is unavailable from this source.</p>}
    {view?<UsageFeatureEditor anon={anon} planRevision={view.revision} onChanged={enabled=>setView(current=>current?{...current,feature_enabled:enabled}:current)}/>:null}
  </div>
}
