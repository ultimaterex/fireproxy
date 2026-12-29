import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { api } from '@/lib/api'
import { isDNSObservation, type DNSObservation } from '@/lib/dns-observation'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'

export function DNSAnswerRows({ view, timeZone }: { view: DNSObservation; timeZone?: string }) {
  return <div className="space-y-3 text-sm">
    <p className="[overflow-wrap:anywhere]">Observed hostname: {view.hostname}</p>
    {(['a', 'aaaa'] as const).map(key => {
      const family = view[key]
      return <section key={key} className="space-y-1 border-t pt-2" aria-label={`${key.toUpperCase()} resolver observation`}>
        <h3 className="font-medium">{key.toUpperCase()} · {key === 'a' ? 'IPv4' : 'IPv6'}</h3>
        {family.status === 'answers' ? <ul className="space-y-1 [overflow-wrap:anywhere]">{family.addresses.map(address => <li key={address}>{address}</li>)}</ul> : <p>{family.status === 'timeout' ? 'Resolver query timed out.' : family.status === 'failed' ? 'Resolver query failed; addresses are unknown.' : 'Resolver returned no addresses or reported the name missing.'}</p>}
        {family.omitted ? <p className="text-xs text-muted-foreground">{family.omitted} additional addresses omitted.</p> : null}
        {family.invalid ? <p className="text-xs text-muted-foreground">{family.invalid} invalid or wrong-family addresses withheld; the response may be incomplete.</p> : null}
        <p className="text-xs text-muted-foreground">Observed {eventDate(Date.parse(family.observed_at) / 1000, alarmZone(timeZone))}</p>
      </section>
    })}
  </div>
}

export function DNSAnswerObservation({ timeZone }: { timeZone?: string }) {
  const [view, setView] = useState<DNSObservation | null>(null)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  const observe = async () => {
    if (request.current) return
    const controller = new AbortController(); request.current = controller
    setBusy(true); setFailed(false)
    try {
      const response = await api('/v1/fw-app/ddns/dns-observation', { signal: controller.signal })
      if (!response.ok) throw Error('unavailable')
      const next: unknown = await response.json()
      if (!isDNSObservation(next)) throw Error('invalid observation')
      if (!controller.signal.aborted) setView(next)
    } catch {
      if (!controller.signal.aborted) setFailed(true)
    } finally {
      if (!controller.signal.aborted) { request.current = null; setBusy(false) }
    }
  }
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Server resolver observations</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void observe()}>{busy ? 'Observing…' : 'Observe DNS answers'}</Button></div>
    <p className="text-xs text-muted-foreground">Explicit A/AAAA lookup of the router’s reported hostname using the FireProxy server’s system resolver. This may send DNS queries; it does not request a DDNS update or contact the returned addresses.</p>
    {failed ? <p role="status" className="text-sm text-destructive">DNS answers could not be observed.{view ? ' Showing the previous observation.' : ' Addresses are unknown.'}</p> : busy ? <p role="status" className="text-sm text-muted-foreground">Reading resolver answers{view ? '; showing the previous observation.' : '…'}</p> : null}
    {view ? <DNSAnswerRows view={view} timeZone={timeZone} /> : !busy && !failed ? <p className="text-sm text-muted-foreground">No DNS observation requested.</p> : null}
    <p className="text-xs text-muted-foreground">Answers may come from OS host mappings or cached, split-horizon or stale DNS. They do not prove authoritative publication, propagation to other resolvers, the intended WAN address or a successful correlated update. A missing answer does not establish that no published record exists.</p>
  </CardContent></Card>
}
