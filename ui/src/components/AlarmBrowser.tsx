import { AlarmEventDetails } from '@/components/AlarmEventDetails'
import { Bell, Gauge, MonitorSmartphone, ShieldAlert, Upload } from 'lucide-react'
import { useMemo } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { alarmTime, alarmTypeLabel } from '@/lib/alarm-presentation'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import type { AlarmSample } from '@/lib/types'
import { cn } from '@/lib/utils'

function AlarmIcon({ type }: { type?: string }) {
  const label = alarmTypeLabel(type)
  const Icon = label.startsWith('Security') ? ShieldAlert : label === 'Abnormal upload' ? Upload : label === 'Large bandwidth usage' || label === 'Data usage' ? Gauge : label === 'New device' ? MonitorSmartphone : Bell
  return <Icon aria-hidden className={cn('size-4 shrink-0', label.startsWith('Security') ? 'text-red-400' : 'text-sky-400')} />
}

export function AlarmBrowser({ alarms, activeCount, onOpen }: {
  alarms: AlarmSample[]; activeCount: number; onOpen: (alarm: AlarmSample) => void
}) {
  const [query, setQuery] = useNavigationViewState('alarms.query', '')
  const [type, setType] = useNavigationViewState('alarms.type', '')
  const [newest, setNewest] = useNavigationViewState('alarms.newest', true)
  const types = useMemo(() => [...new Set(alarms.map((a) => a.type || ''))].filter(Boolean).sort((a, b) => alarmTypeLabel(a).localeCompare(alarmTypeLabel(b))), [alarms])
  const rows = useMemo(() => alarms.filter((a) => (!type || a.type === type) && [alarmTypeLabel(a.type), a.message, a.device_name, a.device_ip, a.device_mac].some((field) => field?.toLowerCase().includes(query.trim().toLowerCase()))).sort((a, b) => (newest ? -1 : 1) * ((a.timestamp || 0) - (b.timestamp || 0))), [alarms, query, type, newest])
  return <div className="min-w-0 space-y-3">
    <div className="flex flex-wrap gap-2">
      <Input aria-label="Search alarms" placeholder="Search alarms…" className="min-w-0 flex-1 basis-48" value={query} onChange={(e) => setQuery(e.target.value)} />
      <select aria-label="Alarm type" className="h-9 max-w-full rounded-md border bg-background px-2 text-sm" value={type} onChange={(e) => setType(e.target.value)}><option value="">All types</option>{types.map((t) => <option key={t} value={t}>{alarmTypeLabel(t)}</option>)}</select>
      <Button variant="outline" onClick={() => setNewest((value) => !value)}>{newest ? 'Newest first' : 'Oldest first'}</Button>
    </div>
    <Card className="@container min-w-0 gap-0 py-0">
      <CardContent className="divide-y px-0">
        <div className="hidden grid-cols-[9rem_12rem_minmax(0,1fr)] gap-3 px-4 py-2 text-xs text-muted-foreground @min-[44rem]:grid"><span>Time</span><span>Type</span><span>Summary</span></div>
        {rows.length ? rows.map((a) => <button key={a.aid} type="button" className="grid w-full min-w-0 gap-2 px-4 py-3 text-left text-sm hover:bg-accent/40 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring @min-[44rem]:grid-cols-[9rem_12rem_minmax(0,1fr)] @min-[44rem]:items-start @min-[44rem]:gap-3" onClick={() => onOpen(a)}>
          <span className="order-2 text-xs tabular-nums text-muted-foreground @min-[44rem]:order-none">{alarmTime(a.timestamp)}</span>
          <span className="flex items-center gap-2 font-medium"><AlarmIcon type={a.type} />{alarmTypeLabel(a.type)}</span>
          <span className="min-w-0 [overflow-wrap:anywhere]"><span className="line-clamp-2">{a.message?.trim() || a.device_name || 'Alarm details unavailable'}</span>{a.device_name && a.message ? <span className="mt-1 block text-xs text-muted-foreground">{a.device_name}</span> : null}</span>
        </button>) : <div className="px-4 py-8 text-sm text-muted-foreground">{query || type ? <>No matching alarms. <button type="button" className="underline underline-offset-4" onClick={() => { setQuery(''); setType('') }}>Clear filters</button></> : activeCount > 0 ? 'No alarm details available' : 'No alarms'}</div>}
      </CardContent>
    </Card>
  </div>
}

export function AlarmDetail({ alarm, onDevice, onIgnore, ignoreDisabled }: {
  alarm: AlarmSample; onDevice?: (mac: string, label: string) => void; onIgnore: () => void; ignoreDisabled: boolean
}) {
  const fields = [{ label: 'Name', value: alarm.device_name }, { label: 'IP', value: alarm.device_ip }, { label: 'MAC', value: alarm.device_mac }, { label: 'Manufacturer', value: alarm.event?.device_vendor }, { label: 'Network', value: alarm.event?.network }].filter((field) => field.value)
  return <div className="min-w-0 space-y-4">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0"><h1 className="flex items-center gap-2 text-lg font-semibold"><AlarmIcon type={alarm.type} />{alarmTypeLabel(alarm.type)}</h1><p className="mt-1 text-xs text-muted-foreground">{alarmTime(alarm.timestamp)}</p></div>
      <Button variant="outline" disabled={ignoreDisabled} onClick={onIgnore}>Ignore</Button>
    </div>
    {alarm.message ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-4 py-4 text-sm [overflow-wrap:anywhere]">{alarm.message}</CardContent></Card> : null}
    {fields.length ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3"><h2 className="text-sm font-medium">Device</h2>{alarm.device_mac && onDevice ? <Button size="sm" variant="ghost" onClick={() => onDevice(alarm.device_mac!, alarm.device_name || alarm.device_mac!)}>Open device</Button> : null}</div><dl className="divide-y">{fields.map((field) => <div key={field.label} className="grid grid-cols-1 gap-1 px-4 py-3 text-sm sm:grid-cols-[7rem_minmax(0,1fr)] sm:gap-3"><dt className="text-muted-foreground">{field.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{field.value}</dd></div>)}</dl></CardContent></Card> : null}
    {alarm.event ? <AlarmEventDetails event={alarm.event} /> : null}
  </div>
}
