import { useEffect,useRef,useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { fmtBytes } from '@/lib/format'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isRemoteNeighbors,type RemoteNeighbors } from '@/lib/device-remote-neighbors'

export function DeviceRemoteNeighbors({mac,timeZone}:{mac:string;timeZone?:string}) {
 const [view,setView]=useState<RemoteNeighbors|null>(null),[busy,setBusy]=useState(false),[message,setMessage]=useState('')
 const active=useRef<AbortController|null>(null)
 useEffect(()=>()=>active.current?.abort(),[])
 const read=async()=>{if(active.current)return;const c=new AbortController();active.current=c;setBusy(true);setMessage('');try{const r=await api(`/v1/fw-app/devices/${encodeURIComponent(mac)}/remote-neighbors`,{signal:c.signal});if(!r.ok)throw Error('Stored peer summaries could not be read.');const data:unknown=await r.json();if(!isRemoteNeighbors(data,mac))throw Error('Stored peer response could not be verified.');if(!c.signal.aborted)setView(data)}catch(e){if(!c.signal.aborted)setMessage(`${e instanceof Error?e.message:'Read failed.'}${view?' Showing the previous observation.':' Coverage is unknown.'}`)}finally{if(!c.signal.aborted){active.current=null;setBusy(false)}}}
 const zone=alarmZone(timeZone)
 return <section className="space-y-2 rounded border p-3"><div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Stored non-local peer summaries</h2><Button size="sm" variant="secondary" disabled={busy} onClick={()=>void read()}>{busy?'Reading…':view?'Read peers again':'Read stored peers'}</Button></div><p className="text-xs text-muted-foreground">Router-retained flow aggregates, pruned by count and recency. Entries can be old, missing or removed; these are not current connections or complete traffic. The retention period is not a selected time window.</p>{message?<p role="status" className="text-sm text-destructive">{message}</p>:null}{view?<><p className="text-xs text-muted-foreground">{view.neighbors.length} shown · {view.omitted} invalid or excess rows withheld · {zone}.</p>{view.neighbors.length?<div className="max-h-64 overflow-auto"><table className="w-full text-left text-xs"><thead><tr><th>Peer address</th><th>Reported count</th><th>Sent by device</th><th>Received by device</th><th>Last aggregated</th><th>Summed duration (seconds)</th></tr></thead><tbody>{view.neighbors.map(n=><tr key={n.address}><td className="py-1 pr-2">{n.address}</td><td className="pr-2">{n.count??'Unknown'}</td><td className="pr-2">{fmtBytes(n.sent_bytes)}</td><td className="pr-2">{fmtBytes(n.received_bytes)}</td><td className="pr-2">{n.last?eventDate(n.last,zone):'Unknown'}</td><td>{n.duration??'Unknown'}</td></tr>)}</tbody></table></div>:<p className="text-xs text-muted-foreground">No peer records returned; coverage is unknown.</p>}</>:!busy?<p className="text-xs text-muted-foreground">No peer observation requested.</p>:<p role="status" className="text-xs">Reading peers…</p>}</section>
}
