import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { fmtBytes } from '@/lib/format'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { eventDate } from '@/lib/upstream-events'
import { displayedUsage, usageCoverage, usageCSV, type UsageView, type UsageWAN } from '@/lib/usage'

export function UsageDetail({ anon, timeZone }: { anon: Anon | null; timeZone?: string }) {
  const [view, setView] = useState<UsageView | null>(null)
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [revision, setRevision] = useState(0)
  const [id, setId] = useNavigationViewState('usage.wan', '')
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      setBusy(true); setFailed(false); setUnsupported(false)
      try {
        const response = await api('/v1/fw-app/usage', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true); setView(null) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next = await response.json() as UsageView
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [revision])
  const shown = view ? displayedUsage(view, anon) : null
  const selected = Math.max(0, view?.wans.findIndex(wan => wan.id === id) ?? 0)
  const wan = shown?.wans[selected]
  const zone = timeZone || view?.timezone || 'UTC'
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 className="text-lg font-semibold">WAN data usage</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => setRevision(value => value + 1)}>Refresh</Button></div>
    {failed ? <p role="status" className="text-sm text-destructive">WAN usage could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {unsupported ? <p className="text-sm text-muted-foreground">Daily WAN usage is unavailable on this server.</p> : busy && !view ? <p className="text-sm text-muted-foreground">Loading WAN usage…</p> : view && shown ? <>
      {shown.wans.length ? <div className="flex flex-wrap items-center justify-between gap-2">
        {shown.wans.length > 1 ? <select aria-label="Usage WAN" value={selected} onChange={e => setId(view.wans[Number(e.target.value)]!.id)} className="max-w-full rounded-md border bg-background px-2 py-1.5 text-sm">{shown.wans.map((item, index) => <option key={item.id} value={index}>{item.name || item.id}</option>)}</select> : <p className="text-sm font-medium [overflow-wrap:anywhere]">{wan?.name || wan?.id}</p>}
        <Button size="sm" variant="ghost" disabled={!wan} onClick={() => {
          if (!wan) return
          const url = URL.createObjectURL(new Blob([usageCSV(wan, zone, shown.captured_at)], { type: 'text/csv;charset=utf-8' }))
          const link = document.createElement('a'); link.href = url; link.download = 'fireproxy-wan-usage.csv'; document.body.append(link); link.click(); link.remove(); window.setTimeout(() => URL.revokeObjectURL(url), 1000)
        }}>Download CSV</Button>
      </div> : <p className="text-sm text-muted-foreground">No WAN usage reported by the source.</p>}
      {wan ? <UsageReport wan={wan} timezone={zone} captured={shown.captured_at} /> : null}
    </> : null}
    <p className="text-xs text-muted-foreground">Current reported billing cycle. Historical cycles and plan editing are unavailable from this source.</p>
  </div>
}

export function UsageReport({ wan, timezone, captured }: { wan: UsageWAN; timezone: string; captured: number }) {
  const coverage = usageCoverage(wan)
  const maximum = Math.max(1, ...wan.points.flatMap(point => [point.upload ?? 0, point.download ?? 0]))
  const total = wan.upload == null || wan.download == null ? undefined : wan.upload + wan.download
  const label = (stamp?: number) => eventDate(stamp, timezone)
  return <div className="space-y-3">
    <p className="text-xs text-muted-foreground">{wan.begin && wan.end && wan.end > wan.begin ? `${label(wan.begin)} – ${label(wan.end)}` : 'Billing period unavailable'} · {timezone}</p>
    <Card className="min-w-0 gap-0 py-0"><CardContent className="flex flex-wrap gap-x-8 gap-y-3 px-4 py-3">{[['Upload', wan.upload], ['Download', wan.download], ['Total', total], ['Bucket average', coverage.average]].map(([name, value]) => <div key={name}><p className="font-mono text-xl tabular-nums">{fmtBytes(value as number | undefined)}</p><p className="text-xs text-muted-foreground">{name}</p></div>)}</CardContent></Card>
    <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Reported day buckets</h2><span className="text-xs"><span className="text-chart-1">Upload</span> / <span className="text-chart-2">download</span> <span className="text-muted-foreground">· bytes</span></span></div>
      {wan.points.length ? <>
        <svg role="img" aria-label="Reported daily WAN traffic" viewBox="0 0 640 150" className="h-36 w-full" preserveAspectRatio="none">
          {wan.points.map((point, index) => { const step = 640 / wan.points.length; return <g key={point.timestamp}><title>{`${label(point.timestamp)} · upload ${fmtBytes(point.upload)} · download ${fmtBytes(point.download)}`}</title>{(['upload', 'download'] as const).map((direction, offset) => point[direction] == null ? <line key={direction} x1={index * step + step * (0.2 + offset * 0.4)} x2={index * step + step * (0.2 + offset * 0.4)} y1={143} y2={149} stroke="currentColor" strokeDasharray="1 2" /> : <rect key={direction} x={index * step + step * (0.05 + offset * 0.45)} y={145 - (point[direction]! / maximum) * 140} width={step * 0.4} height={(point[direction]! / maximum) * 140} className={direction === 'upload' ? 'fill-chart-1' : 'fill-chart-2'} />)}</g> })}
          <line x1={0} x2={640} y1={145} y2={145} stroke="currentColor" opacity={0.2} />
        </svg>
        <div className="flex flex-wrap justify-between gap-2 text-xs text-muted-foreground"><span>{label(wan.points[0]!.timestamp)}</span><span>{label(wan.points[wan.points.length - 1]!.timestamp)}</span></div>
        <details className="text-xs"><summary className="cursor-pointer text-muted-foreground">Bucket values · {wan.points.length}</summary><ul className="divide-y pt-2">{wan.points.map(point => <li key={point.timestamp} className="flex flex-wrap justify-between gap-x-4 gap-y-1 py-2"><span>{label(point.timestamp)}</span><span>↑ {fmtBytes(point.upload)} · ↓ {fmtBytes(point.download)}</span></li>)}</ul></details>
      </> : <p className="text-sm text-muted-foreground">Daily buckets unavailable. Reported totals are shown above when supplied.</p>}
      {coverage.mismatch ? <p className="text-xs text-amber-400">Returned bucket sums differ from reported totals.</p> : null}
      <details className="text-xs text-muted-foreground"><summary className="cursor-pointer">Coverage and units</summary><p className="pt-1">Bucket timestamps and bytes are reported by the router. Missing values remain unknown. The router may zero-fill absent counters; zeros do not establish collection coverage. The most recent bucket may be partial. Bucket average divides the sum by {wan.points.length} returned buckets only when both directions are present in every bucket.</p></details>
    </CardContent></Card>
    <p className="text-xs text-muted-foreground">Read {label(captured)}</p>
  </div>
}
