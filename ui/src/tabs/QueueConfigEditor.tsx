import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { initialQueueDraft, queueDraftChanges, isQueueConfigView, queuePatchConfirmed, type QueueConfigView, type QueueDraft, type QueueWANDraft } from '@/lib/queue-config'

export function QueueConfigEditor({ anon }: { anon: Anon | null }) {
  const heading = useRecordHeadingFocus('queue-config')
  const [view, setView] = useState<QueueConfigView | null>(null)
  const [draft, setDraft] = useState<QueueDraft>({ enabled: '', mode: '', discipline: '', upload: '', download: '' })
  const [busy, setBusy] = useState(true)
  const [saving, setSaving] = useState(false)
  const applying = useRef(false)
  const [review, setReview] = useState(false)
  const [message, setMessage] = useState('')
  const [needsReload, setNeedsReload] = useState(false)
  const [revision, setRevision] = useState(0)
  const reviewFocus = useInlineReviewFocus(review)
  const anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      setBusy(true); setMessage('')
      try {
        const response = await api('/v1/fw-app/queue/config', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isQueueConfigView(next)) throw new Error('invalid observations')
        if (!controller.signal.aborted) { setView(next); setDraft(initialQueueDraft(next)); setNeedsReload(false); setReview(false) }
      } catch { if (!controller.signal.aborted) { setMessage('Queue configuration could not be loaded.'); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  const changes = view ? queueDraftChanges(view, draft) : null
  const update = (key: Exclude<keyof QueueDraft, 'wans'>, value: string) => { setDraft(current => ({ ...current, [key]: value })); setMessage('') }
  const updateWAN = (id: string, key: Exclude<keyof QueueWANDraft, 'id'>, value: string) => { setDraft(current => ({ ...current, wans: current.wans?.map(wan => wan.id === id ? { ...wan, [key]: value } : wan) })); setMessage('') }
  const cancel = () => { if (view) setDraft(initialQueueDraft(view)); setReview(false); setMessage('') }
  const apply = async () => {
    if (applying.current || !view || !changes?.changed || !changes.valid || saving || busy || needsReload || !view.writable || anonymous) return
    applying.current = true
    setSaving(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/queue/config', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
      if (!response.ok) {
        if (response.status !== 400) setNeedsReload(true)
        setMessage(response.status === 409 ? 'Configuration changed. Reload before applying; draft retained.' : response.status === 400 ? 'Check the explicit state and both configured rates; draft retained.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
        return
      }
      const result = await response.json() as { view: QueueConfigView }
      if (!isQueueConfigView(result.view) || !queuePatchConfirmed(result.view, changes.patch)) throw new Error('unconfirmed update')
      setView(result.view); setDraft(initialQueueDraft(result.view)); setReview(false); setMessage('Stored queue configuration verified by readback.')
    } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
    finally { applying.current = false; setSaving(false) }
  }
  if (anonymous) return <p className="text-sm text-muted-foreground">Queue editing is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Edit Smart Queue</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload discards the current draft" onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
    <p className="text-xs text-muted-foreground">Edit global defaults and existing WAN overrides. Unrelated policies are retained; WAN overrides may take precedence. Platform shaping is not verified by a configuration readback.</p>
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading queue configuration" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && changes ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review queue configuration changes</h2><dl className="divide-y">{changes.rows.map(row => <div key={row.label} className="grid gap-1 py-2 sm:grid-cols-[12rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.before} → {row.after}</dd></div>)}</dl></div> : <fieldset disabled={busy || saving || !view.writable} className="grid gap-3 px-4 py-3 sm:grid-cols-2">
        <label className="space-y-1 text-sm"><span>Global state</span><select aria-label="Global queue state" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.enabled} onChange={e => update('enabled', e.target.value)}><option value="" disabled>Unknown</option><option value="on">On</option><option value="off">Off</option></select></label>
        <label className="space-y-1 text-sm"><span>Mode</span><select aria-label="Queue mode" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.mode} onChange={e => update('mode', e.target.value)}><option value="" disabled>Unknown</option><option value="adaptive">Adaptive</option><option value="static">Static</option></select></label>
        <label className="space-y-1 text-sm"><span>Queue discipline</span><select aria-label="Queue discipline" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.discipline} onChange={e => update('discipline', e.target.value)}><option value="" disabled>Unknown</option><option value="fq_codel">FQ-CoDel</option><option value="cake">CAKE</option></select></label>
        <div className="text-xs text-muted-foreground">Configured bandwidth is used by adaptive mode. Rates are integer Mbps, from 1 to 10240. No speed test is run.</div>
        {(['upload', 'download'] as const).map(direction => <label key={direction} className="space-y-1 text-sm"><span>Configured {direction} (Mbps)</span><Input aria-label={`Queue ${direction} Mbps`} type="number" min={1} max={10240} step={1} placeholder="Unknown" value={draft[direction]} onChange={e => update(direction, e.target.value)} /></label>)}
        {draft.wans?.length ? <div className="space-y-3 border-t pt-3 sm:col-span-2"><h2 className="text-sm font-medium">Existing WAN overrides</h2>{draft.wans.map(wan => <div key={wan.id} className="grid min-w-0 gap-3 rounded-md border p-3 sm:grid-cols-2"><h3 className="min-w-0 text-sm font-medium [overflow-wrap:anywhere] sm:col-span-2">{wan.id}</h3>{(['upload', 'download'] as const).map(direction => <label key={`${direction}-policy`} className="space-y-1 text-sm"><span>{direction === 'upload' ? 'Upload' : 'Download'} policy</span><select aria-label={`${wan.id} ${direction} policy`} disabled={!view.wan_editability?.[wan.id]?.policy} className="block w-full rounded-md border bg-background px-2 py-1.5" value={wan[direction === 'upload' ? 'uploadEnabled' : 'downloadEnabled']} onChange={event => updateWAN(wan.id, direction === 'upload' ? 'uploadEnabled' : 'downloadEnabled', event.target.value)}><option value="" disabled>Unknown</option><option value="on">On</option><option value="off">Off</option></select></label>)}{(['upload', 'download'] as const).map(direction => <label key={direction} className="space-y-1 text-sm"><span>Configured {direction} (Mbps)</span><Input aria-label={`${wan.id} ${direction} Mbps`} disabled={!view.wan_editability?.[wan.id]?.rates} type="number" min={1} max={10240} step={1} placeholder="Unknown" value={wan[direction]} onChange={event => updateWAN(wan.id, direction, event.target.value)} /></label>)}{!view.wan_editability?.[wan.id]?.policy || !view.wan_editability?.[wan.id]?.rates ? <p className="text-xs text-muted-foreground sm:col-span-2">Only existing policy or bandwidth entries can be edited. Missing entries are retained.</p> : null}</div>)}</div> : null}
      </fieldset>}
      {changes?.changed && !changes.valid ? <p className="px-4 py-2 text-xs text-destructive">Choose explicit policy states and integer rates from 1 to 10240 Mbps. Global bandwidth changes require both directions; WAN changes retain untouched directions.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply queue configuration'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">Queue editing is unavailable from this source.</p>}
  </div>
}
