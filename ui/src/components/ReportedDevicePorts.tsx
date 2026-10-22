import { Card, CardContent } from '@/components/ui/card'
import { eventDate } from '@/lib/upstream-events'
import type { DevicePorts } from '@/lib/types'

export function ReportedDevicePorts({ value }: { value?: DevicePorts }) {
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0">
    <h2 className="px-4 py-3 text-sm font-medium">Reported device ports</h2>
    <p className="px-4 py-2 text-xs text-muted-foreground">Saved observation: {value?.observed_at == null ? 'Unknown' : eventDate(value.observed_at, 'UTC')} · UTC</p>
    {(['tcp', 'udp'] as const).map(protocol => {
      const report = value?.protocols.find(entry => entry.protocol === protocol)
      return <div key={protocol} className="space-y-1 px-4 py-3 text-sm"><h3 className="text-xs font-medium uppercase text-muted-foreground">{protocol}</h3><p className="[overflow-wrap:anywhere]">{!report ? 'Not reported' : report.ports.length ? report.ports.join(', ') : report.invalid || report.omitted ? 'No validated ports in returned entries' : 'No ports listed in saved observation'}</p>{report?.omitted || report?.invalid ? <p className="text-xs text-muted-foreground">{report.omitted || 0} entries omitted by display limit · {report.invalid || 0} invalid entries excluded</p> : null}</div>
    })}
    <p className="px-4 py-3 text-xs text-muted-foreground">Saved host metadata only; no scan is started. Listed ports do not establish current availability, external exposure or vulnerability coverage.{value?.invalid_protocols ? ` ${value.invalid_protocols} invalid protocol arrays excluded.` : ''}</p>
  </CardContent></Card>
}
