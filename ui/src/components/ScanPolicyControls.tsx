import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { isScanPolicyControls, scanPolicyConfirmed, type ScanPolicyChange, type ScanPolicyControls as View } from '@/lib/scan-policy-controls'

export function ScanPolicyControls({ anon }: { anon: Anon | null }) {
  if (anon) return <p className="text-xs text-muted-foreground">Scan policy controls are unavailable in anonymity mode.</p>
  return <PrivateControls />
}
function PrivateControls() {
  const [view, setView] = useState<View | null>(null)
  const [selection, setSelection] = useState(''), [state, setState] = useState(''), [runtime, setRuntime] = useState('')
  const [review, setReview] = useState<ScanPolicyChange | null>(null)
  const [busy, setBusy] = useState(false), [locked, setLocked] = useState(false), [message, setMessage] = useState('')
  const active = useRef<AbortController | null>(null)
  const focus = useInlineReviewFocus(!!review)
  useEffect(() => () => active.current?.abort(), [])
  const load = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller; setBusy(true); setLocked(true); setReview(null); setMessage('')
    try {
      const response = await api('/v1/fw-app/protection/scan-policy-controls', { signal: controller.signal })
      const data: unknown = response.ok ? await response.json() : null
      if (!isScanPolicyControls(data)) throw Error('Scan policy observations could not be verified.')
      if (!controller.signal.aborted) { setView(data); setSelection(''); setState(''); setRuntime(''); setLocked(false) }
    } catch { if (!controller.signal.aborted) setMessage('Scan policy observations could not be loaded. No change was requested.') }
    finally { if (!controller.signal.aborted) { active.current = null; setBusy(false) } }
  }
  const scope = view?.scopes.find(s => `${s.kind}/${s.id}` === selection)
  const next: ScanPolicyChange | null = scope && scope.writable && (state === 'include' || state === 'inherit' || state === 'exclude') && scope.state !== state && !(scope.state === 'unset' && state === 'inherit') ? { kind: 'override', scope, state } : null
  const apply = async () => {
    if (!review || !view || locked || busy || active.current) return
    const controller = new AbortController(); active.current = controller; setBusy(true); setLocked(true); setMessage('')
    const body = review.kind === 'override' ? { revision: view.revision, kind: review.scope.kind, id: review.scope.id, state: review.state } : { revision: view.revision, enabled: review.enabled }
    try {
      const response = await api(`/v1/fw-app/protection/scan-policy-controls/${review.kind}`, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal: controller.signal })
      const data: unknown = response.ok ? await response.json() : null
      if (!scanPolicyConfirmed(view, data, review)) throw Error('Unconfirmed')
      if (!controller.signal.aborted) { setView(data.view); setReview(null); setSelection(''); setState(''); setRuntime(''); setLocked(false); setMessage('The reported setting was observed after the request. Actual scan recipients and execution remain unverified.') }
    } catch { if (!controller.signal.aborted) setMessage('The outcome could not be confirmed. Reload and inspect before another review; no automatic retry.') }
    finally { if (!controller.signal.aborted) { active.current = null; setBusy(false) } }
  }
  return <Card className="min-w-0 gap-0 py-0"><CardContent {...focus} className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap justify-between gap-2"><h2 className="text-sm font-medium">Scoped scan policy</h2><Button data-review-return size="sm" variant="secondary" disabled={busy} onClick={() => void load()}>{view ? 'Reload scan policies' : 'Load scan policies'}</Button></div>
    <p className="text-xs text-muted-foreground">Include selects a scope; inherit follows broader policy; exclude removes it at that precedence. Targets are resolved dynamically. Loading makes no changes.</p>
    {message ? <p role="status" className="text-sm">{message}</p> : null}
    {locked && view ? <p className="text-xs">Reload observations before another submission.</p> : null}
    {view ? <>
      {view.omitted || view.missing_inventories.length ? <p className="text-xs">Some scopes are unavailable or omitted ({view.omitted}); the list is not a complete target plan.</p> : null}
      {review ? <div className="space-y-2 text-sm"><h3 data-review-heading tabIndex={-1} className="font-medium">Review scan policy change</h3><p className="[overflow-wrap:anywhere]">{review.kind === 'override' ? `${review.scope.label} (${review.scope.kind}): ${review.scope.state} → ${review.state}` : `Reported runtime: ${view.context.runtime_enabled === undefined ? 'unknown' : view.context.runtime_enabled ? 'on' : 'off'}; stored override: ${view.runtime_override === undefined ? 'not reported' : view.runtime_override ? 'on' : 'off'} → ${review.enabled ? 'on' : 'off'}`}</p><p>Changing selection can alter future whole-system and scheduled scan targets. Disabling the runtime gate does not stop existing tasks or prevent manual scans. Stored readback does not prove execution or recipients.</p><div className="flex gap-2"><Button size="sm" variant="ghost" disabled={busy} onClick={() => setReview(null)}>Edit</Button><Button size="sm" disabled={busy || locked} onClick={() => void apply()}>Apply reviewed change</Button></div></div> : <>
        <label className="block text-sm">Scope<select aria-label="Scan policy scope" className="block w-full rounded-md border bg-background p-2" value={selection} onChange={e => { setSelection(e.target.value); setState('') }}><option value="">Choose a scope</option>{view.scopes.map(s => <option key={`${s.kind}/${s.id}`} value={`${s.kind}/${s.id}`} disabled={!s.writable}>{s.label} · {s.kind} · {s.state}</option>)}</select></label>
        <label className="block text-sm">Selection<select aria-label="Scan policy selection" className="block w-full rounded-md border bg-background p-2" value={state} onChange={e => setState(e.target.value)}><option value="">Choose a setting</option><option value="include">Include</option><option value="inherit">Inherit</option><option value="exclude">Exclude</option></select></label>
        <Button size="sm" disabled={busy || locked || !next} onClick={() => next && setReview(next)}>Review scope change</Button>
        <p className="text-xs text-muted-foreground">Reported runtime: {view.context.runtime_enabled === undefined ? 'unknown' : view.context.runtime_enabled ? 'on' : 'off'}; stored override: {view.runtime_override === undefined ? 'not reported' : view.runtime_override ? 'on' : 'off'}.</p>
        <label className="block text-sm">Runtime gate<select aria-label="Scan runtime gate" className="block w-full rounded-md border bg-background p-2" value={runtime} onChange={e => setRuntime(e.target.value)}><option value="">Choose a setting</option><option value="true">On</option><option value="false">Off</option></select></label>
        <Button size="sm" disabled={busy || locked || !view.runtime_writable || !runtime || view.runtime_override === (runtime === 'true') && view.context.runtime_enabled === (runtime === 'true')} onClick={() => setReview({ kind: 'runtime', enabled: runtime === 'true' })}>Review runtime change</Button>
      </>}
    </> : null}
  </CardContent></Card>
}
