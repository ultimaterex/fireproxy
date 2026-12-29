import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { AlertDialog } from 'radix-ui'
import { ContentSkeleton } from '@/components/Skeleton'
import { ShieldAlert } from 'lucide-react'

import { MSPAlarmCapture } from '@/components/MSPAlarmCapture'
import { AlarmBrowser, AlarmDetail } from '@/components/AlarmBrowser'
import { AlarmSourcePicker, RetainedAlarmCapture } from '@/components/RetainedAlarmCapture'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import type { RetainedAlarms } from '@/lib/retained-alarms'
import type { AlarmSample } from '@/lib/types'
import { SourceBadge } from '@/components/SourceBadge'
import { Button } from '@/components/ui/button'
import { anonymizeAlarms, type Anon, type CidrMap } from '@/lib/anonymity'
import { alarmCountLimited, formatAlarmCount } from '@/lib/alarms'
import { api } from '@/lib/api'
import type { AlarmsView } from '@/lib/types'

export function AlarmReadStatus({ busy, hasView, failed, unsupported }: { busy: boolean; hasView: boolean; failed: boolean; unsupported: boolean }) {
  if (busy && hasView) return <p role="status" className="text-sm text-muted-foreground">Refreshing alarms; showing the previous response.</p>
  if (unsupported) return <p role="status" className="text-sm text-muted-foreground">Alarm reads are unavailable on this server.{hasView ? ' Showing the previous response.' : ' The active alarm count is unknown.'}</p>
  if (failed) return <p role="status" className="text-sm text-destructive">Alarms could not be refreshed.{hasView ? ' Showing the previous response.' : ' The active alarm count is unknown.'}</p>
  return null
}

export function AlarmActionError({ error, anonymous }: { error: string | null; anonymous: boolean }) {
  if (!error) return null
  // A failed request may contain arbitrary upstream identifiers. A previously
  // displayed failure must also be safe if anonymity is enabled afterwards.
  return <p role="status" className="text-sm text-destructive">{anonymous ? 'Alarm action failed.' : error}</p>
}

export type AlarmActionState =
  | { kind: 'idle' }
  | { kind: 'confirmingAll' }
  | { kind: 'ignoringOne'; aid: number }
  | { kind: 'ignoringAll' }

export function isAlarmActionBusy(state: AlarmActionState): boolean {
  return state.kind === 'ignoringOne' || state.kind === 'ignoringAll'
}

