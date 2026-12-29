import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { fmtBytes } from '@/lib/format'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isDeviceUsage, type DeviceUsage } from '@/lib/device-usage'

export function DeviceBillingUsage({ mac, timeZone }: { mac: string; timeZone?: string }) {
 const [view,setView] = useState<DeviceUsage | null>(null), [busy,setBusy] = useState(false), [error,setError] = useState('')
 const active = useRef<AbortController | null>(null)
 useEffect(() => () => active.current?.abort(), [])
 const capture = async () => {
  if (active.current) return
  const controller = new AbortController(); active.current = controller; setBusy(true); setError('')
  try {
   const response = await api(`/v1/fw-app/devices/${encodeURIComponent(mac)}/usage`, { signal: controller.signal })
   if (!response.ok) throw Error('Device billing-cycle usage could not be read.')
   const next: unknown = await response.json()
   if (!isDeviceUsage(next,mac)) throw Error('Device usage response could not be verified.')
   if (!controller.signal.aborted) setView(next)
  } catch (err) { if (!controller.signal.aborted) setError(`${err instanceof Error ? err.message : 'Device usage failed.'}${view ? ' Showing the previous observation.' : ' Coverage is unknown.'}`) }
  finally { if (!controller.signal.aborted) { active.current=null; setBusy(false) } }
 }
 const zone=alarmZone(timeZone)
 return <section className="space-y-2 rounded border p-3"><div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Device billing-cycle usage</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void capture()}>{busy ? 'Reading…' : view ? 'Read usage again' : 'Read device usage'}</Button></div><p className="text-xs text-muted-foreground">Explicit read of router-reported device traffic. Missing buckets, source retention and collection errors can make the observation incomplete; it is not a billing guarantee.</p>{error ? <p role="status" className="text-sm text-destructive">{error}</p> : null}{busy ? <p role="status" className="text-xs">Reading usage{view ? '; showing the previous observation.' : '…'}</p> : null}{view ? <><p className="text-xs text-muted-foreground">Cycle: {view.begin ? eventDate(view.begin,zone) : 'Unknown'} to {view.end ? eventDate(view.end,zone) : 'Unknown'} · {zone}</p><p className="text-sm">Upload {fmtBytes(view.upload)} · Download {fmtBytes(view.download)}</p><details className="text-xs"><summary className="cursor-pointer py-1">Daily observations ({view.points.length})</summary><div className="max-h-48 overflow-auto"><table className="w-full text-left"><thead><tr><th>Bucket</th><th>Upload</th><th>Download</th></tr></thead><tbody>{view.points.map(p => <tr key={p.timestamp}><td>{eventDate(p.timestamp,zone)}</td><td>{fmtBytes(p.upload)}</td><td>{fmtBytes(p.download)}</td></tr>)}</tbody></table></div></details></> : !busy ? <p className="text-xs text-muted-foreground">No device usage observation requested.</p> : null}</section>
}
