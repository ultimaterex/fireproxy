import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { eventDate } from '@/lib/upstream-events'

export type ExternalScanView = {
  wans: { id: string; state?: 'idle' | 'scanning'; started?: number; ended?: number; reported_batches?: number
    reports?: { index: number; reported_entries?: number; ports?: number[]; entries_omitted?: number; invalid_entries?: number }[]
    reports_omitted?: number; invalid_reports?: number }[]
  wans_omitted?: number; invalid_wans?: number
}

export function PassiveExternalScan({ view, anon, timeZone }: { view?: ExternalScanView; anon: Anon | null; timeZone?: string }) {
  const at = (value?: number) => value == null ? 'Unknown' : eventDate(anon ? anon.shiftTS(value) : value, timeZone)
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0">
    <h2 className="px-4 py-3 text-sm font-medium">Stored external-scan observations</h2>
    {!view?.wans.length ? <p className="px-4 py-3 text-sm text-muted-foreground">{view ? 'No WAN observations in this snapshot.' : 'External-scan observations unavailable.'}</p> : view.wans.map((wan, index) => <div key={wan.id} className="space-y-2 px-4 py-3 text-sm">
      <h3 className="min-w-0 font-medium [overflow-wrap:anywhere]">{anon ? `WAN ${index + 1}` : wan.id}</h3>
      <dl className="flex flex-wrap gap-x-6 gap-y-2">{[['Reported state', wan.state === 'scanning' ? 'Scanning' : wan.state === 'idle' ? 'Idle' : 'Unknown'], ['Started', at(wan.started)], ['Ended', at(wan.ended)], ['Stored response batches', wan.reported_batches == null ? 'Unknown' : String(wan.reported_batches)]].map(([label, value]) => <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd>{value}</dd></div>)}</dl>
      {wan.reports?.map(report => <details key={report.index} className="rounded-md border px-3 py-2 text-xs"><summary className="min-h-6 cursor-pointer">Response {report.index + 1} · {report.reported_entries == null ? 'Entry count unknown' : `${report.reported_entries} reported entries`}</summary><p className="pt-2 [overflow-wrap:anywhere]">Reported port identifiers: {report.ports?.length ? report.ports.join(', ') : 'None validated in this response'}</p>{report.entries_omitted || report.invalid_entries ? <p className="pt-1 text-muted-foreground">{report.entries_omitted || 0} entries omitted by display limit · {report.invalid_entries || 0} invalid entries excluded</p> : null}</details>)}
      {wan.reports_omitted || wan.invalid_reports ? <p className="text-xs text-muted-foreground">{wan.reports_omitted || 0} response batches omitted by display limit · {wan.invalid_reports || 0} invalid batches excluded</p> : null}
    </div>)}
    <p className="px-4 py-3 text-xs text-muted-foreground">Passive stored results only; no scan is started. Port identifiers do not establish protocol, service, current exposure or complete coverage. Idle or empty results do not establish a clean scan.{view?.wans_omitted || view?.invalid_wans ? ` ${view.wans_omitted || 0} WAN observations omitted by display limit; ${view.invalid_wans || 0} invalid observations excluded.` : ''}</p>
  </CardContent></Card>
}
