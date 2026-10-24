import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { eventDate } from '@/lib/upstream-events'

export type AdBlockStatsView = {
  total_24h?: number; total_7d?: number; total_hits?: number
  last_reset?: number; last_hit?: number
  daily?: { timestamp: number; hits: number }[]; daily_omitted?: number
}
const count = (value?: number) => Number.isSafeInteger(value) && value! >= 0 ? value!.toLocaleString() : 'Unknown'

export function AdBlockStats({ view, anon, timeZone }: { view: AdBlockStatsView; anon?: Anon | null; timeZone?: string }) {
  const at = (value?: number) => value && Number.isFinite(value) && value > 0 ? eventDate(anon ? anon.shiftTS(value) : value, timeZone) : 'Unknown'
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 p-4">
    <h2 className="text-sm font-medium">Reported Ad Block hits</h2>
    <dl className="grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-3">{[
      ['24 hourly buckets', count(view.total_24h)], ['7 daily buckets', count(view.total_7d)], ['Accumulated hits', count(view.total_hits)],
      ['Last reported hit', at(view.last_hit)], ['Last reported reset', at(view.last_reset)],
    ].map(([label, value]) => <div key={label} className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="text-sm [overflow-wrap:anywhere]">{value}</dd></div>)}</dl>
    <p className="text-xs text-muted-foreground">Router-reported counters can return zero after a metrics read failure. Totals may be adjusted by the router; they do not establish complete coverage or effective device protection.</p>
    <details><summary className="min-h-6 cursor-pointer text-sm">Reported daily buckets</summary>
      <p className="my-2 text-xs text-muted-foreground">Exact bucket timestamps in {timeZone || 'browser timezone'}. The current bucket can be partial; missing buckets are not filled with zero.</p>
      {view.daily == null ? <p className="text-sm text-muted-foreground">Daily buckets unavailable.</p> : view.daily.length === 0 ? <p className="text-sm text-muted-foreground">No daily buckets reported.</p> : <dl className="mt-2 space-y-2">{view.daily.slice(0, 7).map((row, index) => <div key={index} className="flex flex-wrap justify-between gap-x-4 gap-y-1 text-sm"><dt>{at(row.timestamp)}</dt><dd>{count(row.hits)} hits</dd></div>)}</dl>}
      {view.daily_omitted ? <p className="mt-2 text-xs text-muted-foreground">{view.daily_omitted.toLocaleString()} invalid, duplicate or additional bucket rows omitted.</p> : null}
    </details>
  </CardContent></Card>
}
