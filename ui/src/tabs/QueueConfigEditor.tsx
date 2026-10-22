import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { initialQueueDraft, queueDraftChanges, type QueueConfigView, type QueueDraft } from '@/lib/queue-config'

export function QueueConfigEditor({ anon }: { anon: Anon | null }) {
  const [view, setView] = useState<QueueConfigView | null>(null)
  const [draft, setDraft] = useState<QueueDraft>({ enabled: '', mode: '', discipline: '', upload: '', download: '' })
  const [busy, setBusy] = useState(true)
  const [saving, setSaving] = useState(false)
  const [review, setReview] = useState(false)
  const [message, setMessage] = useState('')
  const [needsReload, setNeedsReload] = useState(false)
  const [revision, setRevision] = useState(0)
  const anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      setBusy(true); setMessage('')
      try {
        const response = await api('/v1/fw-app/queue/config', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next = await response.json() as QueueConfigView
        if (!controller.signal.aborted) { setView(next); setDraft(initialQueueDraft(next)); setNeedsReload(false); setReview(false) }
      } catch { if (!controller.signal.aborted) { setMessage('Queue configuration could not be loaded.'); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  const changes = view ? queueDraftChanges(view, draft) : null
  const update = (key: keyof QueueDraft, value: string) => { setDraft(current => ({ ...current, [key]: value })); setMessage('') }
  const cancel = () => { if (view) setDraft(initialQueueDraft(view)); setReview(false); setMessage('') }
  const apply = async () => {
    if (!view || !changes?.changed || !changes.valid || saving || busy || needsReload || !view.writable || anonymous) return
    setSaving(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/queue/config', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
      if (!response.ok) {
        if (response.status !== 400) setNeedsReload(true)
        setMessage(response.status === 409 ? 'Configuration changed. Reload before applying; draft retained.' : response.status === 400 ? 'Check the explicit state and both configured rates; draft retained.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
        return
      }
      const result = await response.json() as { view: QueueConfigView }
      setView(result.view); setDraft(initialQueueDraft(result.view)); setReview(false); setMessage('Stored queue configuration verified by readback.')
    } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
    finally { setSaving(false) }
  }
  if (anonymous) return <p className="text-sm text-muted-foreground">Queue editing is unavailable in anonymity mode.</p>
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 className="text-lg font-semibold">Edit global Smart Queue</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload discards the current draft" onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
    <p className="text-xs text-muted-foreground">Configured global defaults only. Existing WAN overrides and unrelated policies are retained and may take precedence. Platform shaping is not verified by a configuration readback.</p>
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {busy && !view ? <p className="text-sm text-muted-foreground">Reading current configuration…</p> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && changes ? <div className="space-y-3 px-4 py-3 text-sm"><h2 className="font-medium">Review global configuration changes</h2><dl className="divide-y">{changes.rows.map(row => <div key={row.label} className="grid gap-1 py-2 sm:grid-cols-[12rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.before} → {row.after}</dd></div>)}</dl></div> : <fieldset disabled={busy || saving || !view.writable} className="grid gap-3 px-4 py-3 sm:grid-cols-2">
        <label className="space-y-1 text-sm"><span>Global state</span><select aria-label="Global queue state" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.enabled} onChange={e => update('enabled', e.target.value)}><option value="" disabled>Unknown</option><option value="on">On</option><option value="off">Off</option></select></label>
        <label className="space-y-1 text-sm"><span>Mode</span><select aria-label="Queue mode" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.mode} onChange={e => update('mode', e.target.value)}><option value="" disabled>Unknown</option><option value="adaptive">Adaptive</option><option value="static">Static</option></select></label>
        <label className="space-y-1 text-sm"><span>Queue discipline</span><select aria-label="Queue discipline" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.discipline} onChange={e => update('discipline', e.target.value)}><option value="" disabled>Unknown</option><option value="fq_codel">FQ-CoDel</option><option value="cake">CAKE</option></select></label>
        <div className="text-xs text-muted-foreground">Configured bandwidth is used by adaptive mode. Rates are integer Mbps, from 1 to 10240. No speed test is run.</div>
        {(['upload', 'download'] as const).map(direction => <label key={direction} className="space-y-1 text-sm"><span>Configured {direction} (Mbps)</span><Input aria-label={`Queue ${direction} Mbps`} type="number" min={1} max={10240} step={1} placeholder="Unknown" value={draft[direction]} onChange={e => update(direction, e.target.value)} /></label>)}
      </fieldset>}
      {changes?.changed && !changes.valid ? <p className="px-4 py-2 text-xs text-destructive">Choose an explicit state for queue changes and positive integer rates for both directions when editing bandwidth.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply global configuration'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">Global queue editing is unavailable from this source.</p>}
  </div>
}
