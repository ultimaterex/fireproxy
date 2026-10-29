import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { fmtBytes } from '@/lib/format'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'
import { isUsageView, isUsageHistoryView, usageDayLayout, displayedUsage, normalizedUsageWAN, usageSum, usageCoverage, usageCSV, type UsageView, type UsageWAN, type UsageHistoryView } from '@/lib/usage'

export function UsageDetail({ anon, timeZone, onPlan }: { anon: Anon | null; timeZone?: string; onPlan?: () => void }) {
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('usage.planReturnFocus', true, true)
  const heading = useRecordHeadingFocus('usage')
  const [view, setView] = useState<UsageView | null>(null)
  const [history, setHistory] = useState<UsageHistoryView | null>(null)
  const [historyFailed, setHistoryFailed] = useState(false)
  const [historyUnavailable, setHistoryUnavailable] = useState(false)
  const [currentBusy, setCurrentBusy] = useState(true)
  const [historyBusy, setHistoryBusy] = useState(true)
  const busy = currentBusy || historyBusy
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [revision, setRevision] = useState(0)
  const [id, setId] = useNavigationViewState('usage.wan', '')
  const [cycle, setCycle] = useNavigationViewState('usage.cycle', 'current')
  useEffect(() => {
    const controller = new AbortController()
    let currentDefault = '', historyDefault = ''
    const current = async () => {
      setCurrentBusy(true); setFailed(false); setUnsupported(false)
      try {
        const response = await api('/v1/fw-app/usage', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isUsageView(next)) throw new Error('invalid current usage')
        if (!controller.signal.aborted) {
          setView(next)
          currentDefault = next.wans[0]?.id || ''
        }
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setCurrentBusy(false) }
    }
    const historical = async () => {
      setHistoryBusy(true); setHistoryFailed(false); setHistoryUnavailable(false)
      try {
        const response = await api('/v1/fw-app/usage/history', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setHistoryUnavailable(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isUsageHistoryView(next)) throw new Error('invalid stored usage')
        if (!controller.signal.aborted) { setHistory(next); historyDefault = next.wans[0]?.id || '' }
      } catch { if (!controller.signal.aborted) setHistoryFailed(true) }
      finally { if (!controller.signal.aborted) setHistoryBusy(false) }
    }
    void Promise.allSettled([current(), historical()]).then(() => { if (!controller.signal.aborted) setId(value => value || currentDefault || historyDefault) })
    return () => controller.abort()
  }, [revision, setId])
  const inventory = [...(view?.wans ?? [])]
  for (const wan of history?.wans ?? []) if (!inventory.some(item => item.id === wan.id)) inventory.push({ id: wan.id, name: wan.name, points: [] })
  const selected = id ? inventory.findIndex(wan => wan.id === id) : inventory.length ? 0 : -1
  const unavailableSelection = !!id && selected < 0
  const selectedId = inventory[selected]?.id ?? (id || undefined)
  const currentWAN = view?.wans.find(wan => wan.id === selectedId)
  const stored = history?.wans.find(wan => wan.id === selectedId)
  const cycles = stored?.cycles ?? []
  const historical = cycle !== 'current'
  const rawWAN = historical ? cycles.find(wan => String(wan.begin) === cycle) : currentWAN
  const captured = historical ? history?.captured_at : view?.captured_at
  const shown = displayedUsage({ wans: inventory, captured_at: captured ?? 0 }, anon)
  const wan = rawWAN ? displayedUsage({ wans: [rawWAN], captured_at: captured ?? 0 }, anon).wans[0] : undefined
  const shownCycles = displayedUsage({ wans: cycles, captured_at: captured ?? 0 }, anon).wans
  const zone = alarmZone(timeZone || view?.timezone || history?.timezone)
  return <div ref={container} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">WAN data usage</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => setRevision(value => value + 1)}>Refresh</Button></div>
    {onPlan ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="plan" onClick={() => { remember('plan'); onPlan() }}>Billing plan</Button> : null}
    {currentBusy && view ? <p role="status" className="text-sm text-muted-foreground">Refreshing current WAN usage; showing the previous response.</p> : null}
    {historyBusy && history ? <p role="status" className="text-sm text-muted-foreground">Refreshing stored cycles; showing the previous response.</p> : null}
    {failed ? <p role="status" className="text-sm text-destructive">WAN usage could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {historyFailed ? <p role="status" className="text-sm text-muted-foreground">Stored cycles could not be refreshed{history ? '; showing the previous response.' : '.'}</p> : null}
    {historyUnavailable ? <p role="status" className="text-xs text-muted-foreground">Stored billing cycles are unavailable on this server.{history ? ' Showing previous stored cycles.' : ''}</p> : null}
    {unsupported ? <p role="status" className="text-sm text-muted-foreground">Daily WAN usage is unavailable on this server.{view ? ' Showing previous current-cycle observations.' : ''}</p> : null}
    {busy && !view && !history ? <ContentSkeleton label="Loading WAN usage" variant="cards" rows={2} /> : view || history ? <>
      {shown.wans.length ? <div className="flex flex-wrap items-center justify-between gap-2">
        {shown.wans.length > 1 || unavailableSelection ? <select aria-label="Usage WAN" value={selected} onChange={e => { const next = inventory[Number(e.target.value)]; if (next) setId(next.id) }} className="max-w-full rounded-md border bg-background px-2 py-1.5 text-sm">{unavailableSelection ? <option value={-1} disabled>Selected WAN unavailable</option> : null}{shown.wans.map((item, index) => <option key={item.id} value={index}>{item.name || item.id}</option>)}</select> : <p className="text-sm font-medium [overflow-wrap:anywhere]">{shown.wans[0]?.name || shown.wans[0]?.id}</p>}
        <select aria-label="Billing cycle" value={historical ? String(cycles.findIndex(item => String(item.begin) === cycle)) : 'current'} onChange={e => { if (selectedId) setId(selectedId); setCycle(e.target.value === 'current' ? 'current' : String(cycles[Number(e.target.value)]?.begin)) }} className="max-w-full rounded-md border bg-background px-2 py-1.5 text-sm">
          <option value="current">Current cycle</option>{historical && !rawWAN ? <option value="-1" disabled>Selected stored cycle unavailable</option> : null}{shownCycles.map((item, index) => <option key={index} value={index}>Cycle starting {eventDate(item.begin, zone)}</option>)}
        </select>
        <Button size="sm" variant="ghost" disabled={!wan} onClick={() => {
          if (!wan) return
          const url = URL.createObjectURL(new Blob([usageCSV(wan, zone, shown.captured_at, historical)], { type: 'text/csv;charset=utf-8' }))
          const link = document.createElement('a'); link.href = url; link.download = 'fireproxy-wan-usage.csv'; document.body.append(link); link.click(); link.remove(); window.setTimeout(() => URL.revokeObjectURL(url), 1000)
        }}>Download CSV</Button>
      </div> : <p className="text-sm text-muted-foreground">{busy ? 'Reading available WAN inventories…' : view && history ? 'Loaded current and stored responses contain no WANs.' : view ? 'Loaded current response contains no WANs; stored inventory is unavailable.' : 'Loaded stored response contains no WANs; current inventory is unavailable.'}</p>}
      {wan ? <UsageReport wan={wan} timezone={zone} captured={shown.captured_at} historical={historical} precisionUnavailable={rawWAN ? usageCoverage(rawWAN).precisionUnavailable : false} /> : <p className="text-sm text-muted-foreground">{unavailableSelection ? busy ? 'Reading selected WAN usage…' : 'Selected WAN is no longer reported. Choose another WAN to view its usage.' : historical ? 'Selected stored cycle is unavailable for this WAN.' : 'Current cycle is unavailable for this WAN.'}</p>}
      {stored?.omitted ? <p className="text-xs text-muted-foreground">{stored.omitted} invalid historical records omitted.</p> : null}
    </> : null}
    <p className="text-xs text-muted-foreground">Current and retained billing cycles only. Missing cycles and historical end boundaries are not inferred. Billing plan settings are separate from observed usage.</p>
  </div>
}

export function UsageReport({ wan: input, timezone, captured, historical = false, precisionUnavailable = false }: { wan: UsageWAN; timezone: string; captured: number; historical?: boolean; precisionUnavailable?: boolean }) {
  const coverage = usageCoverage(input)
  const wan = normalizedUsageWAN(input)
  const zone = alarmZone(timezone)
  const layout = usageDayLayout(wan.points, zone)
  const maximum = Math.max(1, ...wan.points.flatMap(point => [point.upload ?? 0, point.download ?? 0]))
  const total = usageSum([wan.upload, wan.download])
  const label = (stamp?: number) => eventDate(stamp, zone)
  return <div className="space-y-3">
    <p className="text-xs text-muted-foreground">{historical && wan.begin ? `Stored cycle starting ${label(wan.begin)} · end not reported` : wan.begin && wan.end && wan.end > wan.begin ? `${label(wan.begin)} – ${label(wan.end)}` : 'Billing period unavailable'} · {zone}</p>
    <Card className="min-w-0 gap-0 py-0"><CardContent className="flex flex-wrap gap-x-8 gap-y-3 px-4 py-3">{[['Upload', wan.upload], ['Download', wan.download], ['Total', total], ['Bucket average', coverage.average]].map(([name, value]) => <div key={name}><p className="font-mono text-xl tabular-nums">{fmtBytes(value as number | undefined)}</p><p className="text-xs text-muted-foreground">{name}</p></div>)}</CardContent></Card>
    <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Reported day buckets</h2><span className="text-xs"><span className="text-sky-400">Upload</span> / <span className="text-chart-2">download</span> <span className="text-muted-foreground">· bytes</span></span></div>
      {wan.points.length ? <>
        <svg data-usage-slot-count={layout?.slots} role="img" aria-label="Reported daily WAN traffic" viewBox="0 0 640 150" className="h-36 w-full" preserveAspectRatio="none">
          {wan.points.map((point, index) => { const step = 640 / (layout?.slots ?? wan.points.length), position = layout?.offsets[index] ?? index; return <g data-usage-day-offset={layout?.offsets[index]} key={point.timestamp}><title>{`${label(point.timestamp)} · upload ${fmtBytes(point.upload)} · download ${fmtBytes(point.download)}`}</title>{(['upload', 'download'] as const).map((direction, offset) => point[direction] == null ? <line key={direction} x1={position * step + step * (0.2 + offset * 0.4)} x2={position * step + step * (0.2 + offset * 0.4)} y1={143} y2={149} stroke="currentColor" strokeDasharray="1 2" /> : <rect key={direction} x={position * step + step * (0.05 + offset * 0.45)} y={145 - (point[direction]! / maximum) * 140} width={step * 0.4} height={(point[direction]! / maximum) * 140} className={direction === 'upload' ? 'fill-sky-400' : 'fill-chart-2'} />)}</g> })}
          <line x1={0} x2={640} y1={145} y2={145} stroke="currentColor" opacity={0.2} />
        </svg>
        {layout?.missing ? <p className="text-xs text-muted-foreground">{layout.missing} calendar {layout.missing === 1 ? 'date has' : 'dates have'} no returned bucket between observations. Collection coverage is unknown.</p> : !layout ? <p className="text-xs text-muted-foreground">Calendar spacing is unavailable for these timestamps; bars follow returned order.</p> : null}
        <div className="flex flex-wrap justify-between gap-2 text-xs text-muted-foreground"><span>{label(wan.points[0]!.timestamp)}</span><span>{label(wan.points[wan.points.length - 1]!.timestamp)}</span></div>
        <details className="text-xs"><summary className="min-h-6 cursor-pointer rounded py-1 text-muted-foreground focus-visible:outline-2 focus-visible:outline-ring">Bucket values · {wan.points.length}</summary><ul className="divide-y pt-2">{wan.points.map(point => <li key={point.timestamp} className="flex flex-wrap justify-between gap-x-4 gap-y-1 py-2"><span>{label(point.timestamp)}</span><span>Upload {point.upload == null ? 'Unknown' : fmtBytes(point.upload)} · download {point.download == null ? 'Unknown' : fmtBytes(point.download)}</span></li>)}</ul></details>
      </> : <p className="text-sm text-muted-foreground">Daily buckets unavailable. Reported totals are shown above when supplied.</p>}
      {coverage.mismatch ? <p className="text-xs text-amber-400">Returned bucket sums differ from reported totals.</p> : null}
      {coverage.precisionUnavailable || precisionUnavailable ? <p className="text-xs text-muted-foreground">Some byte values or sums are invalid or exceed reliable numeric precision. Affected totals and averages are unavailable.</p> : null}
      <details className="text-xs text-muted-foreground"><summary className="min-h-6 cursor-pointer rounded py-1 focus-visible:outline-2 focus-visible:outline-ring">Coverage and units</summary><p className="pt-1">Bucket timestamps and bytes are reported by the router. Missing values remain unknown. The router may zero-fill absent counters; zeros do not establish collection coverage. {historical ? 'Historical collection coverage is not supplied.' : 'The most recent bucket may be partial.'} Bucket average divides the sum by {wan.points.length} returned buckets only when both directions are present in every bucket.</p></details>
    </CardContent></Card>
    <p className="text-xs text-muted-foreground">Read {label(captured)}</p>
  </div>
}
