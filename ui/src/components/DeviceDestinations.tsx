import { Card, CardContent } from '@/components/ui/card'
import { Flag } from '@/components/Flag'
import { fmtBytes } from '@/lib/format'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'
import type { DeviceDestinations, DeviceTraffic, DestinationCoverage } from '@/lib/types'

const timestamp = (n: number) => Number.isSafeInteger(n) && n > 0 && n < 253402300800
const count = (n: number) => Number.isSafeInteger(n) && n >= 0 ? n : undefined
const bytes = (n?: number) => n != null && Number.isSafeInteger(n) && n >= 0 ? n : undefined
function coverageText(value?: DestinationCoverage) {
  if (!value) return 'Coverage unavailable.'
  const display = (n: number) => count(n) == null ? 'Unknown' : n
  return `${display(value.read)} of 24 hourly reads succeeded; ${display(value.unavailable)} failed; ${display(value.empty_or_missing)} empty or missing sets; ${display(value.limit_reached)} reached the response limit; ${display(value.invalid)} invalid or unsafe observations omitted.`
}

export function DeviceDestinationsCard({ value, history, timeZone }: { value: DeviceDestinations; history?: DeviceTraffic; timeZone?: string }) {
  const zone = alarmZone(timeZone)
  const period = timestamp(value.begin) && timestamp(value.end) && value.end > value.begin
  const aligned = period && history?.begin === value.begin && history.end === value.end
  const rows = Array.isArray(value.rows) ? value.rows.filter(row => typeof row.id === 'string' && typeof row.name === 'string' && row.id && row.name).slice(0, 8) : []
  return <Card className="@container min-w-0 gap-0 py-0" data-device-destinations=""><CardContent className="space-y-3 px-4 py-4 sm:px-6">
    <h2 className="text-sm font-medium">Sampled destinations</h2>
    <p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{period ? `${eventDate(value.begin, zone)} – ${eventDate(value.end, zone)} · ${zone}` : 'Reported period unavailable'}</p>
    <p className="text-xs text-muted-foreground">{aligned ? 'Same requested hourly window as device traffic.' : 'A shared time window with device traffic is not established.'} Aggregate processing may lag; the current hour can be absent.</p>
    {rows.length ? <div className="divide-y">{rows.map(row => <div key={row.id} className="flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 py-3 text-sm">
      <div className="min-w-0 flex-1 basis-36"><p className="font-mono [overflow-wrap:anywhere]">{row.name}</p>{row.region || row.country ? <p className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground"><Flag cc={row.country} />{row.region || row.country}</p> : null}</div>
      <dl className="flex shrink-0 gap-3 text-right text-xs tabular-nums"><div><dt className="text-muted-foreground">Upload</dt><dd className="font-mono">{fmtBytes(bytes(row.upload))}</dd></div><div><dt className="text-muted-foreground">Download</dt><dd className="font-mono">{fmtBytes(bytes(row.download))}</dd></div></dl>
    </div>)}</div> : <p className="text-sm text-muted-foreground">No destination observations in the loaded sample. This does not establish zero traffic.</p>}
    <details className="text-xs text-muted-foreground"><summary className="cursor-pointer py-1">Sample coverage</summary><div className="space-y-2 pt-2"><p>Up to 8 destinations by observed bytes, from at most 80 system aggregate rows per direction per hour. This is a bounded subset, not a complete device ranking or connection history. A direction with no observation is unknown, not zero.</p><p><strong className="font-medium">Upload: </strong>{coverageText(value.upload)}</p><p><strong className="font-medium">Download: </strong>{coverageText(value.download)}</p><p>Empty and missing aggregate sets cannot be distinguished by this read. Successful reads and short responses do not prove complete coverage; aggregation and upstream retention can omit traffic.</p></div></details>
  </CardContent></Card>
}
