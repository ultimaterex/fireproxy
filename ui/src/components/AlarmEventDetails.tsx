import type { ReactNode } from 'react'
import type { AlarmEvent, AlarmTransferPoint } from '@/lib/types'
import { Card, CardContent } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { alarmTime } from '@/lib/alarm-presentation'
import { fmtBytes } from '@/lib/format'
import { Flag } from '@/components/Flag'

function Section({ title, children }: { title: string; children: ReactNode }) {
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-4"><h2 className="text-sm font-medium">{title}</h2>{children}</CardContent></Card>
}
function Facts({ rows }: { rows: { label: string; value?: string }[] }) {
  return <dl className="space-y-3">{rows.filter((row) => row.value).map((row) => <div key={row.label} className="grid grid-cols-1 gap-1 text-sm sm:grid-cols-[7rem_minmax(0,1fr)] sm:gap-3"><dt className="text-xs text-muted-foreground sm:text-sm">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.value}</dd></div>)}</dl>
}
function EventChart({ points, timeZone }: { points: AlarmTransferPoint[]; timeZone?: string }) {
  const max = Math.max(1, ...points.flatMap((p) => [p.upload || 0, p.download || 0]))
  const start = points[0].ts, span = Math.max(1, points.at(-1)!.ts - start)
  const path = (key: 'upload' | 'download') => {
    let connected = false
    return points.map((p) => {
      const value = p[key]
      if (value == null) { connected = false; return '' }
      const command = connected ? 'L' : 'M'; connected = true
      return `${command}${12 + ((p.ts - start) / span) * 576},${160 - (value / max) * 144}`
    }).join(' ')
  }
  return <div className="min-w-0"><div className="mb-1 text-xs text-muted-foreground">{fmtBytes(max)}</div><svg className="block h-44 w-full" viewBox="0 0 600 180" role="img" aria-label="Recorded alarm transfer history"><path d="M12 160H588" stroke="currentColor" className="text-border" /><path d={path('upload')} stroke="#f97316" fill="none" strokeWidth="2" /><path d={path('download')} stroke="#38bdf8" fill="none" strokeWidth="2" /></svg><div className="flex flex-wrap justify-between gap-2 text-xs text-muted-foreground"><span>{alarmTime(start, timeZone)}</span><span>{alarmTime(points.at(-1)!.ts, timeZone)}</span></div><p className="mt-2 flex gap-4 text-xs"><span className="text-orange-400">↑ Upload</span><span className="text-sky-400">↓ Download</span></p></div>
}
export function AlarmEventDetails({ event, timeZone }: { event: AlarmEvent; timeZone?: string }) {
  const inbound = event.direction === 'inbound'
  const remote = [{ label: 'Domain / name', value: event.remote_name }, { label: 'IP', value: event.remote_ip }, { label: 'Port', value: event.remote_port }, { label: 'Region', value: event.country }]
  const connection = [{ label: 'Direction', value: inbound ? 'Inbound' : event.direction === 'outbound' ? 'Outbound' : undefined }, { label: 'Protocol', value: event.protocol?.toUpperCase() }, { label: 'Device port', value: event.device_port }]
  const transfer = [{ label: 'From', value: event.begin == null ? undefined : alarmTime(event.begin, timeZone) }, { label: 'To', value: event.end == null ? undefined : alarmTime(event.end, timeZone) }, { label: 'Duration', value: event.duration_seconds == null ? undefined : `${event.duration_seconds.toLocaleString()} s` }, { label: 'Upload', value: event.upload == null ? undefined : fmtBytes(event.upload) }, { label: 'Download', value: event.download == null ? undefined : fmtBytes(event.download) }, { label: 'Transferred', value: event.total == null ? undefined : fmtBytes(event.total) }, { label: 'Share', value: event.percentage }]
  const history = event.last24_history?.length ? event.last24_history : event.history
  return <>
    {event.result === 'block' ? <div className="flex items-center gap-2 rounded-lg border border-red-500/30 bg-red-500/10 px-4 py-3 text-sm font-medium text-red-400">Blocked{event.result_method === 'auto' ? <span className="text-xs font-normal">Automatically</span> : null}</div> : null}
    {remote.some((r) => r.value) ? <Section title={inbound ? 'Source' : event.direction === 'outbound' ? 'Destination' : 'Remote endpoint'}><Facts rows={remote} /></Section> : null}
    {connection.some((r) => r.value) ? <Section title="Connection"><Facts rows={connection} /></Section> : null}
    {event.category || event.reason || event.tags?.length ? <Section title="Reported intelligence"><Facts rows={[{ label: 'Category', value: event.category }, { label: 'Reason', value: event.reason }]} />{event.tags?.length ? <div className="flex flex-wrap gap-1.5">{event.tags.map((tag) => <Badge key={tag} variant="outline" className="max-w-full whitespace-normal [overflow-wrap:anywhere]">{tag}</Badge>)}</div> : null}</Section> : null}
    {transfer.some((r) => r.value) ? <Section title="Event transfer"><Facts rows={transfer} /></Section> : null}
    {history && history.length >= 2 ? <Section title={event.last24_history?.length ? 'Previous 24 hours' : 'Event transfer history'}><EventChart points={history} timeZone={timeZone} /></Section> : null}
    {event.destinations?.length ? <Section title="Top destinations"><div className="divide-y">{event.destinations.map((dest, index) => <div key={`${dest.name}-${index}`} className="flex min-w-0 items-center justify-between gap-3 py-2.5 text-sm"><div className="min-w-0 [overflow-wrap:anywhere]">{dest.name}{dest.country ? <span className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground"><Flag cc={dest.country} />{dest.country}</span> : null}</div><span className="shrink-0 font-mono text-xs tabular-nums">{fmtBytes(dest.bytes)}</span></div>)}</div></Section> : null}
  </>
}
