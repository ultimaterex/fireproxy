import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ContentSkeleton } from '@/components/Skeleton'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { RefreshCw } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { anonymizeLogLines, createAnon } from '@/lib/anonymity'
import { anonymitySalt, isAnonymityOn, subscribeAnonymity } from '@/lib/anonymity-on'
import { cn } from '@/lib/utils'
import { matchesLiveLogSearch, withinLogRange } from '@/lib/log-search'

type Range = '6h' | '24h' | '7d'
type Source = 'all' | 'unbound' | 'dnsmasq' | 'firerouter'
type LiveState = 'off' | 'connecting' | 'on' | 'error'

type LogLine = {
  event_id?: string
  ts: number
  source: string
  severity?: string
  line: string
}

// Server snapshots arrive newest-first; live batches can also contain older
// catchup records. Keep the combined view oldest-first and preserve arrival
// order for equal timestamps, then retain the newest bounded set.
function orderLogLines(rows: LogLine[], range: Range, serverTime: number | null): LogLine[] {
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

export function LogsTab() {
  const [anonOn, setAnonOn] = useState(isAnonymityOn)
  useEffect(() => subscribeAnonymity(() => setAnonOn(isAnonymityOn())), [])
  const anon = useMemo(() => (anonOn ? createAnon(anonymitySalt()) : null), [anonOn])
  const [range, setRange] = useNavigationViewState<Range>('logs.range', '6h')
  const [source, setSource] = useNavigationViewState<Source>('logs.source', 'all')
  const [q, setQ] = useNavigationViewState('logs.q', '')
  const [lineState, setLineState] = useState<{ key: string; rows: LogLine[] }>({ key: '', rows: [] })
  const [readState, setReadState] = useState<{ key: string; failed: boolean }>({ key: '', failed: false })
  const [status, setStatus] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [wantLive, setWantLive] = useState(false)
  const [liveState, setLiveState] = useState<LiveState>('off')
  const [serverClock, setServerClock] = useState<number | null>(null)
  const serverClockRef = useRef<number | null>(null)
  const [reload, setReload] = useState(0)
  const filterKey = JSON.stringify([range, source, q, anonOn])
  const viewKey = JSON.stringify([range, source, q, anonOn, reload])
  const lines = useMemo(() => lineState.key === viewKey ? lineState.rows : [], [lineState, viewKey])
  const initialLoading = readState.key !== viewKey
  const loadFailed = readState.key === viewKey && readState.failed
  const reloadSequence = useRef(0)
  const pendingRefresh = useRef<number | null>(null)
  const fetched = useRef(false)
  const readGeneration = useRef(0)
  const liveSequence = useRef(0)
  const hadLiveSocket = useRef(false)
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

  const refresh = useCallback(async () => {
    setBusy(true)
    setStatus(null)
    try {
      const fr = await fetch('/v1/logs/fetch', { method: 'POST' })
      if (fr.ok) {
        const body = (await fr.json()) as { status?: string }
        if (body.status && body.status !== 'ok') setStatus(body.status)
      } else {
        setStatus(`fetch ${fr.status}`)
      }
      const sequence = ++reloadSequence.current
      reloadBaseline.current = { reload: sequence, sequence: liveSequence.current }
      pendingRefresh.current = sequence
      setReload(sequence)
    } catch (e) {
      setStatus(e instanceof Error ? e.message : 'failed')
      setBusy(false)
    }
  }, [])

  useEffect(() => {
    if (fetched.current) return
    fetched.current = true
    void refresh()
  }, [refresh])

  useEffect(() => {
    const generation = ++readGeneration.current
    if (readBaseline.current.reload !== reload) {
      readBaseline.current = { reload, filterKey, sequence: reloadBaseline.current.reload === reload ? reloadBaseline.current.sequence : liveSequence.current }
    } else if (readBaseline.current.filterKey !== filterKey) {
      readBaseline.current = { reload, filterKey, sequence: liveSequence.current }
    }
    const sequence = readBaseline.current.sequence
    const controller = new AbortController()
    const params = new URLSearchParams({ range })
    if (source !== 'all') params.set('source', source)
    if (!anonOn && q.trim()) params.set('q', q.trim())
    void (async () => {
      try {
        const response = await fetch(`/v1/logs?${params}`, { signal: controller.signal })
        if (!response.ok) throw new Error(`logs ${response.status}`)
        const body = (await response.json()) as { lines?: LogLine[] }
        if (generation !== readGeneration.current || controller.signal.aborted) return
        const rows = body.lines ?? []
        const seen = new Set(rows.filter((line) => line.event_id).map((line) => `${line.source}:${line.event_id}`))
        const recent = liveBuffer.current.filter((entry) => entry.sequence > sequence && entry.filterKey === filterKey).map((entry) => entry.line).filter((line) => {
          if (!line.event_id) return true
          const key = `${line.source}:${line.event_id}`
          if (seen.has(key)) return false
          seen.add(key)
          return true
        })
        setLineState({ key: viewKey, rows: orderLogLines([...rows, ...recent], range, serverClockRef.current) })
        setReadState({ key: viewKey, failed: false })
      } catch {
        if (generation === readGeneration.current && !controller.signal.aborted) setReadState({ key: viewKey, failed: true })
      } finally {
        if (generation === readGeneration.current && !controller.signal.aborted) {
          if (pendingRefresh.current === reload) { pendingRefresh.current = null; setBusy(false) }
        }
      }
    })()
    return () => { controller.abort() }
  }, [range, source, q, anonOn, reload, viewKey, filterKey])

  useEffect(() => {
    if (!wantLive) {
      setLiveState('off')
      if (hadLiveSocket.current) {
        hadLiveSocket.current = false
        serverClockRef.current = null
        setServerClock(null)
        const sequence = ++reloadSequence.current
        reloadBaseline.current = { reload: sequence, sequence: liveSequence.current }
        if (pendingRefresh.current !== null) pendingRefresh.current = sequence
        setReload(sequence)
      }
      return
    }
    setLiveState('connecting')
    hadLiveSocket.current = true
    serverClockRef.current = null
    setServerClock(null)
    setStatus(null)
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const ws = new WebSocket(`${proto}//${window.location.host}/v1/logs/ws`)
    let active = true
    let observedLive = false
    ws.onopen = () => {
      if (!active) return
      // Wait for server logs.status{live:true}; socket open alone isn't enough.
      setLiveState((s) => (s === 'on' ? s : 'connecting'))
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
            setServerClock(env.server_time!)
          }
          return
        }
        if (env.type === 'logs.status') {
          if (env.logs_status?.error) {
            observedLive = false
            setStatus(env.logs_status.error)
            setLiveState('error')
            return
          }
          if (env.logs_status?.live) {
            if (!observedLive) {
              observedLive = true
              const sequence = ++reloadSequence.current
              reloadBaseline.current = { reload: sequence, sequence: liveSequence.current }
              if (pendingRefresh.current !== null) pendingRefresh.current = sequence
              setReload(sequence)
            }
            setLiveState('on')
            setStatus(null)
          }
          return
        }
        if (env.type !== 'logs.batch' || !env.logs_batch?.lines?.length) return
        // Receiving batches also proves the pipe is live.
        setLiveState('on')
        const src = sourceRef.current
        const fake = isAnonymityOn() ? createAnon(anonymitySalt()) : null
        const add = env.logs_batch.lines.filter((ln) => {
          if (src !== 'all' && ln.source !== src) return false
          return matchesLiveLogSearch(ln, qRef.current, fake ? (text) => fake.rewriteText(text) : undefined)
        })
        if (!add.length) return
        for (const line of add) liveBuffer.current.push({ sequence: ++liveSequence.current, filterKey: filterKeyRef.current, line })
        if (liveBuffer.current.length > 2000) {
          const now = serverClockRef.current
          const eligible = (entry: { filterKey: string; line: LogLine }) => entry.filterKey === filterKeyRef.current && (now === null || withinLogRange(entry.line.ts, rangeRef.current, now))
          const preferred = liveBuffer.current.filter(eligible).slice(-2000)
          const spare = 2000 - preferred.length
          const others = spare ? liveBuffer.current.filter((entry) => !eligible(entry)).slice(-spare) : []
          liveBuffer.current = [...others, ...preferred].sort((a, b) => a.sequence - b.sequence)
        }
        const key = viewKeyRef.current
        setLineState((previous) => {
          const prev = previous.key === key ? previous.rows : []
          const seen = new Set(prev.filter((ln) => ln.event_id).map((ln) => `${ln.source}:${ln.event_id}`))
          return { key, rows: orderLogLines([...prev, ...add.filter((ln) => {
            if (!ln.event_id) return true
            const key = `${ln.source}:${ln.event_id}`
            if (seen.has(key)) return false
            seen.add(key)
            return true
          })], rangeRef.current, serverClockRef.current) }
        })
      } catch {
        /* ignore */
      }
    }
    ws.onerror = () => {
      if (!active) return
      setStatus('live ws error')
      setLiveState('error')
    }
    ws.onclose = () => {
      if (!active) return
      setWantLive(false)
      setLiveState('off')
      setStatus('Live connection closed. Click Live to reconnect; up to 500 recent stored lines will reload.')
    }
    return () => {
      active = false
      ws.close()
    }
  }, [wantLive])

  useEffect(() => {
    if (liveState !== 'on' || !stickBottom.current) return
    const el = listRef.current
    if (el) el.scrollTop = el.scrollHeight
  }, [lines, liveState])

  const liveLabel = liveState === 'connecting' ? 'Live…' : 'Live'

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
            onClick={() => setWantLive((v) => !v)}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs',
              liveState === 'on' && 'border border-emerald-500/50 bg-emerald-500/15 text-emerald-400',
              liveState === 'connecting' && 'border border-amber-500/40 bg-amber-500/10 text-amber-400',
              liveState === 'error' && 'border border-red-500/40 bg-red-500/10 text-red-400',
              liveState === 'off' && 'border border-border text-muted-foreground',
            )}
          >
            <span
              className={cn(
                'size-1.5 rounded-full',
                liveState === 'on' && 'bg-emerald-500',
                liveState === 'connecting' && 'animate-pulse bg-amber-400',
                liveState === 'error' && 'bg-red-500',
                liveState === 'off' && 'bg-zinc-500',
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
      {wantLive && serverClock === null ? <p className="text-xs text-muted-foreground">Live time range is unavailable until the server supplies its clock; live rows may fall outside the selected range.</p> : null}
      {wantLive && serverClock !== null ? <p className="text-xs text-muted-foreground">Live time range follows the latest server clock update; the view retains up to 2,000 lines.</p> : null}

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
