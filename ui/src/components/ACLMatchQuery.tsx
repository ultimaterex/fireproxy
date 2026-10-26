import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { isACLMatchView, type ACLMatchView } from '@/lib/acl-match'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'

export function ACLMatchResult({ view, timeZone }: { view: ACLMatchView; timeZone?: string }) {
  const rule = view.matched_rule
  return <div role="status" className="space-y-2 text-sm">
    <p>{rule ? `Reported matching rule #${rule.id} · ${rule.type} · ${rule.action ? `configured action: ${rule.action.replaceAll('_', ' ')}` : 'action not reported'}` : 'No matching rule reported. This does not mean the connection is allowed.'}</p>
    <p className="text-xs text-muted-foreground">Read {eventDate(Date.parse(view.read_at) / 1000, alarmZone(timeZone))}. Cached rules and ipsets may be incomplete or stale; source read failures can omit matches. This result does not verify observed enforcement, Ad Block, Safe Search, DAP or MSP protection.</p>
  </div>
}

// The private parent unmounts this component when identity/anonymity changes.
// No lookup is made until the user submits a complete hypothetical connection.
export function ACLMatchQuery({ mac, timeZone }: { mac: string; timeZone?: string }) {
  const [remote, setRemote] = useState('')
  const [remoteType, setRemoteType] = useState('ip')
  const [localPort, setLocalPort] = useState('')
  const [remotePort, setRemotePort] = useState('')
  const [protocol, setProtocol] = useState('tcp')
  const [direction, setDirection] = useState('outbound')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<{ view: ACLMatchView; tuple: string } | null>(null)
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])
  const validPort = (value: string) => /^\d+$/.test(value) && Number(value) >= 1 && Number(value) <= 65535
  const valid = !!remote.trim() && remote.trim().length <= 253 && validPort(localPort) && validPort(remotePort)
  const check = async (event: FormEvent) => {
    event.preventDefault()
    if (!valid || active.current) return
    const controller = new AbortController()
    active.current = controller
    setBusy(true); setError(''); setResult(null)
    const params = new URLSearchParams({ local_mac: mac, local_port: localPort, remote_type: remoteType, remote_value: remote.trim(), remote_port: remotePort, protocol, direction })
    const tuple = `${direction} · ${protocol.toUpperCase()} · device port ${localPort} · ${remote.trim()}:${remotePort}`
    try {
      const response = await api(`/v1/fw-app/protection/acl-match?${params}`, { signal: controller.signal })
      if (!response.ok) throw new Error(response.status === 400 ? 'Enter a valid literal address or domain and both ports.' : 'The router rule match is unavailable. No allow or block decision was established.')
      const view: unknown = await response.json()
      if (!isACLMatchView(view)) throw new Error('The router rule match response was invalid. No allow or block decision was established.')
      if (!controller.signal.aborted) setResult({ view, tuple })
    } catch (reason) {
      if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : 'Rule match unavailable.')
    } finally {
      if (!controller.signal.aborted) { active.current = null; setBusy(false) }
    }
  }
  return <details className="space-y-3 border-t pt-3">
    <summary className="min-h-7 cursor-pointer text-sm font-medium">Check a connection’s reported rule</summary>
    <p className="text-xs text-muted-foreground">Query the router’s cached ACL matcher for a hypothetical TCP or UDP connection. No traffic is sent to the destination. Both ports and direction are required.</p>
    <form onSubmit={event => void check(event)} className="space-y-3">
      <fieldset disabled={busy} className="grid gap-3 sm:grid-cols-2">
        <label className="space-y-1 text-sm"><span>Destination type</span><select className="block min-h-9 w-full rounded-md border bg-background px-2" value={remoteType} onChange={event => setRemoteType(event.target.value)}><option value="ip">IP address</option><option value="domain">Domain</option></select></label>
        <label className="space-y-1 text-sm"><span>Destination</span><Input value={remote} onChange={event => setRemote(event.target.value)} maxLength={253} placeholder={remoteType === 'ip' ? '192.0.2.1' : 'example.test'} required /></label>
        <label className="space-y-1 text-sm"><span>Device port</span><Input type="number" min={1} max={65535} value={localPort} onChange={event => setLocalPort(event.target.value)} required /></label>
        <label className="space-y-1 text-sm"><span>Destination port</span><Input type="number" min={1} max={65535} value={remotePort} onChange={event => setRemotePort(event.target.value)} required /></label>
        <label className="space-y-1 text-sm"><span>Protocol</span><select className="block min-h-9 w-full rounded-md border bg-background px-2" value={protocol} onChange={event => setProtocol(event.target.value)}><option value="tcp">TCP</option><option value="udp">UDP</option></select></label>
        <label className="space-y-1 text-sm"><span>Direction relative to device</span><select className="block min-h-9 w-full rounded-md border bg-background px-2" value={direction} onChange={event => setDirection(event.target.value)}><option value="outbound">Outbound</option><option value="inbound">Inbound</option></select></label>
      </fieldset>
      <Button size="sm" type="submit" disabled={busy || !valid}>{busy ? 'Checking reported rule…' : 'Check reported rule'}</Button>
    </form>
    {error ? <p role="alert" className="text-sm text-destructive">{error}</p> : null}
    {result ? <div className="space-y-2 [overflow-wrap:anywhere]"><p className="text-xs">Queried connection: {result.tuple}</p><ACLMatchResult view={result.view} timeZone={timeZone} /></div> : null}
  </details>
}
