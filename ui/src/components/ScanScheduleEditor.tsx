import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { isScanScheduleView, initialScanScheduleDraft, scanScheduleChanges, scanScheduleConfirmed, weeklyScanLabel, SCAN_WEEKDAYS, type ScanScheduleView, type ScanScheduleDraft } from '@/lib/scan-schedule'

const flag = (value?: boolean) => value == null ? 'Unknown' : value ? 'On' : 'Off'
export function ScanScheduleEditor({ anon }: { anon: Anon | null }) {
  if (anon) return <p className="text-xs text-muted-foreground">Scan schedule controls are unavailable in anonymity mode.</p>
  return <PrivateScanScheduleEditor />
}
function PrivateScanScheduleEditor() {
  const [view, setView] = useState<ScanScheduleView | null>(null)
  const [draft, setDraft] = useState<ScanScheduleDraft>({ weekday: '', hour: '', minute: '' })
  const [loading, setLoading] = useState(false), [saving, setSaving] = useState(false), [review, setReview] = useState(false)
  const [needsReload, setNeedsReload] = useState(false), [message, setMessage] = useState('')
  const active = useRef<AbortController | null>(null)
  const focus = useInlineReviewFocus(review)
  useEffect(() => () => active.current?.abort(), [])
  const load = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller
    setLoading(true); setNeedsReload(true); setMessage(''); setReview(false)
    try {
      const response = await api('/v1/fw-app/protection/scan-schedule', { signal: controller.signal })
      if (!response.ok) throw Error('Scan schedule could not be read. No schedule update was requested.')
      const next: unknown = await response.json()
      if (!isScanScheduleView(next)) throw Error('Scan schedule observations could not be verified. No schedule update was requested.')
      if (!controller.signal.aborted) { setView(next); setDraft(initialScanScheduleDraft(next)); setNeedsReload(false) }
    } catch (error) {
      if (!controller.signal.aborted) setMessage(error instanceof Error ? error.message : 'Scan schedule unavailable.')
    } finally {
      if (!controller.signal.aborted) { active.current = null; setLoading(false) }
    }
  }
  const changes = view ? scanScheduleChanges(view, draft) : null
  const ready = !!view?.writable && !!changes?.valid && changes.changed && !loading && !saving && !needsReload
  const cancel = () => { if (view) setDraft(initialScanScheduleDraft(view)); setReview(false); setMessage('') }
  const apply = async () => {
    if (!review || !ready || !view || !changes || active.current) return
    const controller = new AbortController(); active.current = controller
    setSaving(true); setNeedsReload(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/protection/scan-schedule', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch), signal: controller.signal })
      if (!response.ok) {
        if (!controller.signal.aborted) setMessage(response.status === 409 ? 'Scan schedule inputs changed. Reload and review again; draft retained.' : response.status === 400 ? 'Weekly schedule was rejected. Reload observations before another review; draft retained.' : 'Schedule update outcome is uncertain. Reload and inspect observations before another review; draft retained. No automatic retry.')
        return
      }
      const result: unknown = await response.json()
      if (!scanScheduleConfirmed(view, result, draft)) throw Error('Unconfirmed readback')
      if (!controller.signal.aborted) {
        setView(result.view); setDraft(initialScanScheduleDraft(result.view)); setReview(false); setNeedsReload(false)
        setMessage('Stored weekly scan schedule observed by readback. Asynchronous activation and execution are unverified; the source may later revert the schedule.')
      }
    } catch {
      if (!controller.signal.aborted) setMessage('Schedule update outcome could not be confirmed. Reload and inspect observations before another review; draft retained. No automatic retry.')
    } finally {
      if (!controller.signal.aborted) { active.current = null; setSaving(false) }
    }
  }
  const update = (key: keyof ScanScheduleDraft, value: string) => { setDraft(previous => ({ ...previous, [key]: value })); setMessage('') }
  return <Card className="min-w-0 gap-0 py-0"><CardContent {...focus} className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Recurring weak-password scan schedule</h2><Button data-review-return size="sm" variant="secondary" disabled={loading || saving} title="Reload discards the current draft" onClick={() => void load()}>{view ? 'Reload scan schedule' : 'Load scan schedule'}</Button></div>
    <p className="text-xs text-muted-foreground">Change only the existing global weekly recurrence. Scheduled scans can discover services and attempt authentication with known credentials. Loading this editor issues no manual scan command or setting change. Scheduled scans may run when due.</p>
    {message ? <p role="status" className="text-sm [overflow-wrap:anywhere]">{message}</p> : null}
    {loading && !view ? <ContentSkeleton label="Loading scan schedule" rows={2} /> : null}
    {needsReload && view ? <p className="text-xs text-muted-foreground">Reload schedule observations before another submission. Current draft is retained until reload or cancellation.</p> : null}
    {view ? <>
      <dl className="grid gap-3 text-sm sm:grid-cols-2">{[['Stored recurrence', view.schedule ? weeklyScanLabel(view.schedule, view.timezone ?? 'Timezone unavailable') : view.cron || 'Unavailable'], ['Router timezone', view.timezone || 'Unknown'], ['Reported runtime gate', flag(view.runtime_enabled)], ['Default target selection', view.default_inclusion == null ? 'Unknown' : view.default_inclusion ? 'Include by default' : 'Not included by the system default; scoped selections still apply'], ['VPN-network inclusion', flag(view.include_vpn_networks)]].map(([label, value]) => <div key={label} className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{value}</dd></div>)}</dl>
      <p className="text-xs text-muted-foreground">Runtime gate, default selection and VPN-network inclusion are separate reported inputs and remain unchanged. System default inclusion is independent of the runtime gate; scoped policies can still select targets. Targets resolve dynamically; this view does not establish a complete target list or guarantee execution.</p>
      {!view.writable ? <p role="status" className="text-sm text-muted-foreground">This schedule is read-only. An existing policy, reported recurrence and valid router timezone are required. Missing policy is not created here.</p> : review && changes ? <div className="space-y-3 text-sm">
        <h3 data-review-heading tabIndex={-1} className="font-medium">Review weekly scan schedule</h3>
        <dl className="space-y-2"><div><dt className="text-xs text-muted-foreground">Before</dt><dd className="[overflow-wrap:anywhere]">{view.schedule ? weeklyScanLabel(view.schedule, view.timezone!) : view.cron}</dd></div><div><dt className="text-xs text-muted-foreground">After</dt><dd className="[overflow-wrap:anywhere]">{weeklyScanLabel(changes.patch, view.timezone!)}</dd></div></dl>
        <p>This changes the global recurring weak-password scan time. The router timezone and daylight-saving rules apply. Scans may generate network traffic and authentication attempts for targets resolved by the router's existing policies.</p>
        <p className="text-xs text-muted-foreground">Runtime gate, default selection, VPN inclusion and other policy fields are retained. No manual scan command is issued; scheduled scans may run when due. Only stored readback is checked; asynchronous activation, actual targets, later rollback and execution remain unverified.</p>
      </div> : <fieldset disabled={loading || saving || !view.writable} className="grid gap-3 sm:grid-cols-3">
        {!view.schedule ? <p className="text-xs text-muted-foreground sm:col-span-3">The reported expression is not a recognized weekly schedule. To replace it, explicitly choose all three weekly fields below.</p> : null}
        {(['weekday', 'hour', 'minute'] as const).map(key => <label key={key} className="space-y-1 text-sm"><span>Weekly scan {key === 'weekday' ? 'day' : key}</span><select aria-label={`Weekly scan ${key === 'weekday' ? 'day' : key}`} className="block min-h-9 w-full rounded-md border bg-background px-2" value={draft[key]} onChange={event => update(key, event.target.value)}><option value="" disabled>Choose {key}</option>{Array.from({ length: key === 'weekday' ? 7 : key === 'hour' ? 24 : 60 }, (_, number) => <option key={number} value={number}>{key === 'weekday' ? SCAN_WEEKDAYS[number] : String(number).padStart(2, '0')}</option>)}</select></label>)}
        <p className="text-xs text-muted-foreground sm:col-span-3">One weekly occurrence avoids daily daylight-saving intervals below the source's 24-hour minimum. Disabling, daily schedules, runtime activation, target selection and VPN policy edits are unavailable here.</p>
      </fieldset>}
      {view.writable ? <div className="flex flex-wrap justify-end gap-2"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel schedule draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit schedule draft</Button><Button size="sm" disabled={!ready} onClick={() => void apply()}>{saving ? 'Applying schedule…' : 'Apply weekly scan schedule'}</Button></> : <Button size="sm" disabled={!ready} onClick={() => setReview(true)}>Review schedule change</Button>}</div> : null}
    </> : !loading ? <p className="text-xs text-muted-foreground">No schedule observations loaded.</p> : null}
  </CardContent></Card>
}
