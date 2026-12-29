import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { DDNS_FIELDS, isDDNSConfigView, ddnsPatchConfirmed, ddnsDraftChanges, initialDDNSDraft, type DDNSConfigView, type DDNSDraft, type DDNSField } from '@/lib/ddns-config'

export function DDNSConfigEditor({ anon }: { anon: Anon | null }) {
  const heading = useRecordHeadingFocus('ddns-editor')
  const [view, setView] = useState<DDNSConfigView | null>(null)
  const [draft, setDraft] = useState<DDNSDraft>({ enabled: '', v4_enabled: '', v6_enabled: '', wan: 'keep', clearAddressOverride: false })
  const [busy, setBusy] = useState(true)
  const [saving, setSaving] = useState(false)
  const [review, setReview] = useState(false)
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
        const response = await api('/v1/fw-app/ddns/config', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isDDNSConfigView(next)) throw new Error('invalid observations')
        if (!controller.signal.aborted) { setView(next); setDraft(initialDDNSDraft(next)); setReview(false); setNeedsReload(false) }
      } catch { if (!controller.signal.aborted) { setMessage('DDNS policy could not be loaded.'); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  const changes = view ? ddnsDraftChanges(view, draft) : null
  const update = (key: DDNSField, value: string) => { setDraft(current => ({ ...current, [key]: value })); setMessage('') }
  const cancel = () => { if (view) setDraft(initialDDNSDraft(view)); setReview(false); setMessage('') }
  const apply = async () => {
    if (!view || !changes?.changed || !changes.valid || busy || saving || applying.current || needsReload || !view.writable || anonymous) return
    applying.current = true; setSaving(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/ddns/config', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
      if (!response.ok) {
        if (response.status !== 400) setNeedsReload(true)
        setMessage(response.status === 409 ? 'DDNS policy changed. Reload before applying; draft retained.' : response.status === 400 ? 'Choose explicit publication states and a supported WAN selection; draft retained.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
        return
      }
      const result = await response.json() as { view: DDNSConfigView }
      if (!isDDNSConfigView(result.view) || !ddnsPatchConfirmed(view,result.view,changes.patch)) throw new Error('unconfirmed update')
      setView(result.view); setDraft(initialDDNSDraft(result.view)); setReview(false)
      setMessage('Stored DDNS policy verified by readback. DNS publication and propagation remain unverified.')
    } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
    finally { applying.current = false; setSaving(false) }
  }
  if (anonymous) return <p className="text-sm text-muted-foreground">DDNS editing is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Edit DDNS publication policy</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload discards the current draft" onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
    <p className="text-xs text-muted-foreground">Global publication policy. WAN selection stays unchanged unless explicitly selected. Hostname and other settings are retained. Unspecified states stay unspecified until explicitly changed.</p>
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading DDNS policy" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && changes ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review DDNS policy changes</h2><dl className="divide-y">{changes.rows.map(row => <div key={row.label} className="grid gap-1 py-2 sm:grid-cols-[12rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.before} → {row.after}</dd></div>)}</dl><p className="text-xs text-muted-foreground">Applying schedules public-IP discovery and a cloud check-in. A selected WAN can fall back to default WAN discovery if unavailable; it does not guarantee a published address. Readback confirms stored policy; it does not confirm a published DNS address or propagation.</p></div> : <fieldset disabled={busy || saving || !view.writable} className="grid gap-3 px-4 py-3 sm:grid-cols-2">{DDNS_FIELDS.map(({ key, label }) => <label key={key} className="space-y-1 text-sm"><span>{label}</span><select aria-label={label} className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft[key]} onChange={event => update(key, event.target.value)}><option value="" disabled>Unspecified</option><option value="on">On</option><option value="off">Off</option></select></label>)}<label className="space-y-1 text-sm"><span>Outgoing WAN selection</span><select aria-label="Outgoing WAN selection" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft.wan} onChange={event => { setDraft(current => ({ ...current, wan: event.target.value, clearAddressOverride: false })); setMessage('') }}><option value="keep">Keep current selection</option>{view.wan_selection_available ? <><option value="automatic">Automatic (default WAN discovery)</option>{view.wans?.map(wan => <option key={wan.id} value={wan.id}>{wan.name}</option>)}</> : null}</select><span className="block text-xs text-muted-foreground">{view.wan_mode === 'wan' ? `Configured: ${view.wans?.find(wan => wan.id === view.wan_id)?.name || 'Unreported WAN'}` : view.wan_mode === 'automatic' ? 'Configured: automatic' : 'Configured selection is not in the reported WAN inventory.'}</span></label>{view.address_override ? <div className="space-y-2 text-sm sm:col-span-2"><p className="text-xs text-muted-foreground">An explicit address override is configured and takes priority over WAN selection. The address is withheld.</p>{draft.wan !== 'keep' ? <label className="flex items-start gap-2"><input aria-label="Remove explicit address override" type="checkbox" checked={draft.clearAddressOverride} onChange={event => setDraft(current => ({ ...current, clearAddressOverride: event.target.checked }))} /><span>Remove the explicit address override when applying this WAN selection</span></label> : null}</div> : null}</fieldset>}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply DDNS policy'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">An existing DDNS policy is unavailable from this source.</p>}
  </div>
}
