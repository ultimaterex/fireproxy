import { useCallback, useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { api } from '@/lib/api'
import { isAnonymityOn, subscribeAnonymity } from '@/lib/anonymity-on'
import type { FwAppStatus } from '@/lib/types'

export function AccessPane() {
  const [status, setStatus] = useState<FwAppStatus | null>(null)
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const [anonymous, setAnonymous] = useState(isAnonymityOn)
  useEffect(() => subscribeAnonymity(() => setAnonymous(isAnonymityOn())), [])
  const load = useCallback(async () => {
    setBusy(true)
    setFailed(false)
    try {
      const response = await api('/v1/fw-app/status')
      if (!response.ok) throw new Error('status unavailable')
      setStatus(await response.json() as FwAppStatus)
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }, [])
  useEffect(() => { void load() }, [load])
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-sm text-muted-foreground">Other paired apps and phones are unavailable from this source.</p>
      <Button size="sm" variant="secondary" disabled={busy} onClick={() => void load()}>Refresh</Button>
    </div>
    {failed ? <p role="status" className="text-sm text-destructive">Connector status could not be refreshed{status ? '; showing the previous response.' : '.'}</p> : null}
    {status ? <ConnectorStatus status={status} anonymous={anonymous} /> : <p className="text-sm text-muted-foreground">{busy ? 'Loading connector…' : 'Connector status unavailable'}</p>}
  </div>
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
      <p className="border-t px-4 py-3 text-xs text-muted-foreground">Local pairing status only. Connection checks are reported from the last check; Refresh does not probe the router.</p>
    </CardContent>
  </Card>
}
