import { AlarmEventDetails } from '@/components/AlarmEventDetails'
import { Bell, Gauge, MonitorSmartphone, ShieldAlert, Upload } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { alarmTime, alarmTypeLabel } from '@/lib/alarm-presentation'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import type { AlarmSample } from '@/lib/types'
import { alarmDayLabel, alarmZone, selectAlarmSummary } from '@/lib/alarm-summary'
import { cn } from '@/lib/utils'

function AlarmIcon({ type }: { type?: string }) {
  const label = alarmTypeLabel(type)
  const Icon = label.startsWith('Security') ? ShieldAlert : label === 'Abnormal upload' ? Upload : label === 'Large bandwidth usage' || label === 'Data usage' ? Gauge : label === 'New device' ? MonitorSmartphone : Bell
  return <Icon aria-hidden className={cn('size-4 shrink-0', label.startsWith('Security') ? 'text-red-400' : 'text-sky-400')} />
}

export function AlarmBrowser({ alarms, activeCount, onOpen, timeZone, nowMs: suppliedNowMs, collectionLabel = 'Loaded alarms', emptyLabel, statePrefix = 'alarms' }: {
  alarms: AlarmSample[]; activeCount: number; onOpen: (alarm: AlarmSample) => void; timeZone?: string; nowMs?: number; collectionLabel?: string; emptyLabel?: string; statePrefix?: string
}) {
  const [mountedAt] = useState(Date.now)
  const nowMs = suppliedNowMs ?? mountedAt
  const [query, setQuery] = useNavigationViewState(`${statePrefix}.query`, '')
  const [type, setType] = useNavigationViewState(`${statePrefix}.type`, '')
  const [newest, setNewest] = useNavigationViewState(`${statePrefix}.newest`, true)
  const [savedSize, setSize] = useNavigationViewState(`${statePrefix}.pageSize`, 25)
  const [savedPage, setPage] = useNavigationViewState(`${statePrefix}.page`, 0)
  const [rangeValue, setRange] = useNavigationViewState(`${statePrefix}.range`, 'loaded')
  const range = rangeValue === '7' || rangeValue === '30' ? rangeValue : 'loaded'
  const [selectedDay, setDay] = useNavigationViewState(`${statePrefix}.day`, '')
  const zone = alarmZone(timeZone)
  const listRef = useRef<HTMLDivElement>(null)
  const { container: listFocus, remember } = useRecordReturnFocus<HTMLDivElement>(`${statePrefix}.returnFocus`, true, true)
  const typeLabel = (key: string) => alarmTypeLabel(key === '__unknown' ? undefined : key)
  const types = useMemo(() => [...new Set(alarms.map((a) => a.type || '__unknown'))].sort((a, b) => alarmTypeLabel(a).localeCompare(alarmTypeLabel(b))), [alarms])
  const matches = useMemo(() => alarms.filter((a) => (!type || (type === '__unknown' ? !a.type : a.type === type)) && [alarmTypeLabel(a.type), a.message, a.device_name, a.device_ip, a.device_mac].some((field) => field?.toLowerCase().includes(query.trim().toLowerCase()))), [alarms, query, type])
  const summary = selectAlarmSummary(matches, range, nowMs, zone, selectedDay)
  const day = summary.day
  const rows = [...summary.rows].sort((a, b) => (newest ? -1 : 1) * ((a.timestamp || 0) - (b.timestamp || 0)))
  const breakdown = [...rows.reduce((map, a) => map.set(a.type || '__unknown', (map.get(a.type || '__unknown') || 0) + 1), new Map<string, number>())].sort((a, b) => b[1] - a[1])
  const peak = Math.max(1, ...summary.bins.map((bin) => bin.count))
  const reset = () => { setQuery(''); setType(''); setDay(''); setPage(0) }
  const size = [10, 25, 50, 100].includes(savedSize) ? savedSize : 25
  const pages = Math.max(1, Math.ceil(rows.length / size))
  const page = Math.min(pages - 1, Math.max(0, Number.isInteger(savedPage) ? savedPage : 0))
  const visible = rows.slice(page * size, (page + 1) * size)
  const changePage = (next: number) => {
    setPage(Math.max(0, Math.min(pages - 1, next)))
    listRef.current?.scrollIntoView({ block: 'start' })
  }
  return <div className="min-w-0 space-y-3">
    <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div><h2 className="text-sm font-medium">{collectionLabel} <span className="ml-2 font-mono text-xl tabular-nums" data-alarm-total="">{rows.length}</span></h2><p className="text-xs text-muted-foreground">Loaded records only · {zone}</p></div>
        <select aria-label="Alarm summary period" className="max-w-full rounded-md border bg-background px-2 py-1.5 text-sm" value={range} onChange={(e) => { setRange(e.target.value); setDay(''); setPage(0) }}><option value="loaded">All loaded</option><option value="7">7 days</option><option value="30">30 days</option></select>
      </div>
      {summary.bins.length ? <div>
        <p className="mb-2 text-xs text-muted-foreground">{day ? 'Daily loaded alarms · select a day to filter' : range === 'loaded' ? 'All dated loaded alarms' : 'Daily loaded alarms'}</p>
        <div className="overflow-x-auto pb-1"><div className="flex h-24 min-w-full items-stretch gap-1" role="group" aria-label="Alarm daily trend">{summary.bins.map((bin) => <button key={bin.day} type="button" aria-pressed={day === bin.day} aria-label={`${alarmDayLabel(bin.day)}, ${bin.day}: ${bin.count} loaded alarms`} title={`${bin.day}: ${bin.count} loaded alarms`} onClick={() => { setDay(day === bin.day ? '' : bin.day); setPage(0) }} className={cn('flex min-w-8 flex-1 flex-col items-center justify-end gap-1 rounded px-1 pb-1 text-[10px] tabular-nums hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring', day === bin.day && 'bg-accent ring-1 ring-ring')}><span className="text-muted-foreground">{bin.count}</span><span aria-hidden className={cn('block w-full max-w-8 rounded-t bg-sky-400/70', day === bin.day && 'bg-sky-400')} style={{ height: `${Math.max(2, bin.count / peak * 52)}px` }} /><span className="whitespace-nowrap text-muted-foreground">{alarmDayLabel(bin.day)}</span></button>)}</div></div>
      </div> : <p className="text-xs text-muted-foreground">No dated alarms in this selection.</p>}
      {breakdown.length ? <div className="flex flex-wrap gap-1.5" role="group" aria-label="Alarm type breakdown">{breakdown.map(([key, count]) => <button key={key} type="button" aria-pressed={type === key && !!type} onClick={() => { setType(type === key ? '' : key); setDay(''); setPage(0) }} className="rounded-md border px-2 py-1 text-xs hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring">{typeLabel(key)} <span className="ml-1 font-mono text-muted-foreground">{count}</span></button>)}</div> : null}
      {summary.undated ? <p className="text-xs text-muted-foreground">{summary.undated} without a recorded date · included in the total and list, outside the chart</p> : null}
    </CardContent></Card>
    <div className="sticky top-0 z-10 flex flex-wrap gap-2 bg-background py-2">
      <Input aria-label="Search alarms" placeholder="Search alarms…" className="min-w-0 flex-1 basis-48" value={query} onChange={(e) => { setQuery(e.target.value); setDay(''); setPage(0) }} />
      <select aria-label="Alarm type" className="h-9 max-w-full rounded-md border bg-background px-2 text-sm" value={type} onChange={(e) => { setType(e.target.value); setDay(''); setPage(0) }}><option value="">All types</option>{types.map((t) => <option key={t} value={t}>{typeLabel(t)}</option>)}</select>
      <Button variant="outline" onClick={() => { setNewest((value) => !value); setPage(0) }}>{newest ? 'Newest first' : 'Oldest first'}</Button>
    </div>
    {query || type || day ? <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">{day ? <span>Day: {alarmDayLabel(day)}</span> : null}<Button size="xs" variant="ghost" onClick={reset}>Clear filters</Button></div> : null}
    <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
      <span role="status" aria-live="polite">{rows.length ? page * size + 1 : 0}–{Math.min((page + 1) * size, rows.length)} of {rows.length}</span>
      <label className="flex items-center gap-2">Per page<select aria-label="Alarms per page" className="rounded border bg-background px-2 py-1" value={size} onChange={(e) => { setSize(Number(e.target.value)); setPage(0) }}>{[10, 25, 50, 100].map((value) => <option key={value} value={value}>{value}</option>)}</select></label>
    </div>
    <Card ref={listRef} className="@container min-w-0 scroll-mt-20 gap-0 py-0">
      <CardContent ref={listFocus} className="divide-y px-0">
        <div className="hidden grid-cols-[9rem_12rem_minmax(0,1fr)] gap-3 px-4 py-2 text-xs text-muted-foreground @min-[44rem]:grid"><span>Time</span><span>Type</span><span>Summary</span></div>
        {rows.length ? visible.map((a) => <button key={a.aid} type="button" data-record-focus={String(a.aid)} className="grid w-full min-w-0 gap-2 px-4 py-3 text-left text-sm hover:bg-accent/40 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring @min-[44rem]:grid-cols-[9rem_12rem_minmax(0,1fr)] @min-[44rem]:items-start @min-[44rem]:gap-3" onClick={() => { remember(String(a.aid)); onOpen(a) }}>
          <span className="order-2 text-xs tabular-nums text-muted-foreground @min-[44rem]:order-none">{alarmTime(a.timestamp, zone)}</span>
          <span className="flex items-center gap-2 font-medium"><AlarmIcon type={a.type} />{alarmTypeLabel(a.type)}</span>
          <span className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 [overflow-wrap:anywhere]"><span className="min-w-0 line-clamp-2">{a.message?.trim() || a.device_name || 'Alarm details unavailable'}</span>{a.device_name && a.message && !a.message.toLocaleLowerCase().includes(a.device_name.toLocaleLowerCase()) ? <span className="text-xs text-muted-foreground">{a.device_name}</span> : null}</span>
        </button>) : <div className="px-4 py-8 text-sm text-muted-foreground">{query || type || day || range !== 'loaded' ? <>No matching alarms.{range !== 'loaded' ? <> <button type="button" className="underline underline-offset-4" onClick={() => { reset(); setRange('loaded') }}>Show all loaded</button></> : null}</> : emptyLabel || (activeCount > 0 ? 'No alarm details available' : 'No alarms')}</div>}
      </CardContent>
    </Card>
    {pages > 1 ? <nav aria-label="Alarm pages" className="flex flex-wrap items-center justify-between gap-2">
      <Button variant="outline" size="sm" disabled={page === 0} onClick={() => changePage(page - 1)}>Previous</Button>
      <span className="text-xs tabular-nums text-muted-foreground">Page {page + 1} of {pages}</span>
      <Button variant="outline" size="sm" disabled={page === pages - 1} onClick={() => changePage(page + 1)}>Next</Button>
    </nav> : null}
  </div>
}

export function AlarmDetail({ alarm, onDevice, onIgnore, ignoreDisabled, timeZone }: {
  alarm: AlarmSample; onDevice?: (mac: string, label: string) => void; onIgnore?: () => void; ignoreDisabled?: boolean; timeZone?: string
}) {
  const heading = useRecordHeadingFocus(String(alarm.aid))
  return <div className="min-w-0 space-y-4">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0"><h1 ref={heading} tabIndex={-1} className="flex items-center gap-2 text-lg font-semibold outline-none"><AlarmIcon type={alarm.type} />{alarmTypeLabel(alarm.type)}</h1><p className="mt-1 text-xs text-muted-foreground">{alarmTime(alarm.timestamp, timeZone)}</p></div>
      {onIgnore ? <Button variant="outline" disabled={ignoreDisabled} onClick={onIgnore}>Ignore</Button> : null}
    </div>
    {alarm.message ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-4 py-4 text-sm [overflow-wrap:anywhere]">{alarm.message}</CardContent></Card> : null}
    <AlarmDeviceCard alarm={alarm} onDevice={onDevice} />
    {alarm.event ? <AlarmEventDetails event={alarm.event} timeZone={timeZone} /> : null}
  </div>
}

function AlarmDeviceCard({ alarm, onDevice }: { alarm: AlarmSample; onDevice?: (mac: string, label: string) => void }) {
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('alarm.deviceReturnFocus', true, true)
  const fields = [{ label: 'Name', value: alarm.device_name }, { label: 'IP', value: alarm.device_ip }, { label: 'MAC', value: alarm.device_mac }, { label: 'Manufacturer', value: alarm.event?.device_vendor }, { label: 'Network', value: alarm.event?.network }].filter((field) => field.value)
  if (!fields.length) return null
  return <Card ref={container} className="min-w-0 gap-0 py-0"><CardContent className="px-0"><div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3"><h2 className="text-sm font-medium">Device</h2>{alarm.device_mac && onDevice ? <Button size="sm" variant="ghost" data-record-focus="device" onClick={() => { remember('device'); onDevice(alarm.device_mac!, alarm.device_name || alarm.device_mac!) }}>Open device</Button> : null}</div><dl className="divide-y">{fields.map((field) => <div key={field.label} className="grid grid-cols-1 gap-1 px-4 py-3 text-sm sm:grid-cols-[7rem_minmax(0,1fr)] sm:gap-3"><dt className="text-muted-foreground">{field.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{field.value}</dd></div>)}</dl></CardContent></Card>
}
