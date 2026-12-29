import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { api } from '@/lib/api'
import { isDNSAuthorityView, type DNSAuthorityView, type AuthorityFamily } from '@/lib/dns-authority'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'

function Family({ view, label }: { view: AuthorityFamily; label: string }) {
  const status: Record<string, string> = { alias: 'Authoritative alias observed; target address records were not followed.', name_error: 'Authoritative name-error response with an enclosing SOA.', no_data: 'Authoritative response reports no records of this type, with an enclosing SOA.', unverified_empty: 'Empty answer without sufficient negative evidence.', server_error: 'Authority reported a DNS error.', non_authoritative: 'Response was not authoritative.', invalid: 'Response could not be verified.', timeout: 'Query timed out.', failed: 'Query failed.', no_public_endpoint: 'No public nameserver endpoint available.' }
  return <section className="space-y-1 border-t pt-2 text-sm"><h4 className="font-medium">{label}</h4>{view.status === 'records' ? <ul className="space-y-1">{view.records.map(row => <li key={row.address} className="[overflow-wrap:anywhere]">{row.address} <span className="text-xs text-muted-foreground">· TTL {row.ttl}s</span></li>)}</ul> : <p>{status[view.status]}</p>}{view.alias ? <p className="[overflow-wrap:anywhere]">Alias: {view.alias}</p> : null}{view.omitted ? <p className="text-xs text-muted-foreground">{view.omitted} additional records omitted.</p> : null}</section>
}
export function DNSAuthorityRows({ view, timeZone }: { view: DNSAuthorityView; timeZone?: string }) {
  return <div className="space-y-3 text-sm"><p className="[overflow-wrap:anywhere]">Hostname: {view.hostname}{view.zone ? ` · discovered zone ${view.zone}` : ''}</p>{view.authorities.length ? view.authorities.map(row => <section key={row.name} className="space-y-2 rounded-md border p-3"><h3 className="font-medium [overflow-wrap:anywhere]">{row.name}</h3><p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">Queried endpoint: {row.endpoint || 'Unavailable'}</p><Family label="A · IPv4" view={row.a} /><Family label="AAAA · IPv6" view={row.aaaa} /></section>) : <p>Authority discovery {view.discovery === 'not_found' ? 'returned no nameservers' : view.discovery === 'timeout' ? 'timed out' : 'failed'}. Published records remain unknown.</p>}{view.authorities_omitted ? <p className="text-xs text-muted-foreground">{view.authorities_omitted} discovered nameservers were outside the four-server observation limit.</p> : null}<p className="text-xs text-muted-foreground">Observed {eventDate(Date.parse(view.read_at) / 1000, alarmZone(timeZone))}</p></div>
}
export function DNSAuthorityObservation({ timeZone }: { timeZone?: string }) {
  const [view, setView] = useState<DNSAuthorityView | null>(null), [busy, setBusy] = useState(false), [failed, setFailed] = useState(false)
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])
  const observe = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller; setBusy(true); setFailed(false)
    try {
      const response = await api('/v1/fw-app/ddns/authoritative-observation', { signal: controller.signal })
      if (!response.ok) throw Error('unavailable')
      const body: unknown = await response.json()
      if (!isDNSAuthorityView(body)) throw Error('invalid')
      if (!controller.signal.aborted) setView(body)
    } catch { if (!controller.signal.aborted) setFailed(true) }
    finally { if (!controller.signal.aborted) { active.current = null; setBusy(false) } }
  }
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3"><div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Authoritative DNS observations</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void observe()}>{busy ? 'Observing authorities…' : 'Observe authoritative DNS'}</Button></div><p className="text-xs text-muted-foreground">Explicitly discover nameservers through the server resolver, then query one public endpoint per nameserver directly for A/AAAA records with recursion disabled. No DDNS update or address reachability probe is requested.</p>{failed ? <p role="status" className="text-sm text-destructive">Authoritative observations could not be verified.{view ? ' Showing the previous observation.' : ' Published records remain unknown.'}</p> : busy ? <p role="status" className="text-sm text-muted-foreground">Reading authoritative responses{view ? '; showing the previous observation.' : '…'}</p> : null}{view ? <DNSAuthorityRows view={view} timeZone={timeZone} /> : !busy && !failed ? <p className="text-sm text-muted-foreground">No authoritative observation requested.</p> : null}<p className="text-xs text-muted-foreground">An authoritative response is identified by its DNS authority flag and exact record owner. DNSSEC is not validated. These bounded observations do not prove every server or resolver agrees, global propagation, intended WAN selection, or ownership/success of a DDNS update. Alias targets are reported separately.</p></CardContent></Card>
}
