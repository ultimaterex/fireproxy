import { useEffect, useRef, useState } from 'react'
import { ArchiveMembership } from '@/components/ArchiveMembership'
import { AlarmBrowser, AlarmDetail } from '@/components/AlarmBrowser'
import { AlarmSourcePicker, RetainedAlarmCapture } from '@/components/RetainedAlarmCapture'
import type { RetainedAlarms } from '@/lib/retained-alarms'
import { ContentSkeleton } from '@/components/Skeleton'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { anonymizeAlarms, type Anon, type CidrMap } from '@/lib/anonymity'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isAlarmArchiveView, type AlarmArchiveView } from '@/lib/alarm-archive'
import type { AlarmSample } from '@/lib/types'
import { useNavigationViewState } from '@/lib/navigation-view-state'

export function AlarmArchive({ retainedCapture, onCaptured, anon, cidrs = [], timeZone, nowMs, selectedAid, selectedRetained = false, onAlarm, onDevice }: {
  retainedCapture?: RetainedAlarms; onCaptured: (capture: RetainedAlarms) => void
  anon: Anon | null; cidrs?: CidrMap[]; timeZone?: string; nowMs?: number; selectedAid?: number; selectedRetained?: boolean
  onAlarm: (alarm: AlarmSample, source?: 'retained') => void; onDevice?: (mac: string, label: string) => void
}) {
  const [savedSource, setAlarmSource] = useNavigationViewState('alarmArchive.source', 'loaded')
  const alarmSource = selectedRetained || savedSource === 'retained' ? 'retained' : 'loaded'
  const [view, setView] = useState<AlarmArchiveView | null>(null)
  const [busy, setBusy] = useState(true), [failed, setFailed] = useState(false), [unsupported, setUnsupported] = useState(false), [revision, setRevision] = useState(0)
  const heading = useRef<HTMLHeadingElement>(null)
  const [returnRecord] = useNavigationViewState(anon ? 'alarms.anonymous.returnFocus' : 'alarms.returnFocus', '')
  useEffect(() => {
    if (selectedAid != null || returnRecord && busy && !view) return
    if (document.activeElement === document.body || document.activeElement === document.documentElement) heading.current?.focus({ preventScroll: true })
  }, [selectedAid, returnRecord, busy, view])
  useEffect(() => {
    if (alarmSource === 'retained') return
    const controller = new AbortController()
    void (async () => {
      setBusy(true); setFailed(false); setUnsupported(false)
      try {
        const response = await api('/v1/fw-app/alarms/archived', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) setUnsupported(true); return }
        if (!response.ok) throw Error('unavailable')
        const next: unknown = await response.json()
        if (!isAlarmArchiveView(next)) throw Error('invalid archive response')
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [revision, alarmSource])
  const alarms = view ? (anon ? anonymizeAlarms(anon, view.alarms, cidrs) : view.alarms) : []
  const selected = alarms.find(alarm => alarm.aid === selectedAid)
  const zone = alarmZone(timeZone)
  const readAt = view ? (anon ? anon.shiftTS(view.read_at) : view.read_at) : undefined
  if (alarmSource === 'retained') return <div className="space-y-3">
    <h1 className="text-lg font-semibold">Archived alarms</h1>
    {selectedAid == null ? <AlarmSourcePicker source={alarmSource} onChange={setAlarmSource} /> : null}
    <RetainedAlarmCapture state="archived" view={retainedCapture} onCaptured={onCaptured} anon={anon} cidrs={cidrs} timeZone={timeZone} nowMs={nowMs} selectedAid={selectedAid} onOpen={alarm => onAlarm(alarm, 'retained')} onDevice={onDevice} />
  </div>
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">{selectedAid == null ? <h1 ref={heading} tabIndex={-1} className="text-lg font-semibold outline-none">Archived alarms</h1> : <h2 className="text-sm font-medium">Archived alarm summary</h2>}<Button size="sm" variant="secondary" disabled={busy} onClick={() => setRevision(value => value + 1)}>Reload archive</Button></div>
    <AlarmSourcePicker source={alarmSource} onChange={setAlarmSource} />
    {selectedAid == null ? <ArchiveMembership anon={anon} timeZone={timeZone} /> : null}
    <p className="text-xs text-muted-foreground">Firewalla retained archive · read-only · up to 500 returned entries.</p>
    {busy && view ? <p role="status" className="text-sm text-muted-foreground">Refreshing archive; showing the previous response.</p> : null}
    {failed || unsupported ? <p role="status" className="text-sm text-muted-foreground">{unsupported ? 'Archived alarm reads are unavailable on this server.' : 'Archived alarms could not be refreshed.'}{view ? ' Showing the previous response.' : ' Archive coverage is unknown.'}</p> : null}
    {view ? <>{view.limit_reached || view.omitted > 0 ? <p className="text-xs text-muted-foreground">{view.limit_reached ? 'Response limit may have been reached. ' : ''}{view.omitted > 0 ? `${view.omitted} invalid, duplicate or excess rows omitted.` : ''}</p> : null}<details className="text-xs text-muted-foreground"><summary className="min-h-6 cursor-pointer py-1">Archive coverage</summary><div className="space-y-1 pt-2"><p>{view.response_rows} source rows returned; {view.omitted} invalid, duplicate or excess rows omitted.{view.limit_reached ? ' The response limit may have been reached.' : ''} Short and empty responses do not prove complete retention.</p><p>The source returns the newest archive entries; missing and older records may be absent. Archived does not establish an AI, automatic or optimizer action.</p><p>Source order and the lower bound use archive time. Archive timestamps are not returned; chart, filters and displayed dates use the original event time. Local paging covers this loaded response only.</p><p>These are loaded summaries; no active-alarm query, archive action, restore or optimizer control is requested. Active bell counts are separate.</p></div></details><p className="text-xs text-muted-foreground">Read {eventDate(readAt, zone)} · {zone}</p></> : null}
    {selectedAid != null ? selected ? <><p className="text-xs text-muted-foreground">Loaded archived record · event date shown; archive date and reason are unavailable.</p><AlarmDetail alarm={selected} timeZone={zone} onDevice={onDevice} /></> : busy && !view ? <ContentSkeleton label="Loading archived alarm summary" /> : <div className="space-y-2"><h1 className="text-lg font-semibold">Archived record unavailable</h1><p className="text-sm text-muted-foreground">This archived record is not in the loaded response. Its current presence or retention is not established.</p></div> : view ? <AlarmBrowser key={anon ? 'anonymous' : 'private'} statePrefix={anon ? 'alarms.anonymous' : 'alarms'} alarms={alarms} activeCount={alarms.length} onOpen={onAlarm} timeZone={zone} nowMs={nowMs} collectionLabel="Loaded archived alarms" emptyLabel="No archived observations in this response. Retention coverage is unknown." /> : busy ? <ContentSkeleton label="Loading archived alarms" /> : null}
  </div>
}
