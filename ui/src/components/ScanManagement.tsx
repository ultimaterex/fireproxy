import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isScanManagementView, isScanManagementResult, scanOutcomeMessage, type ScanAction, type ScanManagementView, type ScanManagementResult } from '@/lib/scan-management'

export function ScanManagement({ anon, timeZone }: { anon: Anon | null; timeZone?: string }) {
  if (anon) return <p className="text-xs text-muted-foreground">Scan controls and target identities are unavailable in anonymity mode.</p>
  return <PrivateScanManagement timeZone={timeZone} />
}

function PrivateScanManagement({ timeZone }: { timeZone?: string }) {
  const [view, setView] = useState<ScanManagementView | null>(null)
  const [action, setAction] = useState<ScanAction>('start')
  const [target, setTarget] = useState('')
  const [busy, setBusy] = useState(false)
  const [saving, setSaving] = useState(false)
  const [review, setReview] = useState(false)
  const [needsReload, setNeedsReload] = useState(false)
  const [expired, setExpired] = useState(false)
  const [message, setMessage] = useState('')
  const [result, setResult] = useState<ScanManagementResult | null>(null)
  const active = useRef<AbortController | null>(null)
  const reviewFocus = useInlineReviewFocus(review)
  useEffect(() => () => active.current?.abort(), [])
  useEffect(() => {
    if (!view?.review_expires_at) return
    const timeout = window.setTimeout(() => setExpired(true), Math.max(0, Date.parse(view.review_expires_at) - Date.now()))
    return () => window.clearTimeout(timeout)
  }, [view?.review_expires_at])
  const load = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller
    setBusy(true); setMessage(''); setReview(false); setNeedsReload(true)
    try {
      const response = await api('/v1/fw-app/protection/scan-management', { signal: controller.signal })
      if (!response.ok) throw Error('Scan controls could not be loaded. No scan operation was requested.')
      const next: unknown = await response.json()
      if (!isScanManagementView(next)) throw Error('Scan control observations could not be verified. No scan operation was requested.')
      if (!controller.signal.aborted) {
        setView(next); setTarget(previous => next.devices.some(device => device.mac === previous) ? previous : '')
        setNeedsReload(false); setExpired(!next.review_expires_at || Date.parse(next.review_expires_at) <= Date.now())
      }
    } catch (error) {
      if (!controller.signal.aborted) setMessage(error instanceof Error ? error.message : 'Scan controls unavailable.')
    } finally {
      if (!controller.signal.aborted) { active.current = null; setBusy(false) }
    }
  }
  const selected = view?.devices.find(device => device.mac === target)
  const latestActive = ['queued', 'scanning'].includes(view?.snapshot?.latest?.state ?? '')
  const ready = !!view?.review_token && !busy && !saving && !needsReload && !expired && (action === 'stop_all' || !!selected && !latestActive)
  const apply = async () => {
    if (!review || !ready || !view || active.current) return
    if (!view.review_expires_at || Date.parse(view.review_expires_at) <= Date.now()) { setExpired(true); return }
    const controller = new AbortController(); active.current = controller
    // Review tokens are single-use. Every submission requires an explicit reload
    // before another attempt, even if the transport or response is ambiguous.
    setSaving(true); setNeedsReload(true); setMessage(''); setResult(null)
    try {
      const request = { action, ...(action === 'start' ? { target } : {}), review_token: view.review_token }
      const response = await api('/v1/fw-app/protection/scan-management', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(request), signal: controller.signal })
      const body: unknown = await response.json()
      const value = response.ok ? body : body && typeof body === 'object' ? (body as { result?: unknown }).result : undefined
      if (!isScanManagementResult(value, action) || response.ok !== (value.outcome === 'new_matching_task_observed')) throw Error('Unverified scan response')
      if (!controller.signal.aborted) { setResult(value); setMessage(scanOutcomeMessage(value)) }
    } catch {
      if (!controller.signal.aborted) setMessage('Scan operation outcome could not be verified. The request may have been sent. Inspect observations and reload controls before another review; do not retry automatically.')
    } finally {
      if (!controller.signal.aborted) { active.current = null; setSaving(false); setReview(false) }
    }
  }
  const zone = alarmZone(timeZone)
  return <Card className="min-w-0 gap-0 py-0"><CardContent {...reviewFocus} className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Internal weak-password scan controls</h2><Button data-review-return size="sm" variant="secondary" disabled={busy || saving} onClick={() => void load()}>{view ? 'Reload scan controls' : 'Load scan controls'}</Button></div>
    <p className="text-xs text-muted-foreground">Single-device internal weak-password scans can attempt authentication with known credentials against discovered services. They are separate from external exposure checks and device-port scans. Controls load only when requested.</p>
    {busy && !view ? <ContentSkeleton label="Loading scan controls" rows={2} /> : null}
    {message ? <p role="status" className="text-sm [overflow-wrap:anywhere]">{message}</p> : null}
    {needsReload && view ? <p className="text-xs text-muted-foreground">Reload controls to inspect current observations and obtain a new review token before another submission.</p> : null}
    {view ? <>
      <div className="space-y-1 text-xs text-muted-foreground"><p>Latest reported task: {view.snapshot?.latest?.state ?? 'Unknown'}{view.snapshot?.latest?.started ? ` · started ${eventDate(view.snapshot.latest.started, zone)}` : ''}.</p><p>Latest-task coverage cannot establish all running jobs or global idle. Recurring schedule changes use the separate schedule editor. External and device-port scan controls are unavailable here.</p></div>
      {expired ? <p role="status" className="text-xs text-muted-foreground">Scan review expired or is unavailable. Reload controls before reviewing an operation.</p> : null}
      {review ? <div className="space-y-3 text-sm">
        <h3 data-review-heading tabIndex={-1} className="font-medium">Review internal scan request</h3>
        {action === 'start' ? <><p className="[overflow-wrap:anywhere]">Start one internal weak-password scan for {selected?.label} · {selected?.mac}.</p><p>This can discover services and attempt authentication using known credentials. It can generate network traffic and login attempts. Only this reported device is requested; no recurring schedule or external probe is requested.</p></> : <><p className="font-medium">Stop ALL queued and scanning weak-password tasks across all targets.</p><p>This is a global stop, including tasks started elsewhere. It cannot be limited to the displayed latest task. The latest-task response cannot prove that every task stopped.</p></>}
        <p className="text-xs text-muted-foreground">One request will be submitted. An uncertain outcome requires inspection and a fresh review; no automatic retry.</p>
        <div className="flex flex-wrap justify-end gap-2"><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Cancel scan request</Button><Button size="sm" variant={action === 'stop_all' ? 'destructive' : 'default'} disabled={!ready} onClick={() => void apply()}>{saving ? 'Submitting scan request…' : action === 'start' ? 'Start reviewed scan' : 'Stop all reviewed scan tasks'}</Button></div>
      </div> : <>
        <fieldset disabled={busy || saving || needsReload} className="grid gap-3 sm:grid-cols-2">
          <label className="space-y-1 text-sm"><span>Scan operation</span><select aria-label="Scan operation" className="block min-h-9 w-full rounded-md border bg-background px-2" value={action} onChange={event => { setAction(event.target.value as ScanAction); setMessage('') }}><option value="start">Start one device scan</option><option value="stop_all">Stop all queued and scanning tasks</option></select></label>
          {action === 'start' ? <label className="space-y-1 text-sm"><span>Scan target device</span><select aria-label="Scan target device" className="block min-h-9 w-full rounded-md border bg-background px-2" value={target} onChange={event => { setTarget(event.target.value); setMessage('') }}><option value="">Choose a reported device</option>{view.devices.map(device => <option key={device.mac} value={device.mac}>{device.label} · {device.mac}</option>)}</select></label> : null}
        </fieldset>
        {action === 'start' && latestActive ? <p className="text-xs text-muted-foreground">The latest task is queued or scanning. Start is unavailable until fresh observations permit it.</p> : null}
        {action === 'stop_all' ? <p className="text-xs text-muted-foreground">Global scope: ALL queued and scanning tasks, including other targets and tasks started elsewhere.</p> : null}
        <div className="flex justify-end"><Button size="sm" disabled={!ready} onClick={() => setReview(true)}>Review scan request</Button></div>
      </>}
      {result?.snapshot ? <p className="text-xs text-muted-foreground">Operation reply, latest task only: {result.snapshot.latest?.state ?? 'Unknown'}. This observation does not establish scan completion, global stop or clean results.</p> : null}
    </> : !busy ? <p className="text-xs text-muted-foreground">No scan controls loaded; no scan operation requested.</p> : null}
  </CardContent></Card>
}
