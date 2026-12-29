import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react'
import { ContentSkeleton } from '@/components/Skeleton'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { RefreshCw } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { anonymizeLogLines, createAnon } from '@/lib/anonymity'
import { anonymitySalt, isAnonymityOn, subscribeAnonymity } from '@/lib/anonymity-on'
import { cn } from '@/lib/utils'
import { matchesLiveLogSearch, withinLogRange } from '@/lib/log-search'

export type Range = '6h' | '24h' | '7d'
export type Source = 'all' | 'unbound' | 'dnsmasq' | 'firerouter'

export type LogLine = {
  event_id?: string
  ts: number
  source: string
  severity?: string
  line: string
}

export type LogsSnapshotState =
  | { kind: 'idle' }
  | { kind: 'fetching'; reload: number }
  | { kind: 'reading'; key: string; reload: number }
  | { kind: 'loaded'; key: string; reload: number }
  | { kind: 'error'; key: string; reload: number }

export type LogsLiveState =
  | { kind: 'off' }
  | { kind: 'connecting'; serverClock: number | null }
  | { kind: 'on'; serverClock: number | null }
  | { kind: 'error'; serverClock: number | null; reason: string }

export interface LogsState {
  snapshot: LogsSnapshotState
  live: LogsLiveState
  reload: number
  refreshPending: boolean
  status: string | null
  lines: { key: string; rows: LogLine[] }
}

export type LogsAction =
  | { type: 'FETCH_START' }
  | { type: 'FETCH_DONE'; reload: number; status: string | null }
  | { type: 'FETCH_ERROR'; status: string }
  | { type: 'READ_START'; key: string; reload: number }
  | { type: 'READ_SUCCESS'; key: string; reload: number; rows: LogLine[] }
  | { type: 'READ_ERROR'; key: string; reload: number }
  | { type: 'TOGGLE_LIVE'; nextReload?: number }
  | { type: 'LIVE_CONNECTING' }
  | { type: 'LIVE_CLOCK'; serverTime: number }
  | { type: 'LIVE_CONNECTED'; nextReload?: number }
  | { type: 'LIVE_ERROR'; reason: string }
  | { type: 'LIVE_CLOSED'; nextReload: number; status: string }
  | { type: 'LIVE_BATCH'; key: string; add: LogLine[]; range: Range; serverClock: number | null }

export const INITIAL_LOGS_STATE: LogsState = {
  snapshot: { kind: 'idle' },
  live: { kind: 'off' },
  reload: 0,
  refreshPending: false,
  status: null,
  lines: { key: '', rows: [] },
}

// Server snapshots arrive newest-first; live batches can also contain older
// catchup records. Keep the combined view oldest-first and preserve arrival
// order for equal timestamps, then retain the newest bounded set.
export function orderLogLines(rows: LogLine[], range: Range, serverTime: number | null): LogLine[] {
  return rows.map((line, index) => ({ line, index }))
    .sort((a, b) => {
      if (serverTime !== null) {
        const eligible = Number(withinLogRange(a.line.ts, range, serverTime)) - Number(withinLogRange(b.line.ts, range, serverTime))
        if (eligible) return eligible
      }
      const left = Number.isFinite(a.line.ts) ? a.line.ts : 0
      const right = Number.isFinite(b.line.ts) ? b.line.ts : 0
      return left - right || a.index - b.index
    })
    .slice(-2000)
    .sort((a, b) => a.line.ts - b.line.ts || a.index - b.index)
    .map(({ line }) => line)
}

