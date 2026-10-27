import { RetainedEventCapture } from '@/components/RetainedEventCapture'
import { alarmZone } from '@/lib/alarm-summary'
import { useEffect, useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { ContentSkeleton } from '@/components/Skeleton'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { isUpstreamEventsView, adjacentEventWindowEnd, EVENT_WINDOW_RANGES, eventWindowRange, displayedEvents, eventDate, eventOutcome, type UpstreamEvent, type UpstreamEventsView } from '@/lib/upstream-events'

export function EventsTab(props: Parameters<typeof ReturnedEventsTab>[0]) {
  const [reader, setReader] = useNavigationViewState('events.reader', 'returned')
  if (props.selected) return <ReturnedEventsTab {...props} />
  return <div className="space-y-3">
    <label className="flex flex-wrap items-center gap-2 text-sm">Event reader<select aria-label="Event reader" className="max-w-full rounded-md border bg-background px-2 py-1.5" value={reader} onChange={event => setReader(event.target.value)}><option value="returned">Returned router response</option><option value="retained">Frozen agent capture</option></select></label>
    {reader === 'retained' ? <RetainedEventCapture anon={props.anon} timeZone={props.timeZone} onHistory={props.onHistory} onAgent={props.onAgent} /> : <ReturnedEventsTab {...props} />}
  </div>
}
function ReturnedEventsTab({ anon, timeZone, selected, onOpen, onHistory, onAgent }: {
  anon: Anon | null; timeZone?: string; selected?: { id: string; source: 'system' | 'activity'; begin: number; end: number }; onOpen: (id: string, source: 'system' | 'activity', begin: number, end: number) => void; onHistory: () => void; onAgent: () => void
}) {
  const zone = alarmZone(timeZone)
  const [savedSource, setSource] = useNavigationViewState('events.source', 'system')
  const source = selected?.source ?? (savedSource === 'activity' ? 'activity' : 'system')
  const [days, setDays] = useNavigationViewState('events.days', '7')
  const range = eventWindowRange(days)
  const [savedEnd, setEnd] = useNavigationViewState('events.end', () => Date.now())
  const end = selected?.end ?? savedEnd
  const [windowNow, setWindowNow] = useState(() => Date.now())
  useEffect(() => { setEnd(value => value) }, [setEnd])
  const [privateQuery, setPrivateQuery] = useNavigationViewState('events.query', '')
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('events.anonymousQuery', '')
  const query = anon ? anonymousQuery : privateQuery
  const setQuery = anon ? setAnonymousQuery : setPrivateQuery
  const [kind, setKind] = useNavigationViewState('events.kind', '')
  const [page, setPage] = useNavigationViewState('events.page', 0)
  const [view, setView] = useState<UpstreamEventsView | null>(null)
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [retry, setRetry] = useState(0)
  // A response belongs to exactly one source/window. Never relabel retained rows after a failed source change.
  const begin = selected?.begin ?? end - range.milliseconds
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      setBusy(true); setFailed(false); setUnsupported(false)
      try {
        const response = await api(`/v1/fw-app/events?${new URLSearchParams({ source, begin: String(begin), end: String(end) })}`, { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isUpstreamEventsView(next, { source, begin, end })) throw new Error('invalid event response')
        if (!controller.signal.aborted) setView(next)
      } catch {
        if (!controller.signal.aborted) setFailed(true)
      } finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [source, begin, end, retry])
  const exact = view?.source === source && view.begin === begin && view.end === end ? view : null
  // An explicit refresh advances the window. Keep the previous same-source,
  // same-duration response labelled with its own bounds until that read lands.
  const current = exact ?? (!selected && view?.source === source && view.end - view.begin === end - begin ? view : null)
  const rows = useMemo(() => displayedEvents(current?.events ?? [], anon), [current, anon])
  const types = useMemo(() => [...new Set(rows.map(row => row.kind))].sort(), [rows])
  const activeKind = types.includes(kind) ? kind : ''
  const filtered = useMemo(() => rows.filter(row => (!activeKind || row.kind === activeKind) && [row.kind, row.target, row.actor, eventOutcome(row)].some(text => text?.toLowerCase().includes(query.trim().toLowerCase()))), [rows, activeKind, query])
  const pages = Math.max(1, Math.ceil(filtered.length / 25))
  const activePage = Math.max(0, Math.min(page, pages - 1))
  const detail = selected ? rows.find(row => row.id === selected.id) : undefined
  const heading = useRecordHeadingFocus(selected?.id)
  const { container: listFocus, remember } = useRecordReturnFocus<HTMLUListElement>('events.returnFocus', !selected, !busy && !!current)
  const navigateWindow = (direction: 'earlier' | 'later', now: number) => {
    const next = adjacentEventWindowEnd(end, range.milliseconds, direction, now)
    if (next != null) { setWindowNow(now); setEnd(next); setPage(0) }
  }
  const canEarlier = adjacentEventWindowEnd(end, range.milliseconds, 'earlier', windowNow) != null
  const canLater = end < windowNow - 1000
  const changeSource = (next: string) => { setSource(next); setKind(''); setPage(0) }
  if (selected) return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold outline-none">{source === 'system' ? 'System event' : 'User activity'}</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => setRetry(n => n + 1)}>Reload event</Button></div>
    {busy && detail ? <p role="status" className="text-sm text-muted-foreground">Refreshing event; showing the previous response.</p> : null}
    {unsupported && detail ? <p role="status" className="text-sm text-muted-foreground">Upstream event reads are unavailable on this server; showing the previous response.</p> : null}
    {failed && detail ? <p role="status" className="text-sm text-destructive">Event could not be refreshed; showing the previous response.</p> : null}
    {busy && !detail ? <ContentSkeleton label="Loading event" rows={3} /> : detail ? <EventDetails event={detail} source={source} timeZone={zone} /> : <p className="text-sm text-muted-foreground">{unsupported ? 'Upstream event reads are unavailable on this server.' : failed ? 'Event could not be loaded.' : 'Event is no longer in the returned source window.'}</p>}
    {detail ? <EventCoverage view={current} anon={anon} timeZone={zone} /> : null}
  </div>
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 className="text-lg font-semibold">Events</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => { const now = Date.now(); setWindowNow(now); setEnd(now); setPage(0); setRetry(n => n + 1) }}>Refresh</Button></div>
    <div className="flex flex-wrap gap-2" role="group" aria-label="Upstream event source">{[['system', 'System'], ['activity', 'User activity']].map(([id, label]) => <Button key={id} size="sm" variant={source === id ? 'secondary' : 'ghost'} aria-pressed={source === id} onClick={() => changeSource(id!)}>{label}</Button>)}<Button size="sm" variant="ghost" onClick={onHistory}>FireProxy History</Button><Button size="sm" variant="ghost" onClick={onAgent}>Agent log</Button></div>
    <p className="text-xs text-muted-foreground">Router {source === 'system' ? 'state and action events' : 'user activities'}, separate from local FireProxy History and agent lifecycle events.</p>
    <div className="flex flex-wrap gap-2">
      <Input aria-label="Search returned events" placeholder="Search returned events" value={query} onChange={e => { setQuery(e.target.value); setPage(0) }} className="h-8 min-w-0 max-w-sm text-sm" />
      <select aria-label="Event time range" value={range.value} className="rounded-md border bg-background px-2 py-1 text-xs" onChange={e => { setDays(e.target.value); setPage(0) }}>{EVENT_WINDOW_RANGES.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}</select>
      <select aria-label="Event type" value={types.includes(kind) ? kind : ''} className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" onChange={e => { setKind(e.target.value); setPage(0) }}><option value="">All types</option>{types.map(type => <option key={type} value={type}>{type}</option>)}</select>
      {query || kind ? <Button size="sm" variant="ghost" onClick={() => { setQuery(''); setKind(''); setPage(0) }}>Clear filters</Button> : null}
    </div>
    <div className="flex flex-wrap items-center gap-2" role="group" aria-label="Event history windows"><Button size="sm" variant="outline" disabled={busy || !canEarlier} onClick={() => navigateWindow('earlier', Date.now())}>Earlier window</Button><Button size="sm" variant="outline" disabled={busy || !canLater} onClick={() => navigateWindow('later', Date.now())}>Later window</Button><span className="text-xs text-muted-foreground">Time windows · Refresh returns to the latest window</span></div>
    <EventCoverage view={current} anon={anon} timeZone={zone} />
    <p className="text-xs text-muted-foreground">Window {eventDate(anon ? anon.shiftTS((current?.begin ?? begin) / 1000) : (current?.begin ?? begin) / 1000, zone)} → {eventDate(anon ? anon.shiftTS((current?.end ?? end) / 1000) : (current?.end ?? end) / 1000, zone)} · {zone}{busy && current && !exact ? ' · previous response while refreshing' : ''}{current?.omitted ? ` · ${current.omitted} duplicate, invalid or out-of-window records omitted` : ''}</p>
    {failed ? <p role="status" className="text-sm text-destructive">Events could not be refreshed{current ? '; showing the previous response.' : '.'} <button type="button" className="underline" onClick={() => setRetry(n => n + 1)}>Retry</button></p> : null}
    {unsupported ? <p role="status" className="text-sm text-muted-foreground">Upstream event reads are unavailable on this server.{current ? ' Showing the previous response.' : ''}</p> : null}
    {unsupported ? <Button size="sm" variant="secondary" disabled={busy} onClick={() => setRetry(n => n + 1)}>Retry requested window</Button> : null}
    {busy && !current ? <ContentSkeleton label="Loading events" /> : current ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      <p className="border-b px-4 py-2 text-xs text-muted-foreground">{filtered.length} matching · {rows.length} returned</p>
      {filtered.length ? <ul ref={listFocus} className="divide-y">{filtered.slice(activePage * 25, (activePage + 1) * 25).map(row => <li key={row.id}><button type="button" data-record-focus={row.id} onClick={() => { remember(row.id); onOpen(row.id, source, current.begin, current.end) }} className="focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring grid w-full min-w-0 gap-1 px-4 py-3 text-left text-sm hover:bg-muted/40 sm:grid-cols-[minmax(0,1fr)_auto]">
        <span className="min-w-0 [overflow-wrap:anywhere]"><span className="font-medium">{row.kind}</span>{row.target ? <span className="ml-3 text-muted-foreground">{row.target}</span> : null}</span><span className="text-xs text-muted-foreground">{eventDate(row.timestamp, zone)}</span><span className="text-xs text-muted-foreground">{row.actor || 'Unknown actor'} · {eventOutcome(row)}</span>
      </button></li>)}</ul> : <p className="px-4 py-4 text-sm text-muted-foreground">{query || kind ? 'No matching returned events' : current.response_rows || current.omitted || current.rows_omitted ? 'No readable events in the returned response.' : 'No events returned by the source.'}</p>}
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => setPage(activePage - 1)}>Previous</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next</Button></div> : null}
    </CardContent></Card> : null}
  </div>
}

