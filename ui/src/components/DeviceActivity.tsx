import { Card, CardContent } from '@/components/ui/card'
import { dapLabel, fmtBytes, fmtCount } from '@/lib/format'
import type { DAP, DeviceTraffic } from '@/lib/types'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'
import { reportedDAPCounts as dapCounts } from '@/lib/device-dap'
export { reportedDAPCounts as dapCounts } from '@/lib/device-dap'

const known = (n?: number) => n != null && Number.isFinite(n) && n >= 0 ? n : undefined

export function deviceTrafficPoints(history?: DeviceTraffic) {
  return (history?.points ?? []).filter((p) => Number.isFinite(p.ts) && p.ts > 0 && p.ts < 253402300800)
    .map((p) => ({ ts: p.ts, upload: known(p.upload), download: known(p.download) })).sort((a, b) => a.ts - b.ts).slice(-96)
}

export function DeviceTrafficCard({ history, upload, download, periodKnown, showHistory = true, title, timeZone }: { timeZone?: string; showHistory?: boolean; title?: string; history?: DeviceTraffic; upload?: number; download?: number; periodKnown: boolean }) {
  const zone = alarmZone(timeZone)
  const time = (ts: number) => new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', timeZone: zone }).format(new Date(ts * 1000))
  const points = showHistory ? deviceTrafficPoints(history) : []
  const up = history ? known(history.upload) : known(upload)
  const down = history ? known(history.download) : known(download)
  if (up == null && down == null && !points.some((p) => p.upload != null || p.download != null)) return null
  const maximum = Math.max(1, ...points.flatMap((p) => [p.upload ?? 0, p.download ?? 0]))
  const start = points[0]?.ts || 0
  const span = Math.max(1, (points.at(-1)?.ts || 0) - start)
  const path = (side: 'upload' | 'download') => {
    let previous: number | null = null
    return points.map((p) => {
      if (p[side] == null) { previous = null; return '' }
      const command = previous != null && p.ts - previous <= 3600 ? 'L' : 'M'
      previous = p.ts
      return `${command}${8 + (p.ts - start) / span * 584},${128 - p[side]! / maximum * 110}`
    }).join(' ')
  }
  return <Card className="min-w-0 gap-0 py-0" data-device-traffic=""><CardContent className="space-y-3 px-4 py-4 sm:px-6">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">{title || (history || periodKnown ? 'Traffic · past day' : 'Reported traffic')}</h2>{points.length ? <span className="text-xs text-muted-foreground" title="Hourly device samples; missing readings are gaps and the current hour may be incomplete">Hourly samples</span> : null}</div>
    {history ? <p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{history.begin > 0 && history.end > history.begin ? `${eventDate(history.begin, zone)} – ${eventDate(history.end, zone)}` : 'Reported period unavailable'} · {zone}</p> : null}
    <div className="grid grid-cols-2 gap-3"><div><p className="text-xs text-muted-foreground">Upload</p><p className="font-mono text-xl tabular-nums text-orange-400 sm:text-2xl">{fmtBytes(up)}</p></div><div><p className="text-xs text-muted-foreground">Download</p><p className="font-mono text-xl tabular-nums text-sky-400 sm:text-2xl">{fmtBytes(down)}</p></div></div>
    {points.length > 0 ? <><div className="relative rounded-md bg-muted/15 pt-5"><span className="absolute left-2 top-1 font-mono text-[10px] text-muted-foreground">{fmtBytes(maximum)} / hour</span><svg className="block h-32 w-full sm:h-40" viewBox="0 0 600 144" preserveAspectRatio="none" role="img" aria-label="Device upload and download by hour"><title>Device traffic in bytes per hourly bucket; missing readings remain gaps</title>{[18,73,128].map((y) => <path key={y} d={`M8 ${y}H592`} stroke="currentColor" className="text-border" strokeDasharray="3 5" />)}<path data-series="upload" d={path('upload')} fill="none" stroke="#fb923c" strokeWidth="2" vectorEffect="non-scaling-stroke" /><path data-series="download" d={path('download')} fill="none" stroke="#38bdf8" strokeWidth="2" vectorEffect="non-scaling-stroke" />{points.flatMap((p) => (['upload', 'download'] as const).map((key) => p[key] == null ? null : <circle key={`${p.ts}-${key}`} cx={8 + (p.ts - start) / span * 584} cy={128 - p[key]! / maximum * 110} r="2" fill={key === 'upload' ? '#fb923c' : '#38bdf8'}><title>{`${eventDate(p.ts, zone)} · ${key}: ${fmtBytes(p[key])}`}</title></circle>))}</svg><div className="flex justify-between px-2 pb-1 text-[10px] tabular-nums text-muted-foreground"><span>{time(start)}</span><span>{time(points.at(-1)!.ts)}</span></div></div>
      <details className="text-xs text-muted-foreground"><summary className="cursor-pointer py-1 focus-visible:outline-2 focus-visible:outline-ring">Hourly values · {zone}</summary><div className="mt-2 max-h-48 overflow-auto"><table className="w-full text-left tabular-nums"><thead><tr><th className="py-1 font-normal">Bucket start</th><th className="text-right font-normal">Upload</th><th className="text-right font-normal">Download</th></tr></thead><tbody>{points.map((p) => <tr key={p.ts}><td className="py-1 pr-2">{eventDate(p.ts, zone)}</td><td className="text-right">{fmtBytes(p.upload)}</td><td className="text-right">{fmtBytes(p.download)}</td></tr>)}</tbody></table></div></details></> : null}
  </CardContent></Card>
}

export function DeviceProtectionSummary({ dap, timeZone }: { dap: DAP; timeZone?: string }) {
  const counts = dapCounts(dap)
  const complete = counts.every((c) => c.value != null)
  const total = counts.reduce((n, c) => n + (c.value ?? 0), 0)
  const colors = { trusted: 'bg-sky-400', learned: 'bg-amber-400', blocked: 'bg-rose-400' }
  return <Card className="@container min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-4 sm:px-6">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Device Active Protect</h2><span className="text-xs text-muted-foreground" title={dap.reason}>{dapLabel(dap.status)}</span></div>
    {complete && total > 0 ? <div className="flex h-2 overflow-hidden rounded-full bg-muted" aria-hidden>{counts.map((c) => <span key={c.key} className={colors[c.key]} style={{ width: `${(c.value! / total) * 100}%` }} />)}</div> : null}
    <dl className="grid grid-cols-3 gap-2">{counts.map((c) => <div key={c.key}><dt className="text-xs capitalize text-muted-foreground">{c.key}</dt><dd className="mt-1 font-mono text-base tabular-nums">{fmtCount(c.value)}</dd></div>)}</dl>
    {dap.updated_at != null ? <p className="text-xs text-muted-foreground">Policy updated {eventDate(dap.updated_at, alarmZone(timeZone))} · {alarmZone(timeZone)}</p> : null}
  </CardContent></Card>
}