export function logsReducer(state: LogsState, action: LogsAction): LogsState {
  switch (action.type) {
    case 'FETCH_START':
      return {
        ...state,
        snapshot: { kind: 'fetching', reload: state.reload },
        refreshPending: true,
        status: null,
      }
    case 'FETCH_DONE':
      return {
        ...state,
        reload: action.reload,
        snapshot: { kind: 'reading', key: '', reload: action.reload },
        status: action.status,
      }
    case 'FETCH_ERROR':
      return {
        ...state,
        snapshot: { kind: 'error', key: state.lines.key, reload: state.reload },
        refreshPending: false,
        status: action.status,
      }
    case 'READ_START':
      return {
        ...state,
        snapshot: { kind: 'reading', key: action.key, reload: action.reload },
      }
    case 'READ_SUCCESS':
      return {
        ...state,
        snapshot: { kind: 'loaded', key: action.key, reload: action.reload },
        refreshPending: false,
        lines: { key: action.key, rows: action.rows },
      }
    case 'READ_ERROR':
      return {
        ...state,
        snapshot: { kind: 'error', key: action.key, reload: action.reload },
        refreshPending: false,
      }
    case 'TOGGLE_LIVE':
      if (state.live.kind === 'off') {
        return {
          ...state,
          live: { kind: 'connecting', serverClock: null },
          status: null,
        }
      }
      return {
        ...state,
        live: { kind: 'off' },
        reload: action.nextReload ?? state.reload + 1,
      }
    case 'LIVE_CONNECTING':
      if (state.live.kind === 'off' || state.live.kind === 'on') return state
      return {
        ...state,
        live: { kind: 'connecting', serverClock: state.live.serverClock },
      }
    case 'LIVE_CLOCK':
      if (state.live.kind === 'off') return state
      return {
        ...state,
        live: { ...state.live, serverClock: action.serverTime },
      }
    case 'LIVE_CONNECTED': {
      if (state.live.kind === 'off') return state
      return {
        ...state,
        live: { kind: 'on', serverClock: state.live.serverClock },
        status: null,
        reload: action.nextReload ?? state.reload,
      }
    }
    case 'LIVE_ERROR':
      if (state.live.kind === 'off') return state
      return {
        ...state,
        live: { kind: 'error', serverClock: state.live.serverClock, reason: action.reason },
        status: action.reason,
      }
    case 'LIVE_CLOSED':
      if (state.live.kind === 'off') return state
      return {
        ...state,
        live: { kind: 'off' },
        reload: action.nextReload,
        status: action.status,
      }
    case 'LIVE_BATCH': {
      if (state.live.kind === 'off') return state
      const prev = state.lines.key === action.key ? state.lines.rows : []
      const seen = new Set(prev.filter((ln) => ln.event_id).map((ln) => `${ln.source}:${ln.event_id}`))
      const deduped = action.add.filter((ln) => {
        if (!ln.event_id) return true
        const id = `${ln.source}:${ln.event_id}`
        if (seen.has(id)) return false
        seen.add(id)
        return true
      })
      return {
        ...state,
        live: { kind: 'on', serverClock: state.live.serverClock },
        lines: {
          key: action.key,
          rows: orderLogLines([...prev, ...deduped], action.range, action.serverClock),
        },
      }
    }
  }
}

