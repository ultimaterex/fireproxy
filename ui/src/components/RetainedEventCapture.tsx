import { CapturedSourceBinding } from '@/components/CapturedSourceBinding'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SourceIdentityComparison } from '@/components/SourceIdentityComparison'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import { alarmZone } from '@/lib/alarm-summary'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { snapshotLeaseDeadline } from '@/lib/snapshot-lease'
import { eventDate, eventOutcome } from '@/lib/upstream-events'
import { eventCaptureError, eventCaptureResourceKey, eventCursorHistory, isEventCaptureCapabilities, isEventCaptureDetail, isEventCapturePage, savedEventCaptureQuery, type EventCaptureCapabilities, type EventCaptureDetail, type EventCaptureMetadata, type EventCapturePage, type EventCaptureQuery, type FrozenEvent } from '@/lib/event-snapshots'

// Only locally mapped errors can reach the page. JSON parsing and transport
// failures may include source bytes or URLs and are always rendered generically.
class EventCaptureReadError extends Error {}
function captureReadMessage(error: unknown): string {
  return error instanceof EventCaptureReadError ? error.message : eventCaptureError(null)
}

export function RetainedEventCapture({ anon, timeZone, onHistory, onAgent }: { anon: Anon | null; timeZone?: string; onHistory: () => void; onAgent: () => void }) {
  if (anon) return <p className="text-sm text-muted-foreground">Retained event capture and private event identities are unavailable in anonymity mode. No retained event read is requested.</p>
  return <PrivateRetainedEventCapture timeZone={timeZone} onHistory={onHistory} onAgent={onAgent} />
}
export function FrozenEventCoverage({ snapshot, timeZone }: { snapshot: EventCaptureMetadata; timeZone?: string }) {
  return <div className="space-y-1 text-xs text-muted-foreground"><CapturedSourceBinding binding={snapshot.capture_binding} /><p>{snapshot.window_count} retained members read atomically · {snapshot.total_records} visible events · {snapshot.excluded_hidden} source-hidden activities excluded.</p><p>Captured {eventDate(snapshot.captured_at / 1000, timeZone)} · {snapshot.query.source === 'system' ? 'Router system events' : 'Router user activities'} · {snapshot.query.scope === 'retained' ? 'All currently retained members' : 'Selected indexed-time window'}.</p><details><summary className="min-h-6 cursor-pointer py-1">Frozen retained coverage</summary><div className="space-y-1 pt-1"><p>Counts, boundaries and source members were read together without live offset paging. This resolves the captured retained selection, including equal timestamps; it does not reconstruct expired or deleted events, source write failures, or actions collapsed by source identity.</p><p>Source retains {snapshot.retained_count} members, indexed from {eventDate(snapshot.oldest, timeZone)} to {eventDate(snapshot.newest, timeZone)}. These are observed boundaries, not configured retention promises.</p><p>Rows and time windows use the source index time. A different payload-reported time appears separately in detail. Activity captures apply the router's hidden-action rules after the full acquisition. Filtering and paging use this fixed capture; they do not read newer source records.</p></div></details></div>
}
export function FrozenEventDetails({ event, timeZone }: { event: FrozenEvent; timeZone?: string }) {
  const fields = [['Indexed time', eventDate(event.timestamp, timeZone)], ...(event.reported_timestamp !== undefined ? [['Payload-reported time', eventDate(event.reported_timestamp, timeZone)]] : []), ['Category', event.category], ['Type', event.kind], ['Object', event.target || 'Unknown'], ['Actor', event.actor || 'Unknown'], ['Reported outcome', eventOutcome(event)]]
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><dl className="divide-y">{fields.map(([label, value]) => <div key={label} className="grid gap-1 px-4 py-3 text-sm sm:grid-cols-[10rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{value}</dd></div>)}</dl></CardContent></Card>
}
function PrivateRetainedEventCapture({ timeZone, onHistory, onAgent }: { timeZone?: string; onHistory: () => void; onAgent: () => void }) {
  const zone = alarmZone(timeZone)
  const [source, setSource] = useNavigationViewState('events.capture.source', 'system')
  const [scope, setScope] = useNavigationViewState('events.capture.scope', 'retained')
  const [hours, setHours] = useNavigationViewState('events.capture.hours', '24')
  const [id, setID] = useNavigationViewState('events.capture.id', '')
  const [savedQuery, setSavedQuery] = useNavigationViewState('events.capture.query', '')
  const [filter, setFilter] = useNavigationViewState('events.capture.filter', '')
  const [historyRaw, setHistory] = useNavigationViewState('events.capture.cursors', '[]')
  const [selected, setSelected] = useNavigationViewState('events.capture.selected', '')
  const [capability, setCapability] = useState<EventCaptureCapabilities | null>(null)
  const [capRetry, setCapRetry] = useState(0)
  const [resource, setResource] = useState<{ key: string; data?: EventCapturePage | EventCaptureDetail; deadline?: number | null; loading?: boolean; error?: string }>({ key: '' })
  const [capturing, setCapturing] = useState(false)
  const [captureFailure, setCaptureFailure] = useState('')
  const captureRequest = useRef<AbortController | null>(null)
  const history = eventCursorHistory(historyRaw), cursor = history.at(-1) ?? '', normalizedFilter = filter.trim().toLowerCase()
  const query = savedEventCaptureQuery(savedQuery)
  const base = `/v1/event-snapshots/${encodeURIComponent(id)}`
  const path = !id || !query ? '' : selected ? `${base}/records/${encodeURIComponent(selected)}` : `${base}/page?${new URLSearchParams({ q: normalizedFilter, cursor, limit: '25' })}`
  const heading = useRecordHeadingFocus(selected)
  const resourceKey = eventCaptureResourceKey(path, savedQuery, history.length * 25)
  const current = resource.key === resourceKey ? resource : { key: resourceKey, loading: !!path, deadline: null }
  const page = !selected ? current.data as EventCapturePage | undefined : undefined
  const detail = selected ? current.data as EventCaptureDetail | undefined : undefined
  const metadata = current.data?.snapshot
  const { container: list, remember } = useRecordReturnFocus<HTMLUListElement>('events.capture.returnFocus', !selected, !!page && !current.loading)
  useEffect(() => () => captureRequest.current?.abort(), [])
  useEffect(() => {
    const controller = new AbortController()
    void api('/v1/event-snapshots/capabilities', { signal: controller.signal }).then(async response => {
      if (!response.ok) throw Error('unavailable')
      const value: unknown = await response.json()
      if (!isEventCaptureCapabilities(value)) throw Error('invalid capability')
      if (!controller.signal.aborted) setCapability(value)
    }).catch(() => { if (!controller.signal.aborted) setCapability(null) })
    return () => controller.abort()
  }, [capRetry])
  useEffect(() => {
    if (!path) return
    const expectedQuery = savedEventCaptureQuery(savedQuery)
    if (!expectedQuery) return
    const controller = new AbortController()
    void (async () => {
      try {
        const started = performance.now()
        const response = await api(path, { signal: controller.signal })
        const value: unknown = await response.json()
        if (!response.ok) throw new EventCaptureReadError(eventCaptureError(value && typeof value === 'object' ? (value as { error?: unknown }).error : null))
        const valid = selected ? isEventCaptureDetail(value, expectedQuery, id, selected) : isEventCapturePage(value, expectedQuery, { id, filter: normalizedFilter, cursor, offset: history.length * 25 })
        if (!valid) throw new EventCaptureReadError(eventCaptureError(null))
        if (!controller.signal.aborted) {
          const data = value as EventCapturePage | EventCaptureDetail
          const deadline = snapshotLeaseDeadline(data.snapshot.expires_in_ms, started)
          if (deadline !== null && deadline <= performance.now()) throw new EventCaptureReadError(eventCaptureError('snapshot-expired'))
          setResource({ key: resourceKey, data, deadline })
        }
      } catch (error) { if (!controller.signal.aborted) setResource({ key: resourceKey, error: captureReadMessage(error) }) }
    })()
    return () => controller.abort()
  }, [path, resourceKey, savedQuery, selected, id, normalizedFilter, cursor, history.length])
  useEffect(() => {
    if (!resource.data || resource.deadline == null) return
    const timer = window.setTimeout(() => setResource(previous => previous === resource ? { key: resource.key, error: eventCaptureError('snapshot-expired') } : previous), Math.max(0, resource.deadline - performance.now()))
    return () => window.clearTimeout(timer)
  }, [resource])
  const capture = async () => {
    if (captureRequest.current || !capability?.available) return
    const controller = new AbortController(); captureRequest.current = controller
    setCapturing(true); setCaptureFailure('')
    const end = Date.now(), nextQuery: EventCaptureQuery = scope === 'window' ? { source: source === 'activity' ? 'activity' : 'system', scope: 'window', begin: end - Number(hours) * 3600000, end } : { source: source === 'activity' ? 'activity' : 'system', scope: 'retained' }
    try {
      const parameters = new URLSearchParams({ source: nextQuery.source, scope: nextQuery.scope, ...(nextQuery.scope === 'window' ? { begin: String(nextQuery.begin), end: String(nextQuery.end) } : {}) })
      const started = performance.now()
      const response = await api(`/v1/event-snapshots/capture?${parameters}`, { signal: controller.signal })
      const value: unknown = await response.json()
      if (!response.ok) throw new EventCaptureReadError(eventCaptureError(value && typeof value === 'object' ? (value as { error?: unknown }).error : null))
      if (!isEventCapturePage(value, nextQuery)) throw new EventCaptureReadError(eventCaptureError(null))
      const deadline = snapshotLeaseDeadline(value.snapshot.expires_in_ms, started)
      if (deadline !== null && deadline <= performance.now()) throw new EventCaptureReadError(eventCaptureError('snapshot-expired'))
      if (!controller.signal.aborted) { setFilter(''); setHistory('[]'); setSelected(''); setSavedQuery(JSON.stringify(nextQuery)); setID(value.snapshot.id) }
    } catch (error) { if (!controller.signal.aborted) setCaptureFailure(captureReadMessage(error)) }
    finally { if (!controller.signal.aborted) { captureRequest.current = null; setCapturing(false) } }
  }
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={selected ? -1 : undefined} className="text-lg font-semibold outline-none">{selected ? 'Captured event' : 'Retained router events'}</h1><div className="flex flex-wrap gap-2"><Button size="sm" variant="ghost" onClick={onHistory}>FireProxy History</Button><Button size="sm" variant="ghost" onClick={onAgent}>Agent log</Button></div></div>
    <p className="text-xs text-muted-foreground">A read-only agent capture freezes the complete bounded retained selection. Opening this reader checks capability only; acquiring source events requires an explicit capture.</p>
    <SourceIdentityComparison />
    <fieldset disabled={capturing} className="flex flex-wrap items-end gap-3">
      <label className="space-y-1 text-sm"><span>Next capture source</span><select aria-label="Retained event source" className="block min-h-9 max-w-full rounded-md border bg-background px-2" value={source} onChange={event => setSource(event.target.value)}><option value="system">Router system events</option><option value="activity">Router user activities</option></select></label>
      <label className="space-y-1 text-sm"><span>Acquisition scope</span><select aria-label="Retained event scope" className="block min-h-9 rounded-md border bg-background px-2" value={scope} onChange={event => setScope(event.target.value)}><option value="retained">All currently retained members</option><option value="window">Indexed-time window</option></select></label>
      {scope === 'window' ? <label className="space-y-1 text-sm"><span>Window ending at capture</span><select aria-label="Retained event window" className="block min-h-9 rounded-md border bg-background px-2" value={hours} onChange={event => setHours(event.target.value)}>{[['1', '1 hour'], ['24', '24 hours'], ['168', '7 days'], ['720', '30 days']].map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label> : null}
      <Button size="sm" disabled={capturing || !capability?.available} onClick={() => void capture()}>{capturing ? 'Capturing events…' : 'Capture retained events'}</Button>
    </fieldset>
    {!capability?.available ? <div className="flex flex-wrap items-center gap-2"><p role="status" className="text-xs text-muted-foreground">{capability ? eventCaptureError(capability.reason) : 'Retained capture capability is not established.'}</p><Button size="sm" variant="ghost" onClick={() => setCapRetry(value => value + 1)}>Recheck capture capability</Button></div> : <p className="text-xs text-muted-foreground">Up to {capability.max_records.toLocaleString()} members and a bounded byte budget per capture; overflow and read errors fail explicitly. Capture idle lease: {capability.idle_ttl_seconds / 60} minutes.</p>}
    {captureFailure ? <p role="status" className="text-sm text-destructive">{captureFailure}{metadata ? ' Showing the previous capture.' : ''}</p> : null}
    {capturing && metadata ? <p role="status" className="text-xs text-muted-foreground">Acquiring a newer capture; showing the previous capture.</p> : null}
    {current.error ? <p role="status" className="text-sm text-destructive">{current.error}</p> : null}
    {current.loading ? <ContentSkeleton label="Loading frozen events" rows={3} /> : null}
    {metadata && current.deadline == null ? <p role="status" className="text-xs text-muted-foreground">This server does not report a relative lease. Local expiry cannot be determined; the next read checks availability with the server.</p> : null}
    {metadata ? <FrozenEventCoverage snapshot={metadata} timeZone={zone} /> : !path && !capturing ? <p className="text-sm text-muted-foreground">No retained event capture acquired.</p> : null}
    {selected ? <><Button size="sm" variant="secondary" onClick={() => setSelected('')}>Back to frozen events</Button>{detail ? <FrozenEventDetails event={detail.record} timeZone={zone} /> : null}</> : page ? <>
      <Input aria-label="Search frozen events" placeholder="Search frozen events" className="h-9 max-w-sm" value={filter} onChange={event => { setFilter(event.target.value); setHistory('[]') }} />
      <p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{page.summary.rows} matching · {page.snapshot.total_records} visible in this capture. {page.summary.kinds.slice(0, 8).map(row => `${row.kind}: ${row.count}`).join(' · ')}{page.summary.kinds.length > 8 ? ` · ${page.summary.kinds.length - 8} additional types not listed` : ''}</p>
      <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">{page.records.length ? <ul ref={list} className="divide-y">{page.records.map(row => <li key={row.id}><button type="button" data-record-focus={row.id} className="grid w-full min-w-0 gap-1 px-4 py-3 text-left text-sm hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring sm:grid-cols-[minmax(0,1fr)_auto]" onClick={() => { remember(row.id); setSelected(row.id) }}><span className="min-w-0 [overflow-wrap:anywhere]"><span className="font-medium">{row.kind}</span>{row.target ? <span className="ml-3 text-muted-foreground">{row.target}</span> : null}</span><span className="text-xs text-muted-foreground">{eventDate(row.timestamp, zone)}</span><span className="text-xs text-muted-foreground">{row.actor || 'Unknown actor'} · {eventOutcome(row)}</span></button></li>)}</ul> : <p className="px-4 py-4 text-sm text-muted-foreground">{normalizedFilter ? 'No matching frozen events.' : page.snapshot.excluded_hidden ? 'No visible events; all acquired members were excluded by source hidden-action rules.' : 'No retained members in the captured selection.'}</p>}<div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={!history.length || current.loading} onClick={() => setHistory(JSON.stringify(history.slice(0, -1)))}>Previous frozen page</Button><span>Page {history.length + 1} · fixed capture</span><Button size="sm" variant="ghost" disabled={!page.next_cursor || current.loading} onClick={() => { if (page.next_cursor) setHistory(JSON.stringify([...history, page.next_cursor])) }}>Next frozen page</Button></div></CardContent></Card>
    </> : null}
  </div>
}
