import { useEffect, useMemo, useReducer, useRef, useState } from 'react'
import { FlowHistogram } from '@/components/FlowHistogram'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import { displayedFlows, type FlowRecord } from '@/lib/flows'
import { cursorHistory, matchesSnapshot, readSnapshot, snapshotError, snapshotResourceKey, summarizeSnapshot, type SnapshotAll, type SnapshotDetail, type SnapshotMetadata, type SnapshotPage, type SnapshotQuery } from '@/lib/flow-snapshots'
import { fmtBytes } from '@/lib/format'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { eventDate } from '@/lib/upstream-events'
import { snapshotLeaseDeadline } from '@/lib/snapshot-lease'
import {
  EMPTY_SNAPSHOT_RESOURCE,
  snapshotResourceData,
  snapshotResourceReducer,
  type SnapshotResourceState,
} from '@/lib/snapshot-resource'
import { FlowDetails } from './FlowDetails'
import type { FlowsTabProps } from './FlowsTab'

type FlowSnapshotData = SnapshotPage | SnapshotAll | SnapshotDetail

export function flowSnapshotPageKey(id: string, filter = '', cursor = ''): string {
  const path = `/v1/flows/snapshots/${encodeURIComponent(id)}?${new URLSearchParams({ q: filter, cursor, limit: '25' })}`
  const expected = JSON.stringify({ mode: 'page', id, filter, cursor })
  return snapshotResourceKey(path, expected)
}

