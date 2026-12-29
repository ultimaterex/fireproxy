import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isDeviceAppUsage, type DeviceAppUsage as View } from '@/lib/device-app-usage'
export function DeviceAppUsage({ mac, timeZone }: { mac: string; timeZone?: string }) {
 const [view,setView] = useState<View | null>(null), [busy,setBusy] = useState(false), [error,setError] = useState('')
 const active=useRef<AbortController | null>(null)
 useEffect(() => () => active.current?.abort(), [])
 const read=async () => {
  if (active.current) return
  const controller=new AbortController();active.current=controller;setBusy(true);setError('')
  try { const response=await api(`/v1/fw-app/devices/${encodeURIComponent(mac)}/app-time-usage`,{signal:controller.signal});if(!response.ok)throw Error('App-time usage could not be read.');const data:unknown=await response.json();if(!isDeviceAppUsage(data,mac))throw Error('App-time usage response could not be verified.');if(!controller.signal.aborted)setView(data) }
  catch(e){if(!controller.signal.aborted)setError(`${e instanceof Error ? e.message : 'App-time usage failed.'}${view ? ' Showing the previous observation.' : ' Coverage is unknown.'}`)}
  finally {if(!controller.signal.aborted){active.current=null;setBusy(false)}}
 }
 const zone=alarmZone(timeZone)
 return <section className="space-y-2 rounded border p-3"><div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Reported app time</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void read()}>{busy ? 'Reading…' : view ? 'Read app time again' : 'Read last hour'}</Button></div><p className="text-xs text-muted-foreground">Explicit device-scoped observation of supported app activity in the last hour. Missing source buckets and unsupported apps are not proof of no activity. Total and unique minutes are router-reported measures; this is not complete browsing history.</p>{error ? <p role="status" className="text-sm text-destructive">{error}</p> : null}{busy ? <p role="status" className="text-xs">Reading app time{view ? '; showing the previous observation.' : '…'}</p> : null}{view ? <><p className="text-xs text-muted-foreground">Requested {eventDate(view.begin,zone)} to {eventDate(view.end,zone)} · {zone}.{view.omitted ? ` ${view.omitted} invalid or excess apps omitted.` : ''}</p>{view.apps.length ? <div className="overflow-x-auto"><table className="w-full text-left text-xs"><thead><tr><th>App</th><th>Category</th><th>Total minutes</th><th>Unique minutes</th></tr></thead><tbody>{view.apps.map(a => <tr key={a.id}><td className="py-1">{a.id}</td><td>{a.category || 'Unknown'}</td><td>{a.total_minutes ?? 'Unknown'}</td><td>{a.unique_minutes ?? 'Unknown'}</td></tr>)}</tbody></table></div> : <p className="text-xs text-muted-foreground">No app rows returned; coverage is unknown.</p>}</> : !busy ? <p className="text-xs text-muted-foreground">No app-time observation requested.</p> : null}</section>
}
