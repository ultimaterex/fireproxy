import { useEffect, useRef, useState } from 'react'
import { AlarmBrowser, AlarmDetail } from '@/components/AlarmBrowser'
import { Button } from '@/components/ui/button'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import { anonymizeAlarms, type Anon, type CidrMap } from '@/lib/anonymity'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isRetainedAlarms, type RetainedAlarms, type RetainedAlarmState } from '@/lib/retained-alarms'
import type { AlarmSample } from '@/lib/types'

export function AlarmSourcePicker({ source, onChange }: { source: string; onChange: (source: string) => void }) {
  return <label className="flex flex-wrap items-center gap-2 text-sm">Alarm source<select aria-label="Alarm source" className="max-w-full rounded-md border bg-background px-2 py-1.5" value={source} onChange={event => onChange(event.target.value)}><option value="loaded">Loaded response</option><option value="retained">Retained capture</option></select></label>
}

export function RetainedAlarmCoverage({ view, anon, timeZone }: { view: RetainedAlarms; anon: Anon | null; timeZone?: string }) {
  const zone = alarmZone(timeZone)
  const readAt = Date.parse(view.read_at) / 1000
  return <div className="space-y-1 text-xs text-muted-foreground">
    <p role="status">{view.complete ? 'All inventoried retained alarms captured.' : 'Incomplete retained capture; missing records are not zero alarms.'}</p>
    <p>{view.inventory_rows} inventoried · {view.alarms.length} captured · {view.missing} missing · {view.unexpected} unexpected · {view.omitted} omitted.</p>
    {view.membership_changed ? <p>Alarm membership changed during acquisition. Capture again to compare a newer inventory.</p> : null}
    {view.inventory_rows > view.limit ? <p>Inventory exceeds the {view.limit}-record acquisition limit. No alarm summaries were acquired.</p> : null}
    <p>Read {eventDate(anon ? anon.shiftTS(readAt) : readAt, zone)} · {zone}</p>
    <details><summary className="min-h-6 cursor-pointer py-1">Retained capture coverage</summary><div className="space-y-1 pt-1"><p>Checks summaries against the router's {view.state} alarm ID inventory before and after acquisition, up to {view.limit} records. This is not an atomic snapshot or complete historical-period population; deleted or expired records are unavailable.</p><p>Charts and date filters use event time. Archive time, review status, MSP totals and AI/optimizer reasons are not established. A complete retained capture does not establish these denominators.</p><p>Read-only capture. Alarm actions and active bell counts remain separate.</p></div></details>
  </div>
}

export function RetainedAlarmCapture({ state, view, onCaptured, anon, cidrs = [], timeZone, nowMs, selectedAid, onOpen, onDevice }: {
  state: RetainedAlarmState; view?: RetainedAlarms; onCaptured: (view: RetainedAlarms) => void
  anon: Anon | null; cidrs?: CidrMap[]; timeZone?: string; nowMs?: number; selectedAid?: number
  onOpen: (alarm: AlarmSample) => void; onDevice?: (mac: string, label: string) => void
}) {
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  const capture = async () => {
    if (request.current) return
    const controller = new AbortController()
    request.current = controller
    setBusy(true); setFailure(null)
    try {
      const response = await api(`/v1/fw-app/alarms/retained?state=${state}`, { signal: controller.signal })
      if (response.status === 404) throw Error('Retained alarm capture is unavailable on this server.')
      if (!response.ok) throw Error('Retained alarm capture could not be read.')
      const next: unknown = await response.json()
      if (!isRetainedAlarms(next, state)) throw Error('Retained alarm coverage could not be verified.')
      if (!controller.signal.aborted) onCaptured(next)
    } catch (error) {
      if (!controller.signal.aborted) setFailure(error instanceof Error ? error.message : 'Retained alarm capture failed.')
    } finally {
      if (!controller.signal.aborted) { request.current = null; setBusy(false) }
    }
  }
  const alarms = view ? anon ? anonymizeAlarms(anon, view.alarms, cidrs) : view.alarms : []
  const selected = selectedAid == null ? null : alarms.find(alarm => alarm.aid === selectedAid)
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Retained {state} alarms</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void capture()}>{busy ? 'Capturing…' : view ? 'Capture again' : 'Capture retained alarms'}</Button></div>
    <p className="text-xs text-muted-foreground">Explicit read of retained router records. Captures stay in memory for this application session; opening this view does not acquire them.</p>
    {failure ? <p role="status" className="text-sm text-destructive">{failure}{view ? ' Showing the previous capture.' : ' Retained coverage is unknown.'}</p> : null}
    {busy && view ? <p role="status" className="text-xs text-muted-foreground">Reading a new inventory; showing the previous capture.</p> : null}
    {view ? <RetainedAlarmCoverage view={view} anon={anon} timeZone={timeZone} /> : busy ? <ContentSkeleton label="Capturing retained alarms" /> : <p className="text-sm text-muted-foreground">No retained capture acquired.</p>}
    {selectedAid != null ? selected ? <AlarmDetail alarm={selected} timeZone={alarmZone(timeZone)} onDevice={onDevice} /> : <p className="text-sm text-muted-foreground">This alarm is not in the retained capture.</p> : view ? <AlarmBrowser key={anon ? 'anonymous' : 'private'} statePrefix={`retained.${state}.${anon ? 'anonymous' : 'private'}`} alarms={alarms} activeCount={alarms.length} onOpen={onOpen} timeZone={timeZone} nowMs={nowMs} collectionLabel="Captured retained alarms" emptyLabel={view.complete ? 'No alarms in this retained inventory.' : 'No alarm summaries acquired. Coverage is incomplete.'} /> : null}
  </div>
}
