import { Card, CardContent } from '@/components/ui/card'
import { fmtBytes } from '@/lib/format'
import type { FlowBucket } from '@/lib/flows'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { eventDate } from '@/lib/upstream-events'

export function FlowHistogram({ bins, timeZone, coverage, stateKey, countLabel }: { bins: FlowBucket[]; timeZone?: string; coverage: string; stateKey: string; countLabel: string }) {
  const [metric, setMetric] = useNavigationViewState(`${stateKey}.metric`, 'records')
  if (!bins.length) return null
  const bytes = metric === 'bytes'
  const countMax = Math.max(...bins.map(bin => bin.count), 1)
  const byteValues = bins.flatMap(bin => [bin.upload, bin.download]).filter((value): value is number => value != null)
  const byteMax = Math.max(...byteValues, 1)
  const byteText = (value: number | undefined, overflow?: boolean) => overflow ? 'Unavailable (sum exceeds safe precision)' : value == null ? 'Unavailable' : fmtBytes(value)
  const contributors = (known: number | undefined, count: number) => known == null ? 'counter coverage not reported' : `${known}/${count} rows with counters`
  const date = (timestamp: number) => eventDate(timestamp, timeZone)
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-2 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><p className="text-xs text-muted-foreground">{coverage} by hour</p><label className="flex items-center gap-2 text-xs text-muted-foreground">Chart metric<select aria-label={`${coverage} chart metric`} className="max-w-full rounded-md border bg-background px-2 py-1" value={bytes ? 'bytes' : 'records'} onChange={e => setMetric(e.target.value)}><option value="records">Records</option><option value="bytes">Known bytes</option></select></label></div>
    <p className="text-xs text-muted-foreground">{bytes ? '▲ Upload · ▼ Download · bytes on one shared scale. Missing counters leave gaps; known zero uses a baseline.' : `${bins.reduce((sum, bin) => sum + bin.count, 0)} records · count scale`}</p>
    {bytes && !byteValues.length ? <p className="text-xs text-muted-foreground">Byte totals are unavailable for these records.</p> : <div role="img" aria-label={bytes ? `${coverage} known upload and download bytes by hour` : countLabel} className="flex h-14 items-end gap-1">
      {bins.map(bin => <div key={bin.timestamp} className="flex h-full min-w-0 flex-1 items-end gap-px" title={`${date(bin.timestamp)} · ${bin.count} records · upload ${byteText(bin.upload, bin.upload_overflow)} · download ${byteText(bin.download, bin.download_overflow)}`}>
        {bytes ? <>{[['upload', bin.upload], ['download', bin.download]].map(([direction, amount]) => typeof amount === 'number' ? <div key={direction} className={`min-w-0 flex-1 rounded-t ${direction === 'upload' ? 'bg-chart-2' : 'bg-chart-3'}`} style={{ height: `${amount === 0 ? 2 : Math.max(2, amount / byteMax * 100)}%` }} /> : <div key={direction} className="min-w-0 flex-1" />)}</> : <div className="min-w-0 flex-1 rounded-t bg-chart-2" style={{ height: `${bin.count / countMax * 100}%` }} />}
      </div>)}
    </div>}
    <div className="flex justify-between gap-3 text-[10px] text-muted-foreground"><span className="max-w-1/2 [overflow-wrap:anywhere]">{date(bins[0]!.timestamp)}</span><span className="max-w-1/2 text-right [overflow-wrap:anywhere]">{date(bins[bins.length - 1]!.timestamp + 3600)}</span></div>
    <details className="text-xs"><summary className="cursor-pointer text-muted-foreground">Hourly values · {timeZone || 'UTC'}</summary><p className="pt-2 text-muted-foreground">One-hour buckets begin at the displayed time. Only buckets containing records are shown; omitted hours do not establish zero traffic. Bytes are sums of the reported counters, relative to the listed device, not throughput rates or a complete traffic total.</p><ul className="mt-2 divide-y">{bins.map(bin => <li key={bin.timestamp} className="space-y-1 py-2 [overflow-wrap:anywhere]"><p>{date(bin.timestamp)} · {bin.count} records</p><p className="text-muted-foreground">▲ Upload {byteText(bin.upload, bin.upload_overflow)} · {contributors(bin.upload_rows, bin.count)}</p><p className="text-muted-foreground">▼ Download {byteText(bin.download, bin.download_overflow)} · {contributors(bin.download_rows, bin.count)}</p></li>)}</ul></details>
  </CardContent></Card>
}