export function EventCoverage({ view, anon, timeZone }: { view: UpstreamEventsView | null; anon: Anon | null; timeZone?: string }) {
  const zone = alarmZone(timeZone)
  const readAt = view?.read_at ? Date.parse(view.read_at) / 1000 : undefined
  return <div className="space-y-1 text-xs text-muted-foreground">
    {view?.response_limit_reached ? <p role="status">Source response reached the {view.limit}-row read limit. Additional events may be outside this response. Choose a shorter window to inspect a smaller period.</p> : null}
    <details><summary className="min-h-6 cursor-pointer rounded py-1 focus-visible:outline-2 focus-visible:outline-ring">Returned records only · up to 500 per read</summary>
      <p className="pt-1">Source retention, hidden records and upstream error handling limit coverage. Empty or short responses do not establish complete history or prove no events occurred. Pagination and filters cover returned records only. Earlier/later windows request separate time ranges; they do not establish continuous or complete history. System windows include both boundaries; user activity excludes the beginning and includes the end. Boundary events can recur in adjacent system windows.</p>
      {view ? <p className="pt-1">Requested window {eventDate(anon ? anon.shiftTS(view.begin / 1000) : view.begin / 1000, zone)} → {eventDate(anon ? anon.shiftTS(view.end / 1000) : view.end / 1000, zone)} · {zone}.</p> : null}
      {view?.response_rows != null ? <p className="pt-1">{view.response_rows} rows supplied by the source before local validation and deduplication.{view.rows_omitted ? ` ${view.rows_omitted} rows omitted by the local read bound.` : ''}</p> : null}
      {readAt != null ? <p className="pt-1">Read {eventDate(anon ? anon.shiftTS(readAt) : readAt, zone)} · {zone}. This is the response read time, not an event timestamp or retention boundary.</p> : null}
    </details>
  </div>
}

export function EventDetails({ event, source, timeZone }: { event: UpstreamEvent; source: string; timeZone?: string }) {
  const zone = alarmZone(timeZone)
  const fields = [['Source', source === 'system' ? 'Router system event' : 'Router user activity'], ['Time', eventDate(event.timestamp, zone)], ['Timezone', zone], ['Type', event.kind], ['Object', event.target || 'Unknown'], ['Actor', event.actor || 'Unknown'], ['Reported outcome', eventOutcome(event)]]
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><dl className="divide-y">{fields.map(([label, value]) => <div key={label} className="grid gap-1 px-4 py-3 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{value}</dd></div>)}</dl></CardContent></Card>
}