export function LogsTab() {
  const [anonOn, setAnonOn] = useState(isAnonymityOn)
  useEffect(() => subscribeAnonymity(() => setAnonOn(isAnonymityOn())), [])
  const anon = useMemo(() => (anonOn ? createAnon(anonymitySalt()) : null), [anonOn])
  const [range, setRange] = useNavigationViewState<Range>('logs.range', '6h')
  const [source, setSource] = useNavigationViewState<Source>('logs.source', 'all')
  const [q, setQ] = useNavigationViewState('logs.q', '')
  const [state, dispatch] = useReducer(logsReducer, INITIAL_LOGS_STATE)

  const { snapshot, live, reload, refreshPending, status, lines: lineState } = state
  const liveActive = live.kind !== 'off'
  const liveKind = live.kind
  const serverClock = live.kind === 'off' ? null : live.serverClock
  const serverClockRef = useRef<number | null>(null)

  const filterKey = JSON.stringify([range, source, q, anonOn])
  const viewKey = JSON.stringify([range, source, q, anonOn, reload])
  const lines = useMemo(() => (lineState.key === viewKey ? lineState.rows : []), [lineState, viewKey])
  const initialLoading =
    lineState.key !== viewKey &&
    (snapshot.kind === 'idle' ||
      snapshot.kind === 'fetching' ||
      snapshot.kind === 'reading' ||
      (snapshot.kind !== 'error' || snapshot.key !== viewKey))
  const loadFailed = snapshot.kind === 'error' && snapshot.key === viewKey
  const busy = snapshot.kind === 'fetching' || refreshPending

  const reloadSequence = useRef(0)
  const fetched = useRef(false)
  const readGeneration = useRef(0)
  const liveSequence = useRef(0)
  const reloadBaseline = useRef({ reload: 0, sequence: 0 })
  const readBaseline = useRef({ reload: -1, filterKey: '', sequence: 0 })
  const liveBuffer = useRef<{ sequence: number; filterKey: string; line: LogLine }[]>([])
  const listRef = useRef<HTMLDivElement>(null)
  const stickBottom = useRef(true)
  const sourceRef = useRef(source)
  const rangeRef = useRef(range)
  const qRef = useRef(q)
  const viewKeyRef = useRef(viewKey)
  const filterKeyRef = useRef(filterKey)

  useEffect(() => {
    sourceRef.current = source
    rangeRef.current = range
    qRef.current = q
    viewKeyRef.current = viewKey
    filterKeyRef.current = filterKey
  }, [source, range, q, viewKey, filterKey])

  const nextReload = useCallback(() => {
    const sequence = ++reloadSequence.current
    reloadBaseline.current = { reload: sequence, sequence: liveSequence.current }
    return sequence
  }, [])

  const refresh = useCallback(async () => {
    dispatch({ type: 'FETCH_START' })
    try {
      const fr = await fetch('/v1/logs/fetch', { method: 'POST' })
      let nextStatus: string | null = null
      if (fr.ok) {
        const body = (await fr.json()) as { status?: string }
        if (body.status && body.status !== 'ok') nextStatus = body.status
      } else {
        nextStatus = `fetch ${fr.status}`
      }
      dispatch({ type: 'FETCH_DONE', reload: nextReload(), status: nextStatus })
    } catch (e) {
      dispatch({ type: 'FETCH_ERROR', status: e instanceof Error ? e.message : 'failed' })
    }
  }, [nextReload])

  useEffect(() => {
    if (fetched.current) return
    fetched.current = true
    void refresh()
  }, [refresh])

  useEffect(() => {
    const generation = ++readGeneration.current
    if (readBaseline.current.reload !== reload) {
      readBaseline.current = {
        reload,
        filterKey,
        sequence: reloadBaseline.current.reload === reload ? reloadBaseline.current.sequence : liveSequence.current,
      }
    } else if (readBaseline.current.filterKey !== filterKey) {
      readBaseline.current = { reload, filterKey, sequence: liveSequence.current }
    }
    const sequence = readBaseline.current.sequence
    const controller = new AbortController()
    const params = new URLSearchParams({ range })
    if (source !== 'all') params.set('source', source)
    if (!anonOn && q.trim()) params.set('q', q.trim())

    dispatch({ type: 'READ_START', key: viewKey, reload })
    void (async () => {
      try {
        const response = await fetch(`/v1/logs?${params}`, { signal: controller.signal })
        if (!response.ok) throw new Error(`logs ${response.status}`)
        const body = (await response.json()) as { lines?: LogLine[] }
        if (generation !== readGeneration.current || controller.signal.aborted) return
        const rows = body.lines ?? []
        const seen = new Set(rows.filter((line) => line.event_id).map((line) => `${line.source}:${line.event_id}`))
        const recent = liveBuffer.current
          .filter((entry) => entry.sequence > sequence && entry.filterKey === filterKey)
          .map((entry) => entry.line)
          .filter((line) => {
            if (!line.event_id) return true
            const key = `${line.source}:${line.event_id}`
            if (seen.has(key)) return false
            seen.add(key)
            return true
          })
        dispatch({
          type: 'READ_SUCCESS',
          key: viewKey,
          reload,
          rows: orderLogLines([...rows, ...recent], range, serverClockRef.current),
        })
      } catch {
        if (generation === readGeneration.current && !controller.signal.aborted) {
          dispatch({ type: 'READ_ERROR', key: viewKey, reload })
        }
      }
    })()
    return () => {
      controller.abort()
    }
  }, [range, source, q, anonOn, reload, viewKey, filterKey])

  useEffect(() => {
    if (!liveActive) {
      serverClockRef.current = null
      return
    }
    serverClockRef.current = null
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const ws = new WebSocket(`${proto}//${window.location.host}/v1/logs/ws`)
    let active = true
    let observedLive = false
    ws.onopen = () => {
      if (!active) return
      // Wait for server logs.status{live:true}; socket open alone isn't enough.
      dispatch({ type: 'LIVE_CONNECTING' })
    }
    ws.onmessage = (ev) => {
      if (!active) return
      try {
        const env = JSON.parse(String(ev.data)) as {
          type?: string
          server_time?: number
          logs_batch?: { lines?: LogLine[] }
          logs_status?: { error?: string; live?: boolean }
        }
        if (env.type === 'logs.clock') {
          if (Number.isSafeInteger(env.server_time) && (env.server_time ?? 0) > 0) {
            serverClockRef.current = env.server_time!
            dispatch({ type: 'LIVE_CLOCK', serverTime: env.server_time! })
          }
          return
        }
        if (env.type === 'logs.status') {
          if (env.logs_status?.error) {
            observedLive = false
            dispatch({ type: 'LIVE_ERROR', reason: env.logs_status.error })
            return
          }
          if (env.logs_status?.live) {
            let seq: number | undefined
            if (!observedLive) {
              observedLive = true
              seq = nextReload()
            }
            dispatch({ type: 'LIVE_CONNECTED', nextReload: seq })
          }
          return
        }
        if (env.type !== 'logs.batch' || !env.logs_batch?.lines?.length) return
        const src = sourceRef.current
        const fake = isAnonymityOn() ? createAnon(anonymitySalt()) : null
        const add = env.logs_batch.lines.filter((ln) => {
          if (src !== 'all' && ln.source !== src) return false
          return matchesLiveLogSearch(ln, qRef.current, fake ? (text) => fake.rewriteText(text) : undefined)
        })
        if (!add.length) {
          dispatch({ type: 'LIVE_CONNECTED' })
          return
        }
        for (const line of add) {
          liveBuffer.current.push({ sequence: ++liveSequence.current, filterKey: filterKeyRef.current, line })
        }
        if (liveBuffer.current.length > 2000) {
          const now = serverClockRef.current
          const eligible = (entry: { filterKey: string; line: LogLine }) =>
            entry.filterKey === filterKeyRef.current &&
            (now === null || withinLogRange(entry.line.ts, rangeRef.current, now))
          const preferred = liveBuffer.current.filter(eligible).slice(-2000)
          const spare = 2000 - preferred.length
          const others = spare ? liveBuffer.current.filter((entry) => !eligible(entry)).slice(-spare) : []
          liveBuffer.current = [...others, ...preferred].sort((a, b) => a.sequence - b.sequence)
        }
        dispatch({
          type: 'LIVE_BATCH',
          key: viewKeyRef.current,
          add,
          range: rangeRef.current,
          serverClock: serverClockRef.current,
        })
      } catch {
        /* ignore */
      }
    }
    ws.onerror = () => {
      if (!active) return
      dispatch({ type: 'LIVE_ERROR', reason: 'live ws error' })
    }
    ws.onclose = () => {
      if (!active) return
      serverClockRef.current = null
      dispatch({
        type: 'LIVE_CLOSED',
        nextReload: nextReload(),
        status: 'Live connection closed. Click Live to reconnect; up to 500 recent stored lines will reload.',
      })
    }
    return () => {
      active = false
      ws.close()
    }
  }, [liveActive, nextReload])

  useEffect(() => {
    if (liveKind !== 'on' || !stickBottom.current) return
    const el = listRef.current
    if (el) el.scrollTop = el.scrollHeight
  }, [lines, liveKind])

  const liveLabel = liveKind === 'connecting' ? 'Live…' : 'Live'

  const showLines = useMemo(() => {
    // Retain unshown rows in the bounded buffer so a server clock correction
    // can make them visible again. Snapshots are already server-filtered.
    const scoped = serverClock === null ? lines : lines.filter((line) => withinLogRange(line.ts, range, serverClock))
    const faked = anon ? anonymizeLogLines(anon, scoped) : scoped
    const needle = q.trim().toLowerCase()
    if (!anon || !needle) return faked
    return faked.filter(
      (ln) => ln.line.toLowerCase().includes(needle) || ln.source.toLowerCase().includes(needle),
    )
  }, [anon, lines, q, range, serverClock])

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h1 className="text-lg font-semibold tracking-tight">Logs</h1>
        <div className="flex gap-1">
          {(['6h', '24h', '7d'] as Range[]).map((id) => (
            <Chip key={id} active={range === id} onClick={() => setRange(id)}>
              {id}
            </Chip>
          ))}
        </div>
        <div className="ml-auto flex gap-2">
          <button
            type="button"
            onClick={() => dispatch({ type: 'TOGGLE_LIVE', nextReload: liveActive ? nextReload() : undefined })}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs',
              liveKind === 'on' && 'border border-emerald-500/50 bg-emerald-500/15 text-emerald-400',
              liveKind === 'connecting' && 'border border-amber-500/40 bg-amber-500/10 text-amber-400',
              liveKind === 'error' && 'border border-red-500/40 bg-red-500/10 text-red-400',
              liveKind === 'off' && 'border border-border text-muted-foreground',
            )}
          >
            <span
              className={cn(
                'size-1.5 rounded-full',
                liveKind === 'on' && 'bg-emerald-500',
                liveKind === 'connecting' && 'animate-pulse bg-amber-400',
                liveKind === 'error' && 'bg-red-500',
                liveKind === 'off' && 'bg-zinc-500',
              )}
            />
            {liveLabel}
          </button>
          <Button size="sm" variant="secondary" disabled={busy} onClick={() => void refresh()}>
            <RefreshCw className={cn('size-3.5', busy && 'animate-spin')} />
            Refresh
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {(['all', 'unbound', 'dnsmasq', 'firerouter'] as Source[]).map((id) => (
          <Chip key={id} active={source === id} onClick={() => setSource(id)}>
            {id}
          </Chip>
        ))}
        <input
          aria-label="Search logs"
          className="min-w-[10rem] flex-1 rounded-md border border-border bg-background px-2 py-1 text-sm"
          placeholder="filter"
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        {source !== 'all' || q.trim() ? <Button size="sm" variant="ghost" onClick={() => { setSource('all'); setQ('') }}>Clear filters</Button> : null}
      </div>

      {status ? <p className="text-sm text-destructive">{status === 'uncertain' ? 'This agent cannot correlate the refresh response. Completion is uncertain; upgrade the agent to verify it.' : status === 'fetch_failed' ? 'The agent could not complete the log refresh. Try again after the current operation finishes.' : status}</p> : null}
      {liveActive && serverClock === null ? <p className="text-xs text-muted-foreground">Live time range is unavailable until the server supplies its clock; live rows may fall outside the selected range.</p> : null}
      {liveActive && serverClock !== null ? <p className="text-xs text-muted-foreground">Live time range follows the latest server clock update; the view retains up to 2,000 lines.</p> : null}

      <div
        ref={listRef}
        role="region"
        aria-label="Log lines"
        tabIndex={0}
        className="max-h-[70vh] overflow-auto rounded-md border border-border bg-[#121214] p-3 font-mono text-xs leading-5 text-zinc-200"
        onScroll={() => {
          const el = listRef.current
          if (!el) return
          stickBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48
        }}
      >
        {initialLoading && lines.length === 0 ? (
          <ContentSkeleton label="Loading logs" />
        ) : showLines.length === 0 ? (
          <div className="text-muted-foreground">{loadFailed ? 'Logs unavailable' : source !== 'all' || q.trim() ? 'No matching lines' : 'No lines'}</div>
        ) : (
          showLines.map((ln, i) => (
            <div key={`${ln.ts}-${i}`} className="whitespace-pre-wrap break-all">
              <span className="text-zinc-500">{fmtTime(ln.ts)} </span>
              <span className="text-amber-300">{ln.source} </span>
              <span>{ln.line}</span>
            </div>
          ))
        )}
      </div>
    </div>
  )
}

function Chip({
  active,
  onClick,
  children,
}: {
  active: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        'rounded-md px-2 py-0.5 text-xs',
        active ? 'bg-[#3f3f44] text-white' : 'border border-border text-muted-foreground',
      )}
    >
      {children}
    </button>
  )
}

function fmtTime(ts: number) {
  if (!ts) return ''
  const d = new Date(ts * 1000)
  return d.toLocaleTimeString(undefined, { hour12: false })
}
