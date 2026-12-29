import { isAccessStatus, isAccessView, type AccessClient, type AccessView } from '@/lib/access'
export type { AccessClient } from '@/lib/access'
import { useCallback, useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { Flame } from 'lucide-react'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'
import { api } from '@/lib/api'
import { isAnonymityOn, subscribeAnonymity } from '@/lib/anonymity-on'
import type { FwAppStatus } from '@/lib/types'

export function AccessPane({ timeZone }: { timeZone?: string }) {
  const [status, setStatus] = useState<FwAppStatus | null>(null)
  const [view, setView] = useState<AccessView | null>(null)
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const request = useRef<AbortController | null>(null)
  const [anonymous, setAnonymous] = useState(isAnonymityOn)
  useEffect(() => subscribeAnonymity(() => setAnonymous(isAnonymityOn())), [])
  const load = useCallback(async () => {
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    setBusy(true)
    setFailed(false)
    setUnsupported(false)
    try {
      const inventory = await api('/v1/fw-app/access', { signal: controller.signal })
      if (controller.signal.aborted) return
      if (inventory.ok) {
        const result: unknown = await inventory.json()
        if (controller.signal.aborted) return
        if (!isAccessView(result)) throw new Error('invalid inventory')
        setUnsupported(false)
        setView(result)
        setStatus(result.status)
        return
      }
      if (inventory.status !== 404) throw new Error('inventory unavailable')
      // The fallback has no inventory identity or pairing generation. An older
      // inventory cannot safely be attributed to the independently read status.
      setView(null)
      setUnsupported(true)
      const response = await api('/v1/fw-app/status', { signal: controller.signal })
      if (controller.signal.aborted) return
      if (!response.ok) throw new Error('status unavailable')
      const result: unknown = await response.json()
      if (controller.signal.aborted) return
      if (!isAccessStatus(result)) throw new Error('invalid status')
      setStatus(result)
    } catch {
      if (controller.signal.aborted) return
      // A failed refresh cannot establish that prior principals still belong
      // to the current pairing, even when a previous status said paired.
      setView(null)
      setFailed(true)
    } finally {
      if (!controller.signal.aborted) setBusy(false)
    }
  }, [])
  useEffect(() => { void load(); return () => request.current?.abort() }, [load])
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-sm text-muted-foreground">{busy && !status ? 'Reading paired app inventory.' : view?.inventory ? 'Paired apps reported by the router. Membership may be cached.' : 'Other paired apps and phones are unavailable from this source.'}</p>
      <Button size="sm" variant="secondary" disabled={busy} onClick={() => void load()}>Refresh</Button>
    </div>
    {busy && view?.inventory ? <p role="status" className="text-sm text-muted-foreground">Refreshing access; showing the previous inventory.</p> : null}
    {failed ? <p role="status" className="text-sm text-destructive">Access could not be refreshed{status ? '; showing previous connector status. Paired app inventory is unavailable.' : '. Connector and paired app status are unknown.'}</p> : null}
    {unsupported ? <p role="status" className="text-sm text-muted-foreground">Paired app inventory is unavailable on this server. Connector status is read separately.</p> : null}
    {status ? <ConnectorStatus status={status} anonymous={anonymous} /> : busy ? <ContentSkeleton label="Loading connector access" rows={2} /> : <p className="text-sm text-muted-foreground">Connector status unavailable</p>}
    {view?.inventory ? <PairedClients clients={view.inventory.clients} anonymous={anonymous} refreshedAt={view.refreshed_at} omitted={view.inventory.omitted} timeZone={timeZone} /> : null}
  </div>
}

export function PairedClients({ clients, anonymous, refreshedAt, omitted, timeZone }: { clients: AccessClient[]; anonymous: boolean; refreshedAt?: string; omitted?: number; timeZone?: string }) {
  const zone = alarmZone(timeZone)
  const date = (seconds?: number) => !seconds || !Number.isFinite(seconds) || !Number.isFinite(new Date(seconds * 1000).getTime()) ? '—' : anonymous ? 'Hidden' : eventDate(seconds, zone)
  const ordered = [...clients].sort((a, b) => Number(!!b.self) - Number(!!a.self) || a.id.localeCompare(b.id))
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
    <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-4 py-3"><h2 className="text-sm font-medium">Reported paired apps · {clients.length}</h2>{refreshedAt ? <span className="text-xs text-muted-foreground">Snapshot {date(Date.parse(refreshedAt) / 1000)}</span> : null}</div>
    {clients.length ? <ul className="divide-y">{ordered.map(client => <li key={client.id} className="space-y-2 px-4 py-3 text-sm [overflow-wrap:anywhere]">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1"><span className="font-medium">{anonymous ? 'Paired app' : client.name || 'Unnamed app'}</span>{client.self ? <span className="inline-flex items-center gap-1 rounded bg-muted px-2 py-0.5 text-xs text-muted-foreground"><Flame aria-hidden="true" className="size-3 text-orange-400" />This connector</span> : null}</div>
      <dl className="flex flex-wrap gap-x-6 gap-y-1 text-xs"><div className="flex flex-wrap gap-x-2"><dt className="text-muted-foreground">Last visit</dt><dd>{date(client.last_visit)}</dd></div><div className="flex flex-wrap gap-x-2"><dt className="text-muted-foreground">Last paired</dt><dd>{date(client.paired_at)}</dd></div></dl>
      <details className="text-xs text-muted-foreground"><summary className="min-h-6 cursor-pointer rounded py-1 focus-visible:outline-2 focus-visible:outline-ring">Principal details</summary><dl className="space-y-1 pt-1"><div><dt>App ID</dt><dd>{anonymous ? 'Identity hidden' : client.id}</dd></div>{client.identity ? <div><dt>Account</dt><dd>{anonymous ? 'user@example.com' : client.identity}</dd></div> : null}</dl></details>
    </li>)}</ul> : <p className="px-4 py-3 text-sm text-muted-foreground">{omitted ? 'No readable paired app records in this snapshot.' : 'No paired apps reported in this snapshot.'}</p>}
    <p className="border-t px-4 py-3 text-xs text-muted-foreground">Times · {zone}. Last visit records app requests, not continuous presence. Client types and access levels are not reported.{!clients.some(client => client.self) ? ' This connector was not identified in the reported inventory.' : ''}{omitted ? ` ${omitted} duplicate or invalid records omitted.` : ''}</p>
  </CardContent></Card>
}

// This endpoint describes this installation directly. Never identify a client by its display name.
export function ConnectorStatus({ status, anonymous }: { status: FwAppStatus; anonymous: boolean }) {
  const connection = status.state === 'lan-ok' ? 'LAN OK' : status.state === 'lan-down' ? 'LAN down' : status.state === 'error' ? 'Unavailable' : 'Not checked'
  const rows = [
    { label: 'Local pairing', value: status.paired ? 'Paired' : status.state === 'unpaired' ? 'Not paired' : 'Unavailable' },
    { label: 'Last connection check', value: connection },
    ...(status.paired && status.device_name ? [{ label: 'Display name', value: anonymous ? 'Connector' : status.device_name }] : []),
    ...(status.paired && status.email ? [{ label: 'Account', value: anonymous ? 'user@example.com' : status.email }] : []),
    ...(status.paired && status.box_ip ? [{ label: 'Box IP', value: anonymous ? 'Hidden' : status.box_ip }] : []),
  ]
  return <Card className="min-w-0 gap-0 py-0">
    <CardContent className="px-0">
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
        <h2 className="text-sm font-medium">FireProxy connector</h2>
        <span className="rounded bg-muted px-2 py-0.5 text-xs text-muted-foreground">This installation</span>
      </div>
      <dl className="divide-y">{rows.map(row => <div key={row.label} className="flex flex-wrap justify-between gap-x-5 gap-y-1 px-4 py-2 text-sm">
        <dt className="text-muted-foreground">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.value}</dd>
      </div>)}</dl>
      <p className="border-t px-4 py-3 text-xs text-muted-foreground">Local pairing status only. Connection status reflects the last connection check.</p>
    </CardContent>
  </Card>
}
