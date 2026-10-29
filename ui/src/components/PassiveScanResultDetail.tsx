import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import type { Device } from '@/lib/types'
import { scanService, scanTarget, type PassiveScanHost, type PassiveScanTask } from '@/lib/passive-scan'
import { eventDate } from '@/lib/upstream-events'
import { isProtectionEnvelope } from '@/lib/protection-read'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import type { ProtectionEnvelope } from '@/tabs/ProtectionWorkspace'

type DetailProps = { id: string; devices: Device[]; anon: Anon | null; timeZone?: string; onDevice?: (mac: string, label: string) => void }

export function PassiveScanResultDetail(props: DetailProps) {
  return <ScanResultLoader key={props.id} {...props} />
}

function ScanResultLoader({ id, devices, anon, timeZone, onDevice }: DetailProps) {
  const [view, setView] = useState<ProtectionEnvelope | null>(null)
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [revision, setRevision] = useState(0)
  const heading = useRecordHeadingFocus(id)
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      try {
        const response = await api('/v1/fw-app/protection', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) setUnsupported(true); return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isProtectionEnvelope(next)) throw new Error('invalid protection response')
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [id, revision])
  const task = view?.snapshot?.scan?.latest
  const row = task?.result_rows?.find(value => value.id === id)
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Scan result</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => { setBusy(true); setFailed(false); setUnsupported(false); setRevision(value => value + 1) }}>Refresh snapshot</Button></div>
    {busy && !view ? <ContentSkeleton label="Loading scan result" /> : failed ? <p role="status" className="text-sm text-destructive">Scan result could not be refreshed{view ? '; showing the previous snapshot.' : '. Retry the snapshot read.'}</p> : null}
    {busy && !view || failed && !view ? null : unsupported ? <p className="text-sm text-muted-foreground">Scan result details are unavailable on this server.</p> : row && task ? <PassiveScanResultContent row={row} task={task} refreshedAt={view?.refreshed_at} devices={devices} anon={anon} timeZone={timeZone} onDevice={onDevice} /> : <p className="text-sm text-muted-foreground">This exact result is unavailable in the latest retained task. The task may have changed, or its result details may be missing or limited. Return to Scan results to select a reported target.</p>}
  </div>
}

export function PassiveScanResultContent({ row, task, refreshedAt, devices, anon, timeZone, onDevice }: { row: PassiveScanHost; task: PassiveScanTask; refreshedAt?: string; devices: Device[]; anon: Anon | null; timeZone?: string; onDevice?: (mac: string, label: string) => void }) {
  const target = scanTarget(row, devices, anon)
  const at = (value?: number) => value == null ? 'Unknown' : eventDate(anon ? anon.shiftTS(value) : value, timeZone)
  const state = ({ queued: 'Queued', scanning: 'Scanning', complete: 'Complete', stopped: 'Stopped' }[task.state || ''] || 'Unknown')
  const rows = [
    ['Target', target.label], ['Reported device identifier', target.mac || 'Unresolved'],
    ['Observed', at(row.observed_at)], ['Task state', state], ['Task started', at(task.started)], ['Task ended', at(task.ended)],
    ['Control snapshot', at(refreshedAt ? Date.parse(refreshedAt) / 1000 : undefined)],
    ['Finding records', row.finding_records == null ? 'Unknown' : String(row.finding_records)],
    ['Source truncated', task.truncated == null ? 'Unknown' : task.truncated ? 'Yes' : 'No'],
  ]
  return <div className="space-y-3">
    <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><h2 className="border-b px-4 py-3 text-sm font-medium">Reported target</h2><dl className="divide-y">{rows.map(([label, value]) => <div key={label} className="flex flex-wrap justify-between gap-x-5 gap-y-1 px-4 py-2 text-sm"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{value}</dd></div>)}</dl></CardContent></Card>
    {target.knownDevice && row.device && onDevice ? <Button size="sm" variant="secondary" onClick={() => onDevice(row.device!, target.label)}>Open current device</Button> : null}
    <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><h2 className="border-b px-4 py-3 text-sm font-medium">Reported service metadata</h2>{row.groups.length ? <ul className="divide-y">{row.groups.map((group, index) => <li key={index} className="flex flex-wrap justify-between gap-2 px-4 py-3 text-sm"><span>{scanService(group.service)} · {group.protocol === 'tcp' ? 'TCP' : 'Protocol unknown'} · {group.port == null ? 'Port unknown' : `Port ${group.port}`}</span><span className="text-muted-foreground">{group.records} finding records</span></li>)}</ul> : <p className="px-4 py-3 text-sm text-muted-foreground">{row.finding_records === 0 ? 'No finding records in this target result.' : 'Service details are unavailable.'}</p>}</CardContent></Card>
    <p className="text-xs text-muted-foreground">Source: stored weak-password results from passive control init. Finding records may include multiple credential matches for one service; credentials and banners are excluded. Current device names are labels, not historical scan evidence. Tested addresses and complete target coverage are unavailable. Zero records or a Complete task does not establish a clean vulnerability scan.</p>
    {row.findings_omitted || task.results_omitted ? <p className="text-xs text-muted-foreground">{row.findings_omitted || 0} finding details omitted for this target · {task.results_omitted || 0} target results omitted from the task view.</p> : null}
  </div>
}