export function AlarmsTab({
  controlLanOk, timeZone, nowMs, retainedCapture, onCaptured,
  selectedAid, selectedRetained = false, onSelectAlarm, onSelectDevice,
  onAlarmCount,
  onArchive,
  anon = null,
  cidrs = [],
}: {
  retainedCapture?: RetainedAlarms
  onCaptured: (capture: RetainedAlarms) => void
  timeZone?: string
  nowMs?: number
  controlLanOk: boolean
  selectedAid?: number
  selectedRetained?: boolean
  onSelectAlarm: (alarm: AlarmSample, source?: 'retained') => void
  onSelectDevice?: (mac: string, label: string) => void
  anon?: Anon | null
  cidrs?: CidrMap[]
  /** Push active count to the notifications bell after load/mutate. */
  onAlarmCount?: (count: number, limited: boolean) => void
  onArchive?: () => void
}) {
  const [savedSource, setAlarmSource] = useNavigationViewState('alarms.source', 'loaded')
  const alarmSource = selectedRetained || savedSource === 'retained' ? 'retained' : 'loaded'
  const [view, setView] = useState<AlarmsView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(true)
  const [readFailed, setReadFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [actionState, setActionState] = useState<AlarmActionState>({ kind: 'idle' })
  const [detail, setDetail] = useState<AlarmSample | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [detailFailed, setDetailFailed] = useState(false)
  const [detailRetry, setDetailRetry] = useState(0)
  const ignoreAllTrigger = useRef<HTMLButtonElement>(null)
  const loadControllerRef = useRef<AbortController | null>(null)

  const actionBusy = isAlarmActionBusy(actionState)
  const confirmAll = actionState.kind === 'confirmingAll'

  const load = useCallback(async () => {
    loadControllerRef.current?.abort()
    const controller = new AbortController()
    loadControllerRef.current = controller
    setBusy(true)
    setReadFailed(false)
    setUnsupported(false)
    try {
      const r = await api('/v1/alarms', { signal: controller.signal })
      if (controller.signal.aborted) return
      if (r.status === 404) {
        setUnsupported(true)
        return
      }
      if (!r.ok) throw new Error(`alarms ${r.status}`)
      const data = (await r.json()) as AlarmsView
      if (controller.signal.aborted) return
      if (!Number.isInteger(data.active_alarm_count) || data.active_alarm_count < 0 || !Array.isArray(data.new_alarms)) throw new Error('invalid alarm response')
      const count = data.active_alarm_count
      setView({
        active_alarm_count: count,
        new_alarms: data.new_alarms ?? [],
        source: data.source,
        fetched_at: data.fetched_at,
        stale: data.stale,
        reason: data.reason,
        enriched_from: data.enriched_from,
      })
      onAlarmCount?.(count, alarmCountLimited(data.source, count))
    } catch {
      if (!controller.signal.aborted) setReadFailed(true)
    } finally {
      if (loadControllerRef.current === controller) {
        loadControllerRef.current = null
        setBusy(false)
      }
    }
  }, [onAlarmCount])

  useEffect(() => {
    if (alarmSource === 'loaded') void load()
    return () => {
      loadControllerRef.current?.abort()
      loadControllerRef.current = null
    }
  }, [load, alarmSource])

  useEffect(() => {
    if (selectedAid == null || alarmSource === 'retained') return
    const controller = new AbortController()
    let cancelled = false
    setDetailLoading(true)
    setDetailFailed(false)
    void (async () => {
      try {
        const response = await api(`/v1/alarms/${selectedAid}`, { signal: controller.signal })
        if (!response.ok) { if (!cancelled && response.status !== 404) setDetailFailed(true); return }
        const body = await response.json() as { alarm?: AlarmSample }
        if (!cancelled && body.alarm?.aid === selectedAid) setDetail(body.alarm)
      } catch { if (!cancelled) setDetailFailed(true) }
      finally { if (!cancelled) setDetailLoading(false) }
    })()
    return () => { cancelled = true; controller.abort() }
  }, [selectedAid, detailRetry, alarmSource])

  const ignoreOne = async (aid: number) => {
    if (anon || !controlLanOk || busy || readFailed || unsupported || actionBusy) return
    setActionState({ kind: 'ignoringOne', aid })
    setError(null)
    try {
      const r = await api('/v1/fw-app/alarms/ignore', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ alarm_id: aid }),
      })
      if (!r.ok) {
        const msg = (await r.text().catch(() => '')) || `ignore ${r.status}`
        throw new Error(msg)
      }
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setActionState({ kind: 'idle' })
    }
  }

  const ignoreAll = async () => {
    if (anon || !controlLanOk || busy || readFailed || unsupported || actionBusy) return
    setActionState({ kind: 'ignoringAll' })
    setError(null)
    try {
      const r = await api('/v1/fw-app/alarms/ignore-all', { method: 'POST' })
      if (!r.ok) {
        const msg = (await r.text().catch(() => '')) || `ignore-all ${r.status}`
        throw new Error(msg)
      }
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setActionState({ kind: 'idle' })
    }
  }

  const count = view?.active_alarm_count ?? 0
  const alarms = useMemo(() => view?.new_alarms ?? [], [view?.new_alarms])
  const shownAlarms = useMemo(
    () => (anon ? anonymizeAlarms(anon, alarms, cidrs) : alarms),
    [anon, alarms, cidrs],
  )
  const source = view?.source
  const limited = alarmCountLimited(source, count)
  const showSource =
    source === 'agent' || source === 'fw-app-init' || source === 'fw-app-get'

  if (alarmSource === 'retained') return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 className="text-lg font-semibold">Alarms</h1>{onArchive ? <Button size="sm" variant="outline" onClick={onArchive}>View archived alarms</Button> : null}</div>
    {selectedAid == null ? <AlarmSourcePicker source={alarmSource} onChange={setAlarmSource} /> : null}
    {!anon ? <MSPAlarmCapture /> : null}
    <RetainedAlarmCapture state="active" view={retainedCapture} onCaptured={onCaptured} anon={anon} cidrs={cidrs} timeZone={timeZone} nowMs={nowMs} selectedAid={selectedAid} onOpen={alarm => onSelectAlarm(alarm, 'retained')} onDevice={onSelectDevice} />
  </div>

  if (selectedAid != null) {
    const rawDetail = detail?.aid === selectedAid ? detail : null
    const selected = rawDetail ? (anon ? anonymizeAlarms(anon, [rawDetail], cidrs)[0] : rawDetail) : shownAlarms.find((alarm) => alarm.aid === selectedAid)
    if ((!view && busy) || (!selected && detailLoading)) return <ContentSkeleton label="Loading alarm" />
    if (!selected) return <div><p role="status" className="text-sm text-muted-foreground">Alarm unavailable</p><AlarmActionError error={error} anonymous={!!anon} /></div>
    return <div className="space-y-3">
      <AlarmDetail timeZone={timeZone ?? 'UTC'} alarm={selected} onDevice={onSelectDevice} onIgnore={() => void ignoreOne(selected.aid)} ignoreDisabled={!!anon || !controlLanOk || busy || readFailed || unsupported || actionBusy} />
      <AlarmActionError error={error} anonymous={!!anon} />
      <AlarmReadStatus busy={busy} hasView={!!view} failed={readFailed} unsupported={unsupported} />
      {detailLoading && !selected.event ? <ContentSkeleton label="Loading event details" rows={1} /> : null}
      {detailFailed ? <p role="status" className="text-xs text-muted-foreground">More details unavailable. <button type="button" className="underline underline-offset-4" onClick={() => setDetailRetry((n) => n + 1)}>Retry</button></p> : null}
    </div>
  }

  return (
    <div className="space-y-3">
      {!anon ? <MSPAlarmCapture /> : null}
      <div className="flex flex-wrap items-center gap-2">
        <ShieldAlert className="size-5 text-muted-foreground" />
        <h1 className="text-lg font-semibold tracking-tight">Alarms</h1>
        <span className="text-sm tabular-nums text-muted-foreground">{view ? formatAlarmCount(count, limited) : busy ? 'Loading…' : 'Unavailable'}</span>
        {showSource ? (
          <SourceBadge
            source={source}
            stale={view?.stale}
            enrichedFrom={view?.enriched_from}
            reason={view?.reason}
          />
        ) : null}
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {onArchive ? <Button type="button" size="sm" variant="outline" disabled={actionBusy} onClick={onArchive}>View archived alarms</Button> : null}
          <Button type="button" size="sm" variant="outline" disabled={busy || actionBusy} onClick={() => void load()}>Reload alarms</Button>
          <Button
            ref={ignoreAllTrigger}
            type="button"
            size="sm"
            variant="outline"
            disabled={!!anon || !controlLanOk || busy || readFailed || unsupported || actionBusy || count === 0}
            onClick={() => {
              if (actionBusy) return
              setActionState({ kind: 'confirmingAll' })
            }}
          >
            Ignore all
          </Button>
        </div>
      </div>

      <AlarmSourcePicker source={alarmSource} onChange={setAlarmSource} />
      <AlarmReadStatus busy={busy} hasView={!!view} failed={readFailed} unsupported={unsupported} />
      {limited ? <p className="text-sm text-muted-foreground">Showing the latest 500 alarms. More may be active.</p> : null}
      {anon ? <p className="text-sm text-muted-foreground">Alarm actions are disabled in anonymity mode.</p> : null}
      <AlarmActionError error={error} anonymous={!!anon} />

      <div>
          {view ? (
            <AlarmBrowser key={anon ? 'anonymous' : 'private'} statePrefix={anon ? 'alarms.anonymous' : 'alarms'} timeZone={timeZone} nowMs={nowMs} alarms={shownAlarms} activeCount={count} onOpen={onSelectAlarm} />
          ) : busy ? (
            <ContentSkeleton label="Loading alarms" />
          ) : (
            null
          )}
      </div>

      <AlertDialog.Root open={confirmAll} onOpenChange={(open) => setActionState((prev) => open ? { kind: 'confirmingAll' } : prev.kind === 'confirmingAll' ? { kind: 'idle' } : prev)}>
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
          <AlertDialog.Content className="fixed left-1/2 top-1/2 z-50 max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] max-w-sm -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-lg border bg-popover shadow-md" onCloseAutoFocus={event => { event.preventDefault(); ignoreAllTrigger.current?.focus() }}>
            <div className="border-b px-6 py-4"><AlertDialog.Title className="text-base font-medium">Ignore all</AlertDialog.Title></div>
            <AlertDialog.Description className="px-6 py-5 text-sm text-muted-foreground">Ignore every active alarm, including any not shown here?</AlertDialog.Description>
            <div className="flex justify-end gap-2 border-t px-6 py-3">
              <AlertDialog.Cancel asChild><Button type="button" size="sm" variant="outline">Cancel</Button></AlertDialog.Cancel>
              <Button type="button" size="sm" disabled={!!anon || !controlLanOk || busy || readFailed || unsupported || actionBusy} onClick={() => void ignoreAll()}>Ignore all</Button>
            </div>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </div>
  )
}
