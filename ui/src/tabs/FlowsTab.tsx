import { useEffect, useMemo, useRef, useState } from 'react'
import { FlowHistogram } from '@/components/FlowHistogram'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { fmtBytes } from '@/lib/format'
import { isFlowView, displayedFlows, flowHistogram, flowSampleTotals, type FlowSelection, type FlowView } from '@/lib/flows'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { eventDate } from '@/lib/upstream-events'

import { FlowDetails } from './FlowDetails'
import { SnapshotFlows } from './SnapshotFlows'

type FlowDevice = { mac: string; name?: string }

export type FlowsTabProps = {
  anon: Anon | null; timeZone?: string; devices?: FlowDevice[]; initialDevice?: string; selected?: FlowSelection
  onOpen: (selection: FlowSelection) => void; onDevice?: (mac: string, label: string) => void
}

export function FlowsTab(props: FlowsTabProps) {
  const [source, setSource] = useNavigationViewState('flows.source', 'legacy')
  const snapshot = props.selected ? props.selected.provider === 'agent-snapshot' : source === 'snapshot'
  return <div className="space-y-3">
    {!props.selected ? <label className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">Observation source<select aria-label="Flow observation source" className="max-w-full rounded-md border bg-background px-2 py-1" value={snapshot ? 'snapshot' : 'legacy'} onChange={e => setSource(e.target.value)}><option value="legacy">Paired router · returned records</option><option value="snapshot">Agent · retained snapshot</option></select></label> : null}
    {snapshot ? <SnapshotFlows {...props} /> : <LegacyFlows {...props} />}
  </div>
}

function LegacyFlows({ anon, timeZone, devices = [], initialDevice = '', selected, onOpen, onDevice }: FlowsTabProps) {
  const [savedScope, setScope] = useNavigationViewState('flows.scope', 'network')
  const [savedOutcome, setOutcome] = useNavigationViewState('flows.outcome', 'all')
  const [savedDevice, setDevice] = useNavigationViewState('flows.device', initialDevice)
  const [hours, setHours] = useNavigationViewState('flows.hours', '24')
  const [savedEnd, setEnd] = useNavigationViewState('flows.end', () => Date.now())
  const [privateQuery, setPrivateQuery] = useNavigationViewState('flows.query', '')
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('flows.anonymousQuery', '')
  const query = anon ? anonymousQuery : privateQuery
  const setQuery = anon ? setAnonymousQuery : setPrivateQuery
  const [page, setPage] = useNavigationViewState('flows.page', 0)
  useEffect(() => { setEnd(value => value) }, [setEnd])
  const scope = selected?.scope ?? (savedScope === 'local' ? 'local' : 'network')
  const outcome = selected?.outcome ?? (savedOutcome === 'blocked' || savedOutcome === 'observed' ? savedOutcome : 'all')
  const device = (selected?.device ?? savedDevice).toUpperCase()
  const range = ['1', '6', '24'].includes(hours) ? hours : '24'
  const end = selected?.end ?? savedEnd
  const begin = selected?.begin ?? end - Number(range) * 3600000
  const [view, setView] = useState<FlowView | null>(null)
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [retry, setRetry] = useState(0)
  const list = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      setBusy(true); setError(false); setUnsupported(false)
      try {
        const response = await api(`/v1/fw-app/flows?${new URLSearchParams({ scope, outcome, device, begin: String(begin), end: String(end) })}`, { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isFlowView(next, { scope, outcome, device, begin, end })) throw new Error('invalid flow response')
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setError(true) }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [scope, outcome, device, begin, end, retry])
  const sameSelection = view?.scope === scope && view.outcome === outcome && (view.device || '') === device
  const exact = sameSelection && view.begin === begin && view.end === end ? view : null
  const current = exact ?? (!selected && sameSelection && view.end - view.begin === end - begin ? view : null)
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('flows.returnFocus', !selected, !busy && (!!current || error || unsupported))
  const detailHeading = useRecordHeadingFocus(selected?.id)
  const rows = useMemo(() => displayedFlows(current?.records ?? [], anon), [current, anon])
  const filtered = useMemo(() => rows.filter(row => !query.trim() || [row.device, row.device_ip, row.peer, row.peer_name, row.protocol, row.reason, row.rule].some(value => value?.toLowerCase().includes(query.trim().toLowerCase()))), [rows, query])
  const totals = useMemo(() => flowSampleTotals(filtered), [filtered])
  const histogram = useMemo(() => flowHistogram(filtered), [filtered])
  const pages = Math.max(1, Math.ceil(filtered.length / 25))
  const activePage = Math.max(0, Math.min(page, pages - 1))
  const detail = selected ? rows.find(row => row.id === selected.id) : undefined
  const rawDetail = selected ? current?.records.find(row => row.id === selected.id) : undefined
  const labelDevice = (entry: FlowDevice) => anon ? anon.entityName(entry.mac, 'device', entry.name || entry.mac) : entry.name || entry.mac
  const changePage = (next: number) => { setPage(next); list.current?.scrollIntoView({ block: 'start' }) }
  if (selected) return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={detailHeading} tabIndex={-1} className="text-lg font-semibold">Flow observation</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => setRetry(value => value + 1)}>Reload observation</Button></div>
    {busy && detail ? <p role="status" className="text-sm text-muted-foreground">Refreshing flow; showing the previous response.</p> : null}
    {unsupported && detail ? <p role="status" className="text-sm text-muted-foreground">Flow reads are unavailable on this server; showing the previous response.</p> : null}
    {error ? <p role="status" className="text-sm text-destructive">Flow could not be refreshed{detail ? '; showing the previous response.' : '.'}</p> : null}
    {busy && !detail ? <ContentSkeleton label="Loading flow" rows={3} /> : detail ? <FlowDetails record={detail} scope={scope} timeZone={timeZone} /> : <p className="text-sm text-muted-foreground">{unsupported ? 'Flow reads are unavailable on this server.' : 'Flow is unavailable in the returned source window.'}</p>}
    {rawDetail?.device && devices.some(entry => entry.mac.toUpperCase() === rawDetail.device?.toUpperCase()) && onDevice ? <Button size="sm" variant="secondary" onClick={() => onDevice(rawDetail.device!, 'Device')}>Open device</Button> : null}
    {error || unsupported ? <Button size="sm" variant="secondary" disabled={busy} onClick={() => setRetry(value => value + 1)}>Retry</Button> : null}
  </div>
  return <div ref={container} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 className="text-lg font-semibold">Flows</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => { setEnd(Date.now()); setPage(0); setRetry(value => value + 1) }}>Refresh</Button></div>
    <div role="group" aria-label="Flow scope" className="flex flex-wrap gap-2">{[['network', 'Network'], ['local', 'Local']].map(([value, label]) => <Button key={value} size="sm" variant={scope === value ? 'secondary' : 'ghost'} aria-pressed={scope === value} onClick={() => { setScope(value!); setPage(0) }}>{label}</Button>)}</div>
    <p className="text-xs text-muted-foreground">{scope === 'local' ? 'Router-observed local traffic. Switched LAN traffic may not reach the router.' : 'Non-local connection and blocked audit observations reported by the router.'} Upload and download are relative to the listed device.</p>
    <div className="flex flex-wrap gap-2">
      <Input aria-label="Search returned flows" placeholder="Search returned flows" className="h-8 min-w-0 max-w-sm text-sm" value={query} onChange={e => { setQuery(e.target.value); setPage(0) }} />
      <select aria-label="Flow time range" className="rounded-md border bg-background px-2 py-1 text-xs" value={range} onChange={e => { setHours(e.target.value); setPage(0) }}><option value="1">Past hour</option><option value="6">Past 6 hours</option><option value="24">Past 24 hours</option></select>
      <select aria-label="Flow outcome" className="rounded-md border bg-background px-2 py-1 text-xs" value={outcome} onChange={e => { setOutcome(e.target.value); setPage(0) }}><option value="all">All observations</option><option value="observed">Observed connections</option><option value="blocked">Blocked observations</option></select>
      <select aria-label="Flow device" className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={device} onChange={e => { setDevice(e.target.value); setPage(0) }}><option value="">All devices</option>{device && !devices.some(entry => entry.mac.toUpperCase() === device.toUpperCase()) ? <option value={device}>{anon ? 'Selected device' : device}</option> : null}{devices.map(entry => <option key={entry.mac} value={entry.mac.toUpperCase()}>{labelDevice(entry)}</option>)}</select>
      {query ? <Button size="sm" variant="ghost" onClick={() => { setQuery(''); setPage(0) }}>Clear search</Button> : null}
    </div>
    <details className="text-xs text-muted-foreground"><summary className="cursor-pointer">Returned observations only · up to 500 per read</summary><p className="pt-1">Retention, audit tracking and timestamp-based source limits can omit records. Device, scope, outcome and time filters query the source; search and pagination cover returned records. Counts and bytes below are not network-wide aggregates. Empty results do not prove no traffic occurred.</p></details>
    <p className="text-xs text-muted-foreground">Window ends {eventDate(anon ? anon.shiftTS((current?.end ?? end) / 1000) : (current?.end ?? end) / 1000, timeZone)} · {timeZone || 'UTC'}{busy && current && !exact ? ' · previous response while refreshing' : ''}{current?.omitted ? ` · ${current.omitted} duplicate, invalid or out-of-scope rows omitted` : ''}</p>
    {error ? <p role="status" className="text-sm text-destructive">Flows could not be refreshed{current ? '; showing the previous response.' : '.'} <button type="button" className="underline" onClick={() => setRetry(value => value + 1)}>Retry</button></p> : null}
    {unsupported ? <p role="status" className="text-sm text-muted-foreground">Flow reads are unavailable on this server.{current ? ' Showing the previous response.' : ''}</p> : null}
    {busy && !current ? <ContentSkeleton label="Loading flows" /> : current ? <>
      <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-muted-foreground"><span>{totals.rows} matching · {rows.length} returned</span><span>{totals.blocked} blocked rows</span><span>Upload {totals.uploadOverflow ? 'Unavailable (sum exceeds safe precision)' : fmtBytes(totals.upload)} · {totals.uploadRows} rows</span><span>Download {totals.downloadOverflow ? 'Unavailable (sum exceeds safe precision)' : fmtBytes(totals.download)} · {totals.downloadRows} rows</span></div>
      <FlowHistogram bins={histogram} timeZone={timeZone} coverage="Returned records" stateKey="flows.histogram" countLabel="Returned flow records by hour" />
      <Card ref={list} className="min-w-0 gap-0 py-0"><CardContent className="px-0">{filtered.length ? <ul className="divide-y">{filtered.slice(activePage * 25, (activePage + 1) * 25).map(row => <li key={row.id}><button type="button" data-record-focus={row.id} onClick={() => { remember(row.id); onOpen({ id: row.id, scope, outcome, device, begin: current.begin, end: current.end }) }} className="grid w-full min-w-0 gap-1 px-4 py-3 text-left text-sm hover:bg-muted/40 sm:grid-cols-[minmax(0,1fr)_auto]">
        <span className="min-w-0 [overflow-wrap:anywhere]">{row.device_ip || row.device || 'Unknown device'} <span className="text-muted-foreground">↔</span> {row.peer_name || row.peer || 'Unknown peer'}</span><span className="text-xs text-muted-foreground">{eventDate(row.timestamp, timeZone)}</span><span className="text-xs text-muted-foreground">{row.outcome === 'blocked' ? 'Blocked' : row.outcome === 'observed' ? 'Observed' : 'Unknown outcome'}{row.protocol ? ` · ${row.protocol}` : ''} · ↑ {fmtBytes(row.upload)} · ↓ {fmtBytes(row.download)}</span>
      </button></li>)}</ul> : <p className="px-4 py-4 text-sm text-muted-foreground">{query ? 'No matching returned flows' : 'No flow observations returned by the source.'}</p>}{pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => changePage(activePage - 1)}>Previous</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => changePage(activePage + 1)}>Next</Button></div> : null}</CardContent></Card>
    </> : null}
  </div>
}
