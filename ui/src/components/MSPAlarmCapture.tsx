import { useEffect, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { isMSPCapture, mspBreakdown, mspDay, mspTypeName, type MSPCapture } from '@/lib/msp-alarms'
import { Button } from '@/components/ui/button'

// Anonymous mode unmounts this component at the caller, clearing identity data.
export function MSPAlarmCapture() {
  const [periodDraft, setPeriod] = useNavigationViewState('alarms.msp.period', '24h')
  const period = ['24h', '7d', '30d'].includes(periodDraft) ? periodDraft : '24h'
  const [stateDraft, setState] = useNavigationViewState('alarms.msp.state', 'active')
  const state = stateDraft === 'archived' ? 'archived' : 'active'
  const [view, setView] = useState<MSPCapture | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [page, setPage] = useState(0)
  const [search, setSearch] = useState('')
  const [type, setType] = useState('')
  const [day, setDay] = useState('')
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  const capture = async () => {
    if (request.current) return
    const controller = new AbortController(); request.current = controller
    setBusy(true); setFailure(null)
    try {
      const response = await api(`/v1/fw-app/alarms/msp?period=${period}&state=${state}`, { signal: controller.signal })
      const body: unknown = await response.json()
      if (controller.signal.aborted) return
      if (response.ok) {
        if (!isMSPCapture(body, period, state) || !body.traversal_complete) throw Error('invalid')
        setView(body); setPage(0); setSearch(''); setType(''); setDay('')
      } else {
        const error = body != null && typeof body === 'object' ? body as Record<string, unknown> : {}
        if (isMSPCapture(error.result, period, state) && !error.result.traversal_complete) { setView(error.result); setPage(0); setSearch(''); setType(''); setDay('') }
        if (response.status === 409 || error.error === 'pairing-changed') { setView(null); setSearch(''); setType(''); setDay(''); setPage(0) }
        setFailure(error.error === 'msp-not-configured' ? 'Optional MSP access is not configured. An administrator must configure an HTTPS MSP origin and a private PAT file on the server.' : error.error === 'pairing-changed' ? 'Pairing changed. Capture again against the current box.' : 'MSP capture failed. Any earlier response remains labelled below; it does not establish zero alarms.')
      }
    } catch { if (!controller.signal.aborted) setFailure('MSP capture failed or returned malformed data. Any earlier response remains labelled below.') }
    finally { if (request.current === controller) { request.current = null; if (!controller.signal.aborted) setBusy(false) } }
  }
  const rows = view?.alarms.filter(a => `${a.aid} ${mspTypeName(a.type_code)} ${a.message} ${a.device_name ?? ''} ${a.device_mac ?? ''} ${a.device_ip ?? ''}`.toLowerCase().includes(search.toLowerCase()) && (!type || a.type_code === Number(type)) && (!day || mspDay(a.timestamp) === day)) ?? []
  const breakdown = mspBreakdown(view?.alarms ?? [])
  const maxPage = Math.max(0, Math.ceil(rows.length / 25) - 1)
  const shownPage = Math.min(page, maxPage)
  return <details className="rounded-lg border p-3 text-sm"><summary className="cursor-pointer py-1 font-medium">Optional MSP alarm capture</summary><div className="space-y-3 pt-3">
    <p className="text-xs text-muted-foreground">Read-only paginated MSP source for the currently paired box. A capture sends an explicit time interval and status filter to the configured MSP. No request runs until you capture. Interval and status drafts survive in-app navigation; captures must be acquired again after leaving this view.</p>
    <div className="flex flex-wrap items-end gap-2"><label>Event interval<select aria-label="MSP event interval" className="ml-2 rounded border bg-background p-1" value={period} disabled={busy} onChange={e => setPeriod(e.target.value)}><option value="24h">Last 24 hours</option><option value="7d">Last 7 days</option><option value="30d">Last 30 days</option></select></label><label>Status filter<select aria-label="MSP status filter" className="ml-2 rounded border bg-background p-1" value={state} disabled={busy} onChange={e => setState(e.target.value)}><option value="active">Active</option><option value="archived">Archived</option></select></label><Button size="sm" variant="outline" disabled={busy} onClick={() => void capture()}>{busy ? 'Capturing MSP alarms…' : 'Capture MSP alarms'}</Button></div>
    {failure ? <p role="alert" className="text-destructive">{failure}</p> : null}
    {view ? <div className="space-y-2"><p role="status">{view.traversal_complete ? 'MSP cursor traversal finished.' : `Partial MSP traversal: ${view.failure_reason}. Missing records are unknown.`} {view.alarms.length} captured · {view.pages} pages · {view.duplicate_rows} duplicate rows removed.</p><p className="break-words text-xs text-muted-foreground">Captured {view.period}, {view.state} query: {new Date(view.begin * 1000).toISOString()} inclusive to {new Date(view.end * 1000).toISOString()} exclusive. Read {view.read_at}.</p>
    <div className="grid gap-2 sm:grid-cols-2"><section className="rounded border p-2"><h3 className="font-medium">Captured rows by type</h3><p className="text-xs text-muted-foreground">Counts use this capture only.</p><div className="mt-1 flex flex-wrap gap-1">{breakdown.types.map(([code, count]) => <button type="button" key={code} aria-pressed={type === String(code)} className="max-w-full rounded border px-2 py-1 text-left text-xs [overflow-wrap:anywhere]" onClick={() => { setType(type === String(code) ? '' : String(code)); setPage(0) }}>{mspTypeName(code)}: {count}</button>)}</div></section><section className="rounded border p-2"><h3 className="font-medium">Captured event days (UTC)</h3><p className="text-xs text-muted-foreground">Observed day bins; gaps are unknown.</p><div className="mt-1 flex flex-wrap gap-1">{breakdown.days.map(([date, count]) => <button type="button" key={date} aria-pressed={day === date} className="rounded border px-2 py-1 text-xs" onClick={() => { setDay(day === date ? '' : date); setPage(0) }}>{date}: {count}</button>)}</div></section></div>
    <div className="flex flex-wrap gap-2"><label>Captured type<select aria-label="MSP captured type" className="ml-1 max-w-full rounded border bg-background p-1" value={type} onChange={e => { setType(e.target.value); setPage(0) }}><option value="">All captured types</option>{breakdown.types.map(([code]) => <option key={code} value={code}>{mspTypeName(code)}</option>)}</select></label><label>Captured UTC day<select aria-label="MSP captured UTC day" className="ml-1 rounded border bg-background p-1" value={day} onChange={e => { setDay(e.target.value); setPage(0) }}><option value="">All captured days</option>{breakdown.days.map(([date]) => <option key={date} value={date}>{date}</option>)}</select></label></div><label className="block">Search captured MSP alarms<input className="mt-1 w-full rounded border bg-background px-2 py-1" value={search} onChange={e => { setSearch(e.target.value); setPage(0) }} /></label>
    <div className="space-y-2">{rows.slice(shownPage * 25, (shownPage + 1) * 25).map(a => <details key={a.aid} className="rounded border p-2"><summary className="cursor-pointer [overflow-wrap:anywhere]">#{a.aid} · {mspTypeName(a.type_code)} ({a.type_code}) · {new Date(a.timestamp * 1000).toISOString()}</summary><div className="space-y-1 [overflow-wrap:anywhere] pt-2"><p>{a.message || 'No message reported.'}</p><p>Reported status: {a.reported_status === undefined ? 'Unreported; query filter is separate.' : a.reported_status === 1 ? 'Active' : 'Archived'}</p>{a.device_name ? <p>Device: {a.device_name}</p> : null}{a.device_mac ? <p>MAC: {a.device_mac}</p> : null}{a.device_ip ? <p>IP: {a.device_ip}</p> : null}</div></details>)}</div>{rows.length === 0 ? <p>{view.traversal_complete ? 'No matching captured rows. This is not proof that the historical period had no alarms.' : 'No rows captured for this partial traversal.'}</p> : null}<div className="flex flex-wrap items-center gap-2"><Button size="sm" variant="outline" disabled={shownPage === 0} onClick={() => setPage(shownPage - 1)}>Previous MSP page</Button><span>Page {shownPage + 1} of {maxPage + 1} · {rows.length} matching rows</span><Button size="sm" variant="outline" disabled={shownPage === maxPage} onClick={() => setPage(shownPage + 1)}>Next MSP page</Button></div></div> : null}
    <p className="text-xs text-muted-foreground">Limits: 20 pages, 10,000 rows, 30 seconds, 2 MiB per page and 16 MiB total. Cursor exhaustion is not an immutable snapshot or retention-complete period population; records can change during traversal. Event timestamps differ from archive time. Review status, AI/optimizer reasons and their denominators are not established. This capture does not change alarms or the active bell count.</p>
  </div></details>
}