export function SnapshotFlows({ anon, timeZone, devices = [], initialDevice = '', selected, onOpen, onDevice }: FlowsTabProps) {
  const [snapshotID, setSnapshotID] = useNavigationViewState('flows.snapshot.id', '')
  const [scopeValue, setScope] = useNavigationViewState('flows.snapshot.scope', 'network')
  const [outcomeValue, setOutcome] = useNavigationViewState('flows.snapshot.outcome', 'all')
  const [device, setDevice] = useNavigationViewState('flows.snapshot.device', initialDevice.toUpperCase())
  const [minutes, setMinutes] = useNavigationViewState('flows.snapshot.minutes', '15')
  const [privateQuery, setPrivateQuery] = useNavigationViewState('flows.snapshot.query', '')
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('flows.snapshot.anonymousQuery', '')
  const [historyRaw, setHistory] = useNavigationViewState('flows.snapshot.cursors', '[]')
  const [anonPage, setAnonPage] = useNavigationViewState('flows.snapshot.anonymousPage', 0)
  const [capability, setCapability] = useState<{ available: boolean; reason: string } | null>(null)
  const [capRetry, setCapRetry] = useState(0)
  const [readRetry, setReadRetry] = useState(0)
  const [resource, dispatch] = useReducer(
    snapshotResourceReducer<FlowSnapshotData>,
    EMPTY_SNAPSHOT_RESOURCE as SnapshotResourceState<FlowSnapshotData>,
  )
  const captureController = useRef<AbortController | null>(null)
  const hydratedRef = useRef<{ key: string; retry: number } | null>(null)
  const list = useRef<HTMLDivElement>(null)
  const id = selected?.snapshotID ?? snapshotID
  const query = anon ? anonymousQuery : privateQuery
  const filter = query.trim().toLowerCase()
  const history = cursorHistory(historyRaw)
  const cursor = history.at(-1) ?? ''
  const scope = scopeValue === 'local' ? 'local' : 'network'
  const outcome = outcomeValue === 'blocked' || outcomeValue === 'observed' ? outcomeValue : 'all'
  const range = ['5', '15', '60', '360', '1440'].includes(minutes) ? minutes : '15'

  useEffect(() => () => captureController.current?.abort(), [])

  // Capability probing is independent of cached-read retries.
  useEffect(() => {
    const controller = new AbortController()
    void api('/v1/agent/flows/capabilities', { signal: controller.signal }).then(async (response) => {
      if (!response.ok) throw new Error('unavailable')
      const result = await response.json()
      if (!controller.signal.aborted) setCapability(result)
    }).catch(() => { if (!controller.signal.aborted) setCapability(null) })
    return () => controller.abort()
  }, [capRetry])

  const readMode = selected ? 'detail' : anon ? 'all' : 'page'
  const base = `/v1/flows/snapshots/${encodeURIComponent(id)}`
  const requestPath = !id ? '' : selected ? `${base}/records/${encodeURIComponent(selected.id)}` : anon ? `${base}/all` : `${base}?${new URLSearchParams({ q: filter, cursor, limit: '25' })}`
  const expectedRead = JSON.stringify(selected
    ? { mode: 'detail', id, recordID: selected.id, query: { scope: selected.scope, outcome: selected.outcome, device: selected.device, begin: selected.begin, end: selected.end } }
    : readMode === 'all' ? { mode: 'all', id } : { mode: 'page', id, filter, cursor })
  const resourceKey = snapshotResourceKey(requestPath, expectedRead)

  useEffect(() => {
    if (!requestPath) return
    // Skip duplicate fetch when page 1 was hydrated directly from capture().
    if (hydratedRef.current && hydratedRef.current.key === resourceKey && hydratedRef.current.retry === readRetry) {
      hydratedRef.current = null
      return
    }
    const controller = new AbortController()
    void (async () => {
      await Promise.resolve()
      if (controller.signal.aborted) return
      dispatch({ type: 'LOAD_START', key: resourceKey })
      try {
        const requestStarted = performance.now()
        const result = await readSnapshot<FlowSnapshotData>(requestPath, controller.signal, JSON.parse(expectedRead) as Parameters<typeof readSnapshot>[2])
        if (!controller.signal.aborted) {
          const deadline = snapshotLeaseDeadline(result.snapshot.expires_in_ms, requestStarted)
          if (deadline !== null && deadline <= performance.now()) {
            dispatch({ type: 'LOAD_ERROR', key: resourceKey, message: snapshotError('snapshot-expired') })
          } else {
            dispatch({ type: 'LOAD_SUCCESS', key: resourceKey, data: result, deadline })
          }
        }
      } catch (err) {
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_ERROR', key: resourceKey, message: err instanceof Error ? err.message : 'Snapshot unavailable.' })
        }
      }
    })()
    return () => controller.abort()
  }, [requestPath, readRetry, expectedRead, resourceKey])

  useEffect(() => {
    if (resource.status !== 'ready' || resource.deadline == null) return
    const { key, deadline } = resource
    const timer = window.setTimeout(() => {
      dispatch({ type: 'EXPIRE', key, message: snapshotError('snapshot-expired') })
    }, Math.max(0, deadline - performance.now()))
    return () => window.clearTimeout(timer)
  }, [resource])

  const capturing = resource.status === 'capturing'
  const matchesKey = 'key' in resource && resource.key === resourceKey
  const { data: activeData, deadline: activeDeadline } = snapshotResourceData(resource, resourceKey)
  const page = readMode === 'page' ? activeData as SnapshotPage | undefined : undefined
  const all = readMode === 'all' ? activeData as SnapshotAll | undefined : undefined
  const detail = readMode === 'detail' ? activeData as SnapshotDetail | undefined : undefined
  const busy = !!requestPath && (!matchesKey ? resource.status !== 'capturing' : resource.status === 'loading')
  const captureError = resource.status === 'error' && resource.source === 'capture' ? resource.message : ''
  const readError =
    matchesKey && (resource.status === 'expired' || (resource.status === 'error' && resource.source === 'read'))
      ? resource.message
      : ''
  const error = captureError || readError
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('flows.snapshot.returnFocus', !selected, !busy && (!!activeData || !!error))
  const heading = useRecordHeadingFocus(selected?.id)
  const metadata: SnapshotMetadata | undefined = selected ? detail?.snapshot : anon ? all?.snapshot : page?.snapshot

  const anonymousRows = useMemo(() => displayedFlows(all?.records ?? [], anon).filter((row) => matchesSnapshot(row, query)), [all, anon, query])
  const summary = anon && all ? summarizeSnapshot(anonymousRows, all.snapshot.query.outcome) : page?.summary
  const pages = Math.max(1, Math.ceil((summary?.rows ?? 0) / 25))
  const activeAnonPage = Math.max(0, Math.min(anonPage, pages - 1))
  const rows = anon ? anonymousRows.slice(activeAnonPage * 25, (activeAnonPage + 1) * 25) : page?.records ?? []
  const displayedDetail = detail ? displayedFlows([detail.record], anon)[0] : undefined
  const date = (timestamp: number) => eventDate(anon ? anon.shiftTS(timestamp) : timestamp, timeZone)
  const resetPages = () => { setHistory('[]'); setAnonPage(0) }
  const search = (value: string) => { (anon ? setAnonymousQuery : setPrivateQuery)(value); resetPages() }

  const capture = async () => {
    captureController.current?.abort()
    const controller = new AbortController()
    captureController.current = controller
    const end = Date.now()
    const q: SnapshotQuery = { scope, outcome, device: device.toUpperCase(), begin: end - Number(range) * 60000, end }
    dispatch({ type: 'CAPTURE_START', key: resourceKey })
    try {
      const requestStarted = performance.now()
      const result = await readSnapshot<SnapshotPage>(`/v1/agent/flows/snapshot?${new URLSearchParams({ ...q, begin: String(q.begin), end: String(q.end) })}`, controller.signal, { mode: 'page', query: q })
      if (!controller.signal.aborted) {
        const deadline = snapshotLeaseDeadline(result.snapshot.expires_in_ms, requestStarted)
        if (deadline !== null && deadline <= performance.now()) throw new Error(snapshotError('snapshot-expired'))
        resetPages()
        setPrivateQuery('')
        setAnonymousQuery('')
        if (!anon) {
          const nextKey = flowSnapshotPageKey(result.snapshot.id)
          hydratedRef.current = { key: nextKey, retry: readRetry }
          dispatch({ type: 'CAPTURE_HYDRATE', key: nextKey, data: result, deadline })
        } else {
          dispatch({ type: 'CAPTURE_DONE_NO_HYDRATE' })
        }
        setSnapshotID(result.snapshot.id)
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        dispatch({ type: 'CAPTURE_ERROR', key: resourceKey, message: err instanceof Error ? err.message : 'Capture unavailable.' })
      }
    }
  }

  const changed = metadata && (metadata.query.scope !== scope || metadata.query.outcome !== outcome || (metadata.query.device ?? '') !== device.toUpperCase() || metadata.query.end - metadata.query.begin !== Number(range) * 60000)
  const pageNumber = anon ? activeAnonPage : history.length
  const changePage = (next: boolean) => {
    if (anon) setAnonPage(activeAnonPage + (next ? 1 : -1))
    else if (next && page?.next_cursor) setHistory(JSON.stringify([...history, page.next_cursor]))
    else if (!next) setHistory(JSON.stringify(history.slice(0, -1)))
    list.current?.scrollIntoView({ block: 'start' })
  }

  return <div ref={container} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={selected ? -1 : undefined} className="text-lg font-semibold">{selected ? 'Flow observation' : 'Flows'}</h1>{!selected ? <Button size="sm" variant="secondary" disabled={capturing || busy || !capability?.available} onClick={() => void capture()}>{capturing ? 'Capturing…' : 'Capture snapshot'}</Button> : null}</div>
    {!selected ? <>
      <p className="text-xs text-muted-foreground">Capture retained router observations once, then search and page the same frozen set. Captures expire after 10 minutes idle and may be evicted sooner. Upload and download are relative to the listed device.</p>
      {capability?.available ? null : <p role="status" className="text-sm text-muted-foreground">{capability?.reason === 'agent-upgrade-required' ? 'This agent needs the retained snapshot capability. Existing router reads remain available in the source selector.' : capability?.reason === 'agent-offline' ? 'The agent is offline. Existing snapshots may still be readable.' : 'Snapshot capability could not be confirmed.'} <button className="underline" onClick={() => setCapRetry((value) => value + 1)}>Check again</button></p>}
      <div className="flex flex-wrap gap-2">
        <select aria-label="Snapshot scope" disabled={capturing} className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={scope} onChange={(e) => setScope(e.target.value)}><option value="network">Network</option><option value="local">Router-observed local</option></select>
        <select aria-label="Snapshot window" disabled={capturing} className="rounded-md border bg-background px-2 py-1 text-xs" value={range} onChange={(e) => setMinutes(e.target.value)}><option value="5">Past 5 minutes</option><option value="15">Past 15 minutes</option><option value="60">Past hour</option><option value="360">Past 6 hours</option><option value="1440">Past 24 hours</option></select>
        <select aria-label="Snapshot outcome" disabled={capturing} className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={outcome} onChange={(e) => setOutcome(e.target.value)}><option value="all">All observations</option><option value="observed">Observed connections</option><option value="blocked">Blocked observations</option></select>
        <select aria-label="Snapshot device" disabled={capturing} className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={device} onChange={(e) => setDevice(e.target.value)}><option value="">All devices</option>{device && !devices.some((entry) => entry.mac.toUpperCase() === device.toUpperCase()) ? <option value={device}>{anon ? 'Selected device' : device}</option> : null}{devices.map((entry) => <option key={entry.mac} value={entry.mac.toUpperCase()}>{anon ? anon.entityName(entry.mac, 'device', entry.name || entry.mac) : entry.name || entry.mac}</option>)}</select>
      </div>
      {changed ? <p className="text-xs text-muted-foreground">Capture again to apply the changed window, device, scope or outcome. The displayed snapshot keeps its original selection.</p> : null}
      {id ? <Input aria-label="Search captured flows" placeholder="Search captured flows" className="h-8 min-w-0 max-w-sm text-sm" value={query} maxLength={256} onChange={(e) => search(e.target.value)} /> : <p className="text-sm text-muted-foreground">Choose a window and capture a snapshot to begin.</p>}
    </> : null}
    {error ? <p role="status" className="text-sm text-destructive">{error} {captureError && !selected ? <button className="underline" disabled={capturing || !capability?.available} onClick={() => void capture()}>Retry capture</button> : <button className="underline" onClick={() => setReadRetry((value) => value + 1)}>Retry cached read</button>}</p> : null}
    {busy ? activeData ? <p role="status" className="text-sm text-muted-foreground">Refreshing cached snapshot; showing the previous response.</p> : <ContentSkeleton label="Loading frozen snapshot" /> : null}
    {activeData && activeDeadline === null ? <p role="status" className="text-xs text-muted-foreground">This server does not report a local lease duration. Expiry cannot be verified here; subsequent reads check server availability.</p> : null}
    {metadata ? <>
      <p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">Captured {date(metadata.captured_at / 1000)} · {timeZone || 'UTC'} · {metadata.query.scope === 'local' ? 'Router-observed local' : 'Network'} · {metadata.query.outcome} · {metadata.query.device ? anon ? 'Selected device' : metadata.query.device : 'All devices'}<br />Window {date(metadata.query.begin / 1000)} – {date(metadata.query.end / 1000)}</p>
      <details className="text-xs text-muted-foreground"><summary className="cursor-pointer">Retained global feeds · {metadata.total_records} captured records</summary><p className="pt-1">The capture includes every retained member in this window from the selected feeds, within a limit of 10,000 raw records and 8 MiB. A capture exceeding either limit fails without partial results. Collection settings, retention and router visibility can omit traffic. Switched LAN traffic may never reach the router. Timestamps describe the latest source update, not connection start. Counts describe records, which may summarize multiple connections; unknown byte counters remain unavailable. Empty results do not prove no traffic occurred.</p>{metadata.feeds.map((feed) => <p className="pt-1" key={feed.outcome}>{feed.outcome}: {feed.window_count} window members · {feed.retained} retained{feed.oldest != null ? ` · oldest retained update ${date(feed.oldest)}` : ''}</p>)}</details>
    </> : null}
    {selected ? displayedDetail && metadata ? <><FlowDetails record={displayedDetail} scope={metadata.query.scope} timeZone={timeZone} />{detail?.record.device && devices.some((entry) => entry.mac.toUpperCase() === detail.record.device?.toUpperCase()) && onDevice ? <Button size="sm" variant="secondary" onClick={() => onDevice(detail.record.device!, 'Device')}>Open device</Button> : null}</> : null : summary && metadata ? <>
      <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-muted-foreground"><span>{summary.rows} matching captured records</span><span>{summary.blocked} blocked{summary.blocked_percent != null ? ` · ${summary.blocked_percent.toFixed(1)}% of matching records` : ''}</span><span>Upload {fmtBytes(summary.upload)} · {summary.upload_rows} rows with counters</span><span>Download {fmtBytes(summary.download)} · {summary.download_rows} rows with counters</span></div>
      <FlowHistogram bins={summary.histogram} timeZone={timeZone} coverage="Matching captured records" stateKey="flows.snapshot.histogram" countLabel="Matching captured flow records by hour" />
      <Card ref={list} className="min-w-0 gap-0 py-0"><CardContent className="px-0">{rows.length ? <ul className="divide-y">{rows.map((row: FlowRecord) => <li key={row.id}><button type="button" data-record-focus={row.id} className="grid w-full min-w-0 gap-1 px-4 py-3 text-left text-sm hover:bg-muted/40 sm:grid-cols-[minmax(0,1fr)_auto]" onClick={() => { remember(row.id); onOpen({ provider: 'agent-snapshot', snapshotID: metadata.id, id: row.id, ...metadata.query, device: metadata.query.device ?? '' }) }}><span className="min-w-0 [overflow-wrap:anywhere]">{row.device_ip || row.device || 'Unknown device'} <span className="text-muted-foreground">↔</span> {row.peer_name || row.peer || 'Unknown peer'}</span><span className="text-xs text-muted-foreground">{anon ? eventDate(row.timestamp, timeZone) : date(row.timestamp)}</span><span className="text-xs text-muted-foreground">{row.outcome === 'blocked' ? 'Blocked' : 'Observed'}{row.protocol ? ` · ${row.protocol}` : ''} · ↑ {fmtBytes(row.upload)} · ↓ {fmtBytes(row.download)}</span></button></li>)}</ul> : <p className="px-4 py-4 text-sm text-muted-foreground">{filter ? 'No matching captured records.' : 'No retained observations in this captured window.'}</p>}<div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={pageNumber === 0} onClick={() => changePage(false)}>Previous</Button><span>Page {pageNumber + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={anon ? activeAnonPage + 1 >= pages : !page?.next_cursor} onClick={() => changePage(true)}>Next</Button></div></CardContent></Card>
    </> : null}
  </div>
}
