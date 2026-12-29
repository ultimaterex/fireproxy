import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { isAdBlockConfigView, adBlockDraftChanges, type AdBlockConfigView } from '@/lib/adblock-config'

export function AdBlockConfigEditor({ anon }: { anon: Anon | null }) {
 const [view, setView] = useState<AdBlockConfigView | null>(null)
 const [draft, setDraft] = useState('')
 const [busy, setBusy] = useState(true)
 const [saving, setSaving] = useState(false)
 const [review, setReview] = useState(false)
 const [needsReload, setNeedsReload] = useState(false)
 const [message, setMessage] = useState('')
 const [revision, setRevision] = useState(0)
 const reviewFocus = useInlineReviewFocus(review)
 const heading = useRecordHeadingFocus('adblock')
 const applying = useRef(false)
 const anonymous = !!anon
 useEffect(() => {
  const controller = new AbortController()
  if (anonymous) return () => controller.abort()
  void (async () => {
   setBusy(true); setMessage('')
   try {
    const response = await api('/v1/fw-app/protection/adblock/config', { signal: controller.signal })
    if (!response.ok) throw new Error('unavailable')
    const next: unknown = await response.json()
    if (!isAdBlockConfigView(next)) throw new Error('invalid observations')
    if (!controller.signal.aborted) { setView(next); setDraft(next.mode ?? ''); setReview(false); setNeedsReload(false) }
   } catch { if (!controller.signal.aborted) { setNeedsReload(true); setMessage('Ad Block configuration could not be loaded.') } }
   finally { if (!controller.signal.aborted) setBusy(false) }
  })()
  return () => controller.abort()
 }, [anonymous, revision])
 const changes = view ? adBlockDraftChanges(view, draft) : null
 const cancel = () => { if (view) setDraft(view.mode ?? ''); setReview(false); setMessage('') }
 const apply = async () => {
  if (applying.current || !view || !changes?.changed || !changes.valid || saving || busy || needsReload || !view.writable || anonymous) return
  applying.current = true; setSaving(true); setMessage('')
  try {
   const response = await api('/v1/fw-app/protection/adblock/config', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
   if (!response.ok) {
    if (response.status !== 400) setNeedsReload(true)
    setMessage(response.status === 409 ? 'Configuration changed. Reload before applying; draft retained.' : response.status === 400 ? 'Choose a configured filter mode; draft retained.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
    return
   }
   const result = await response.json() as { view: AdBlockConfigView }
   if (!isAdBlockConfigView(result.view) || result.view.mode !== changes.patch.mode) throw new Error('unconfirmed mode')
   setView(result.view); setDraft(result.view.mode ?? ''); setReview(false); setMessage('Stored filter mode verified by readback.')
  } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
  finally { applying.current = false; setSaving(false) }
 }
 if (anonymous) return <p className="text-sm text-muted-foreground">Ad Block editing is unavailable in anonymity mode.</p>
 return <div {...reviewFocus} className="space-y-3">
  <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Edit Ad Block filter mode</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload discards the current draft" onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
  <p className="text-xs text-muted-foreground">Shared configured filter preference only. Service enablement and system, device, group and network policies are unchanged. Stored readback does not verify filter availability or DNS enforcement.</p>
  {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
  {busy && !view ? <ContentSkeleton label="Loading Ad Block configuration" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
   {review && changes ? <div className="space-y-2 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review configured filter change</h2><p className="[overflow-wrap:anywhere]">Shared filter mode: {changes.before} → {changes.after}</p></div> : <fieldset disabled={busy || saving || !view.writable} className="space-y-2 px-4 py-3"><label className="block space-y-1 text-sm"><span>Configured filter mode</span><select aria-label="Ad Block filter mode" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft} onChange={event => { setDraft(event.target.value); setMessage('') }}><option value="" disabled>Unknown</option><option value="default">Default</option><option value="strict">Strict</option></select></label><p className="text-xs text-muted-foreground">Other filter entries and fast mode settings are retained.</p></fieldset>}
   <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply filter mode'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
  </CardContent></Card> : <p className="text-sm text-muted-foreground">Configured filter editing is unavailable from this source.</p>}
 </div>
}
