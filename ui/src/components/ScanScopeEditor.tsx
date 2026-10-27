import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { defaultScanSelection, initialScanScopeDraft, isScanScopeView, scanScopeChanges, scanScopeConfirmed, type ScanScopeDraft, type ScanScopeView } from '@/lib/scan-scope'
export function ScanScopeEditor({ anon }: { anon: Anon | null }) {
  if (anon) return <p className="text-xs text-muted-foreground">Scan selection controls are unavailable in anonymity mode.</p>
  return <PrivateScanScopeEditor />
}
function PrivateScanScopeEditor() {
  const [view, setView] = useState<ScanScopeView | null>(null)
  const [draft, setDraft] = useState<ScanScopeDraft>({ defaultInclusion: '', includeVPNNetworks: '' })
  const [loading, setLoading] = useState(false), [saving, setSaving] = useState(false), [review, setReview] = useState(false)
  const [needsReload, setNeedsReload] = useState(false), [message, setMessage] = useState('')
  const active = useRef<AbortController | null>(null)
  const focus = useInlineReviewFocus(review)
  useEffect(() => () => active.current?.abort(), [])
  const load = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller
    setLoading(true); setNeedsReload(true); setReview(false); setMessage('')
    try {
      const response = await api('/v1/fw-app/protection/scan-scope', { signal: controller.signal })
      if (!response.ok) throw Error('Scan selection observations could not be loaded. No setting update was requested.')
      const next: unknown = await response.json()
      if (!isScanScopeView(next)) throw Error('Scan selection observations could not be verified. No setting update was requested.')
      if (!controller.signal.aborted) { setView(next); setDraft(initialScanScopeDraft(next)); setNeedsReload(false) }
    } catch (error) { if (!controller.signal.aborted) setMessage(error instanceof Error ? error.message : 'Scan selection unavailable.') }
    finally { if (!controller.signal.aborted) { active.current = null; setLoading(false) } }
  }
  const changes = view ? scanScopeChanges(view, draft) : null
  const ready = !!view?.writable && !!changes?.valid && changes.changed && !needsReload && !loading && !saving
  const apply = async () => {
    if (!ready || !review || !view || !changes || active.current) return
    const controller = new AbortController(); active.current = controller
    setSaving(true); setNeedsReload(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/protection/scan-scope', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch), signal: controller.signal })
      if (!response.ok) { if (!controller.signal.aborted) setMessage(response.status === 409 ? 'Scan selection inputs changed. Reload and review again; draft retained.' : response.status === 400 ? 'Scan selection was rejected. Reload before another review; draft retained.' : 'Scan selection outcome is uncertain. Reload and inspect before another review; draft retained. No automatic retry.'); return }
      const result: unknown = await response.json()
      if (!scanScopeConfirmed(view, result, draft)) throw Error('Unconfirmed readback')
      if (!controller.signal.aborted) { setView(result.view); setDraft(initialScanScopeDraft(result.view)); setReview(false); setNeedsReload(false); setMessage('Stored scan selection observed by readback. Actual recipients, asynchronous activation and future execution remain unverified; the source may later revert it.') }
    } catch { if (!controller.signal.aborted) setMessage('Scan selection could not be confirmed. Reload and inspect before another review; draft retained. No automatic retry.') }
    finally { if (!controller.signal.aborted) { active.current = null; setSaving(false) } }
  }
  const cancel = () => { if (view) setDraft(initialScanScopeDraft(view)); setReview(false); setMessage('') }
  return <Card className="min-w-0 gap-0 py-0"><CardContent {...focus} className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Global weak-password scan selection</h2><Button data-review-return size="sm" variant="secondary" disabled={loading || saving} title="Reload discards the current draft" onClick={() => void load()}>{loading ? 'Loading scan selection…' : view ? 'Reload scan selection' : 'Load scan selection'}</Button></div>
    <p className="text-xs text-muted-foreground">Review the system default and VPN inclusion used by scheduled scans and whole-system scan requests. Explicit single-host requests use their own target. Loading issues no manual scan command or setting change. Scheduled scans may run when due.</p>
    {message ? <p role="status" className="text-sm [overflow-wrap:anywhere]">{message}</p> : null}
    {needsReload && view ? <p className="text-xs text-muted-foreground">Reload selection observations before another submission. Draft is retained until reload or cancellation.</p> : null}
    {view ? <>
      <dl className="grid gap-2 text-sm sm:grid-cols-2">{[['System default selection', defaultScanSelection(view.default_inclusion)], ['VPN-network inclusion', view.include_vpn_networks === undefined ? 'Unknown' : view.include_vpn_networks ? 'Include VPN identities' : 'Do not add VPN identities'], ['Reported runtime gate', view.runtime_enabled === undefined ? 'Unknown' : view.runtime_enabled ? 'On' : 'Off'], ['Stored recurrence and timezone', `${view.cron || 'Unknown recurrence'} · ${view.timezone || 'Unknown timezone'}`]].map(([label, text]) => <div key={label} className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{text}</dd></div>)}</dl>
      <p className="text-xs text-muted-foreground">Default exclusion does not disable scans. Scoped network, group and device policies can still select targets. VPN inclusion adds source-selected VPN identities. Recipients resolve dynamically; this is not a complete target list or guaranteed count.</p>
      {!view.writable ? <p role="status" className="text-sm text-muted-foreground">Read-only selection. An existing policy, recognized weekly recurrence, valid router timezone and both reported boolean inputs are required. Missing policy is not created. Use the separate weekly editor first to replace an unsupported cadence.</p> : review ? <div className="space-y-3 text-sm"><h3 data-review-heading tabIndex={-1} className="font-medium">Review global scan selection</h3><dl className="space-y-2"><div><dt>System default</dt><dd className="[overflow-wrap:anywhere]">{defaultScanSelection(view.default_inclusion)} → {defaultScanSelection(draft.defaultInclusion === 'true')}</dd></div><div><dt>VPN identities</dt><dd>{view.include_vpn_networks ? 'Included' : 'Not added'} → {draft.includeVPNNetworks === 'true' ? 'Included' : 'Not added'}</dd></div></dl><p>This can expand or reduce the dynamically resolved population for scheduled scans and whole-system scan requests. Scans can discover services and attempt authentication with known credentials.</p><p className="text-xs text-muted-foreground">Stored recurrence, timezone, runtime gate, scoped policies and other raw fields are preserved. No manual scan command is issued; scheduled scans may run when due. Only stored policy readback is checked; source rollback, activation and execution remain unverified.</p></div> : <fieldset disabled={loading || saving} className="grid gap-3 sm:grid-cols-2"><label className="space-y-1 text-sm"><span>System default inclusion</span><select aria-label="System default scan inclusion" className="block min-h-9 w-full rounded-md border bg-background px-2" value={draft.defaultInclusion} onChange={e => { setDraft(d => ({ ...d, defaultInclusion: e.target.value })); setMessage('') }}><option value="" disabled>Choose default inclusion</option><option value="true">Include by default</option><option value="false">Exclude by default; keep scoped selections</option></select></label><label className="space-y-1 text-sm"><span>VPN-network inclusion</span><select aria-label="Scan VPN-network inclusion" className="block min-h-9 w-full rounded-md border bg-background px-2" value={draft.includeVPNNetworks} onChange={e => { setDraft(d => ({ ...d, includeVPNNetworks: e.target.value })); setMessage('') }}><option value="" disabled>Choose VPN inclusion</option><option value="true">Include VPN identities</option><option value="false">Do not add VPN identities</option></select></label></fieldset>}
      {view.writable ? <div className="flex flex-wrap justify-end gap-2"><Button size="sm" variant="ghost" disabled={saving || !review && !changes?.changed} onClick={cancel}>Cancel selection draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit selection draft</Button><Button size="sm" disabled={!ready} onClick={() => void apply()}>{saving ? 'Applying selection…' : 'Apply scan selection'}</Button></> : <Button size="sm" disabled={!ready} onClick={() => setReview(true)}>Review selection change</Button>}</div> : null}
    </> : !loading ? <p className="text-xs text-muted-foreground">No scan selection observations loaded.</p> : null}
  </CardContent></Card>
}
