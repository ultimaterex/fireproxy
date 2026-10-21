import { useEffect, useState } from 'react'
import { Card, CardContent } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { trafficInterfaces, trafficRate, type TrafficMode } from '@/lib/throughput'
import type { LatestView, NetIface } from '@/lib/types'

export function LiveThroughput({ initial, networks }: { initial: LatestView | null; networks: NetIface[] }) {
  const [samples, setSamples] = useState<LatestView[]>(initial ? [initial] : [])
  const [modeValue, setMode] = useNavigationViewState<TrafficMode>('metrics.traffic.mode', 'wan')
  const mode = modeValue === 'lan' ? 'lan' : 'wan'
  const [wanIface, setWanIface] = useNavigationViewState('metrics.traffic.wan', '')
  const [lanIface, setLanIface] = useNavigationViewState('metrics.traffic.lan', '')
  const [clock, setClock] = useState(Date.now)
  const [state, setState] = useState<'connecting' | 'connected' | 'paused' | 'error'>('connecting')
  useEffect(() => {
    if (!initial) return
    setSamples((rows) => !rows.length || initial.snapshot.ts > rows.at(-1)!.snapshot.ts ? [...rows, initial].slice(-120) : rows)
  }, [initial])
  useEffect(() => {
    let alive = true, generation = 0
    let source: EventSource | null = null, timer: number | undefined, controller: AbortController | null = null
    const accept = (sample: LatestView, current: number) => {
      if (!alive || generation !== current || !sample?.snapshot || !Number.isFinite(sample.snapshot.ts) || !sample.rates) return
      setSamples((rows) => !rows.length || sample.snapshot.ts > rows.at(-1)!.snapshot.ts ? [...rows, sample].slice(-120) : rows)
      setState('connected')
    }
    const stop = () => { generation++; source?.close(); source = null; window.clearTimeout(timer); controller?.abort() }
    const start = () => {
      stop()
      if (document.hidden) { setState('paused'); return }
      setState('connecting')
      const current = generation
      const poll = async () => {
        if (!alive || current !== generation) return
        controller = new AbortController()
        try { const response = await api('/v1/metrics/latest', { signal: controller.signal }); if (!response.ok) throw new Error(); accept(await response.json() as LatestView, current) }
        catch { if (alive && current === generation) setState('error') }
        finally { if (alive && current === generation) timer = window.setTimeout(() => void poll(), 1000) }
      }
      source = new EventSource('/v1/metrics/stream')
      source.onmessage = (event) => { try { accept(JSON.parse(event.data) as LatestView, current) } catch { /* Ignore incomplete frames. */ } }
      source.onerror = () => { if (!alive || current !== generation) return; source?.close(); source = null; if (alive && current === generation) void poll() }
    }
    const tick = window.setInterval(() => setClock(Date.now()), 1000)
    document.addEventListener('visibilitychange', start)
    start()
    return () => { alive = false; stop(); window.clearInterval(tick); document.removeEventListener('visibilitychange', start) }
  }, [])
  const latest = samples.at(-1) || null
  const interfaces = trafficInterfaces(latest, networks, mode)
  const requested = mode === 'wan' ? wanIface : lanIface
  const iface = interfaces.some((row) => row.iface === requested) ? requested : interfaces[0]?.iface || ''
  const rate = latest ? trafficRate(latest, iface, mode) : { upload: null, download: null }
  const age = latest ? clock / 1000 - latest.snapshot.ts : Infinity
  const fresh = age >= -5 && age < 15 && !latest?.stale && (latest?.source === 'agent' || latest?.source == null)
  const available = rate.upload != null || rate.download != null
  const label = state === 'paused' ? 'Paused' : state === 'connecting' && available && fresh ? 'Connecting' : !available ? 'Unavailable' : !fresh ? 'Stale' : state === 'error' ? 'Reconnecting' : 'Live'
  const points = samples.filter((sample) => latest && sample.snapshot.ts >= latest.snapshot.ts - 120).map((sample) => ({ ts: sample.snapshot.ts, ...trafficRate(sample, iface, mode) }))
  const maximum = Math.max(1, ...points.flatMap((point) => [point.upload || 0, point.download || 0]))
  const startTS = points[0]?.ts || 0, span = Math.max(1, (points.at(-1)?.ts || 0) - startTS)
  const path = (side: 'upload' | 'download') => { let connected = false; return points.map((p) => { if (p[side] == null) { connected = false; return '' }; const cmd = connected ? 'L' : 'M'; connected = true; return `${cmd}${8 + (p.ts - startTS) / span * 584},${128 - p[side]! / maximum * 112}` }).join(' ') }
  const value = (n: number | null) => n == null ? '—' : `${n < 10 ? n.toFixed(2) : n.toFixed(1)} Mbps`
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-4">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Throughput</h2><Badge variant="outline" className={label === 'Live' ? 'text-emerald-400' : 'text-muted-foreground'}>{label}</Badge></div>
    <div className="flex flex-wrap items-center gap-2"><div className="inline-flex rounded-md border p-0.5">{(['wan', 'lan'] as const).map((tab) => <Button key={tab} variant={mode === tab ? 'secondary' : 'ghost'} size="xs" aria-pressed={mode === tab} onClick={() => setMode(tab)}>{tab.toUpperCase()}</Button>)}</div>{interfaces.length ? <select aria-label="Throughput interface" className="h-8 min-w-0 max-w-full rounded border bg-background px-2 text-xs" value={iface} onChange={(e) => (mode === 'wan' ? setWanIface : setLanIface)(e.target.value)}>{interfaces.map((row) => <option key={row.iface} value={row.iface}>{row.label}</option>)}</select> : null}</div>
    {available ? <><div className="flex flex-wrap gap-x-6 gap-y-2 text-sm"><span className="font-mono tabular-nums text-orange-400"><span aria-hidden>↑ </span><span className="sr-only">Upload </span>{value(rate.upload)}</span><span className="font-mono tabular-nums text-sky-400"><span aria-hidden>↓ </span><span className="sr-only">Download </span>{value(rate.download)}</span></div>{points.length >= 2 ? <svg viewBox="0 0 600 144" className="block h-36 w-full" role="img" aria-label="Recent interface throughput"><path d="M8 128H592" stroke="currentColor" className="text-border" /><path d={path('upload')} stroke="#f97316" fill="none" strokeWidth="2" /><path d={path('download')} stroke="#38bdf8" fill="none" strokeWidth="2" /></svg> : null}</> : <p className="text-sm text-muted-foreground">No interface rates reported.</p>}
  </CardContent></Card>
}
