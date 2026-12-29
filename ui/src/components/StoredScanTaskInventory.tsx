import { CapturedSourceBinding } from '@/components/CapturedSourceBinding'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SourceIdentityComparison } from '@/components/SourceIdentityComparison'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import type { Device } from '@/lib/types'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isStoredScanReply, storedTaskScope, storedTaskState, type StoredScanReply, type StoredScanSnapshot } from '@/lib/stored-scan-tasks'

export function StoredScanTaskCoverage({ snapshot, timeZone }: { snapshot: StoredScanSnapshot; timeZone?: string }) {
  return <div className="space-y-1 text-xs text-muted-foreground">
    <p role="status">{!snapshot.tasks_present ? 'Stored task inventory is unavailable; missing data does not mean no tasks.' : snapshot.overflow ? 'Stored task payload exceeds the acquisition byte limit; task inventory is unknown.' : snapshot.tasks_complete ? `All ${snapshot.tasks.length} stored task metadata records captured.` : `Incomplete stored task capture: ${snapshot.tasks.length} records shown, ${snapshot.omitted} omitted (${snapshot.invalid_tasks} invalid).`}</p>
    <p>Stored global status: {snapshot.status_present && snapshot.status ? storedTaskState(snapshot.status) : 'Unknown'} · last completed timestamp: {snapshot.last_completed ? eventDate(snapshot.last_completed, alarmZone(timeZone)) : 'Unknown'}.</p>
    {snapshot.invalid_metadata ? <p>{snapshot.invalid_metadata} malformed or oversized status/timestamp fields withheld.</p> : null}
    <p>Agent capture {eventDate(snapshot.captured_at / 1000, alarmZone(timeZone))} · {alarmZone(timeZone)}.</p>
    <p>Atomic read of persisted task metadata only. Router fields can lag or disagree; this does not establish process liveness, a complete task history, request ownership, paired-controller identity or successful global cancellation. Stored complete or zero findings does not establish a clean scan. Credentials and raw findings are excluded.</p>
  </div>
}
export function StoredScanTaskInventory({ anon, devices = [], timeZone }: { anon: Anon | null; devices?: Device[]; timeZone?: string }) {
  if (anon) return <p className="text-xs text-muted-foreground">Stored scan task identities and capture controls are hidden in anonymity mode.</p>
  return <PrivateStoredScanTaskInventory devices={devices} timeZone={timeZone} />
}
function PrivateStoredScanTaskInventory({ devices, timeZone }: { devices: Device[]; timeZone?: string }) {
  const [view, setView] = useState<StoredScanReply | null>(null)
  const [busy, setBusy] = useState(false), [message, setMessage] = useState('')
  const [query, setQuery] = useState(''), [state, setState] = useState(''), [page, setPage] = useState(0)
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])
  const capture = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller
    setBusy(true); setMessage('')
    try {
      const response = await api('/v1/agent/scan-tasks', { signal: controller.signal })
      if (!response.ok) {
        const body: unknown = await response.json().catch(() => null)
        const code = body && typeof body === 'object' ? (body as { error?: string }).error : ''
        throw Error(code === 'agent-upgrade-required' ? 'This agent does not support stored task capture; an agent upgrade is required.' : code === 'agent-offline' ? 'The agent is offline; stored task inventory could not be read.' : code === 'agent-busy' ? 'The agent is busy; stored task inventory was not captured.' : 'Stored task inventory could not be captured.')
      }
      const next: unknown = await response.json()
      if (!isStoredScanReply(next)) throw Error('Stored task coverage could not be verified.')
      if (!controller.signal.aborted) { setView(next); setPage(0) }
    } catch (error) {
      if (!controller.signal.aborted) setMessage(`${error instanceof Error ? error.message : 'Stored task capture failed.'}${view ? ' Showing the previous capture.' : ' Coverage is unknown.'}`)
    } finally {
      if (!controller.signal.aborted) { active.current = null; setBusy(false) }
    }
  }
  const label = (mac?: string) => mac ? devices.find(device => device.mac.toUpperCase() === mac)?.name || mac : ''
  const rows = (view?.snapshot.tasks ?? []).filter(task => (!state || task.state === state) && [label(task.device), task.device, storedTaskState(task.state), storedTaskScope(task.scope)].some(text => text?.toLowerCase().includes(query.trim().toLowerCase())))
  const pages = Math.max(1, Math.ceil(rows.length / 25)), currentPage = Math.max(0, Math.min(page, pages - 1))
  const zone = alarmZone(timeZone)
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Stored scan task inventory</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void capture()}>{busy ? 'Capturing stored tasks…' : view ? 'Capture stored tasks again' : 'Capture stored task metadata'}</Button></div>
    <SourceIdentityComparison />
    <p className="text-xs text-muted-foreground">Separate agent source for all retained weak-password task metadata within acquisition limits. Explicit observation only; reading it does not start or stop a scan, alter stored status or clean up records.</p>
    {message ? <p role="status" className="text-sm text-destructive">{message}</p> : null}
    {busy ? <p role="status" className="text-xs text-muted-foreground">Reading stored task metadata{view ? '; showing the previous capture.' : '…'}</p> : null}
    {view ? <>
      <CapturedSourceBinding binding={view.capture_binding} />
      <StoredScanTaskCoverage snapshot={view.snapshot} timeZone={timeZone} />
      <div className="flex flex-wrap gap-2"><Input aria-label="Search stored scan tasks" className="min-w-0 flex-1 basis-48" value={query} onChange={event => { setQuery(event.target.value); setPage(0) }} placeholder="Search targets or task state" /><select aria-label="Stored scan task state" className="min-h-9 max-w-full rounded-md border bg-background px-2 text-sm" value={state} onChange={event => { setState(event.target.value); setPage(0) }}><option value="">All stored states</option>{(['queued', 'scanning', 'complete', 'stopped'] as const).map(value => <option key={value} value={value}>{storedTaskState(value)}</option>)}</select></div>
      <p className="text-xs text-muted-foreground">{rows.length} matching captured records. Device labels use the current catalog; scopes do not establish the full target population.</p>
      <div className="divide-y">{rows.slice(currentPage * 25, (currentPage + 1) * 25).map(task => <details key={task.id} className="py-2 text-sm"><summary className="min-h-8 cursor-pointer rounded py-1 focus-visible:outline-2 focus-visible:outline-ring [overflow-wrap:anywhere]">{storedTaskState(task.state)} · {label(task.device) || storedTaskScope(task.scope)} · {eventDate(task.started, zone)}</summary><dl className="grid gap-2 py-2 text-xs sm:grid-cols-2">{[['Task reference', task.id], ['Reported scope', storedTaskScope(task.scope)], ['Reported device', task.device || 'Unknown'], ['Task start', eventDate(task.started, zone)], ['Task end', task.ended ? eventDate(task.ended, zone) : 'Unknown'], ['Pending host records', task.pending_hosts == null ? 'Unknown' : String(task.pending_hosts)], ['Stored result rows', task.result_rows == null ? 'Unknown' : String(task.result_rows)]].map(([title, text]) => <div key={title} className="min-w-0"><dt className="text-muted-foreground">{title}</dt><dd className="[overflow-wrap:anywhere]">{text}</dd></div>)}</dl><p className="text-xs text-muted-foreground">Reported stored metadata; no finding values, credentials, raw task key or process-liveness proof.</p></details>)}</div>
      {!rows.length ? <p className="text-sm text-muted-foreground">{query || state ? 'No matching captured tasks.' : view.snapshot.tasks_complete ? 'No retained task records in this capture.' : 'No task records acquired; coverage remains unknown or incomplete.'}</p> : null}
      {pages > 1 ? <nav aria-label="Stored scan task pages" className="flex flex-wrap items-center justify-between gap-2"><Button size="sm" variant="outline" disabled={currentPage === 0} onClick={() => setPage(value => value - 1)}>Previous tasks</Button><span className="text-xs">Page {currentPage + 1} of {pages}</span><Button size="sm" variant="outline" disabled={currentPage === pages - 1} onClick={() => setPage(value => value + 1)}>Next tasks</Button></nav> : null}
    </> : !busy ? <p className="text-xs text-muted-foreground">No stored task capture requested.</p> : null}
  </CardContent></Card>
}
