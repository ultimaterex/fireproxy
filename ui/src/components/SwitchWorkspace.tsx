import { EthernetPort, RectangleEllipsis } from 'lucide-react'
import { DeviceTrafficCard } from '@/components/DeviceActivity'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { fmtBytes, preferredName } from '@/lib/format'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { speedLabel, switchPortStatus } from '@/lib/ports'
import { workspaceClients, workspacePorts } from '@/lib/switch-workspace'
import type { Device, Switch } from '@/lib/types'
import { cn } from '@/lib/utils'

export function SwitchWorkspace({ sw, model, devices, onPortDetails, onOpenClients, onSelectDevice, timeZone }: {
  timeZone?: string
  sw: Switch; model: string; devices: Device[]
  onPortDetails: (id: string) => void
  onOpenClients: (info: { macs: string[]; switchMac: string; switchName: string }) => void
  onSelectDevice?: (mac: string, name: string) => void
}) {
  const [savedPort, setPort] = useNavigationViewState(`switch.${sw.mac}.port`, '')
  const ports = workspacePorts(sw)
  const selected = ports.find((p) => p.id === savedPort)
  const clients = workspaceClients(sw, selected?.id || '')
  const byMac = new Map(devices.map((d) => [d.mac.toUpperCase(), d]))
  const management = byMac.get(sw.mac.toUpperCase())
  const stats = selected ? [
    { label: 'Link', value: switchPortStatus(selected) === 'Up' ? speedLabel(selected.speed_mbps) || 'Up' : switchPortStatus(selected) },
    { label: 'Input counter', value: fmtBytes(selected.rx_bytes) },
    { label: 'Output counter', value: fmtBytes(selected.tx_bytes) },
    { label: 'PoE', value: selected.poe_w != null ? `${selected.poe_w.toFixed(1)} W` : selected.poe_status || '—' },
  ] : []
  const poePercent = sw.poe && sw.poe.budget_w > 0 ? Math.max(0, Math.min(100, sw.poe.draw_w / sw.poe.budget_w * 100)) : 0
  const aclPercent = sw.acl && sw.acl.max > 0 ? Math.max(0, Math.min(100, sw.acl.used / sw.acl.max * 100)) : 0
  const overCapacity = !!sw.acl && sw.acl.max > 0 && sw.acl.used > sw.acl.max
  return <div className="min-w-0 space-y-4" data-switch-workspace="">
    <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-4 px-4 py-4 sm:px-6">
      <div className="flex flex-wrap items-start justify-between gap-3"><div className="min-w-0"><h1 className="text-lg font-semibold [overflow-wrap:anywhere]">{sw.name || sw.mac}</h1><div className="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground"><span className="font-mono [overflow-wrap:anywhere]">{sw.ip || sw.mac}</span>{model ? <span className="[overflow-wrap:anywhere]">{model}</span> : null}</div></div><span className="inline-flex items-center gap-1.5 text-xs"><span aria-hidden className={cn('size-1.5 rounded-full', sw.healthy ? 'bg-emerald-400' : 'bg-zinc-500')} />{sw.healthy ? 'Online' : 'Offline'}</span></div>
      <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Ports <span className="ml-1 font-mono text-xs text-muted-foreground">{ports.length}</span></h2><Button size="xs" variant={selected ? 'ghost' : 'secondary'} aria-pressed={!selected} onClick={() => setPort('')}>All ports</Button></div>
      {ports.length ? <div className="grid grid-cols-[repeat(auto-fill,minmax(4.25rem,1fr))] gap-2" role="group" aria-label="Switch ports">{ports.map((port) => {
        const uplink = !!port.uplink || sw.uplink_port === port.id
        const PortIcon = port.sfp ? RectangleEllipsis : EthernetPort
        return <button key={port.id} type="button" aria-label={`Port ${port.id}, ${switchPortStatus(port).toLowerCase()}${uplink ? ', uplink' : ''}${port.sfp ? ', SFP' : ''}`} aria-pressed={selected?.id === port.id} onClick={() => setPort(selected?.id === port.id ? '' : port.id)} className={cn('flex min-w-0 flex-col items-center gap-1 rounded-lg border px-1 py-2 text-xs hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring', selected?.id === port.id && 'border-sky-400 bg-sky-400/10')}><span className="font-mono font-medium">{port.id}</span><PortIcon aria-hidden className={cn('size-5', switchPortStatus(port) === 'Up' ? 'text-sky-400' : 'text-muted-foreground')} /><span className="text-[10px] text-muted-foreground">{switchPortStatus(port) === 'Up' ? speedLabel(port.speed_mbps) || 'Up' : switchPortStatus(port)}</span>{uplink ? <span className="text-[10px] text-sky-400">Uplink</span> : port.sfp ? <span className="text-[10px] text-muted-foreground">SFP</span> : null}</button>
      })}</div> : <p className="text-sm text-muted-foreground">Ports not reported.</p>}
      {ports.some(port => port.association_only) ? <p className="text-xs text-muted-foreground">Some port identities were reported only by association records; physical inventory and link state are unverified for those ports.</p> : null}
      {selected ? <div className="space-y-3 border-t pt-3"><div className="flex flex-wrap items-center justify-between gap-2"><h3 className="text-sm font-medium">Port {selected.id}</h3><Button size="xs" variant="outline" onClick={() => onPortDetails(selected.id)}>Port details</Button></div><dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">{stats.map((stat) => <div key={stat.label}><dt className="text-[11px] text-muted-foreground">{stat.label}</dt><dd className="mt-1 font-mono text-xs tabular-nums [overflow-wrap:anywhere]">{stat.value}</dd></div>)}</dl></div> : null}
    </CardContent></Card>

    <div className="grid min-w-0 items-start gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(16rem,1fr)]">
      <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0 py-0"><div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3"><h2 className="text-sm font-medium">Reported clients{selected ? ` · port ${selected.id}` : ''} <span className="ml-1 font-mono text-xs text-muted-foreground">{clients.supported ? clients.rows.length : '—'}</span></h2>{clients.supported && clients.rows.length ? <Button size="xs" variant="ghost" onClick={() => onOpenClients({ macs: clients.rows.map((r) => r.mac), switchMac: sw.mac, switchName: sw.name || sw.mac })}>View in Devices</Button> : null}</div>
        <p className="px-4 pt-3 text-xs text-muted-foreground">Reported associations may include downstream devices. A port association does not establish direct attachment.</p>
        {!clients.supported ? <p className="px-4 py-4 text-sm text-muted-foreground">Client inventory unavailable.</p> : !clients.rows.length ? <p className="px-4 py-4 text-sm text-muted-foreground">No clients reported.</p> : <div className="max-h-96 overflow-auto" role="region" aria-label="Reported switch clients" tabIndex={0}><div className="sticky top-0 z-10 hidden grid-cols-[minmax(0,1fr)_6rem] gap-3 border-b bg-card px-4 py-2 text-xs text-muted-foreground sm:grid"><span>Device</span><span>Reported ports</span></div><div className="divide-y">{clients.rows.map((row) => {
          const device = byMac.get(row.mac)
          return <div key={row.mac} className="flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 px-4 py-3 text-sm"><div className="min-w-0 flex-1 basis-40">{device && onSelectDevice ? <button type="button" className="min-h-8 max-w-full text-left font-medium [overflow-wrap:anywhere] hover:text-sky-400 focus-visible:outline-2 focus-visible:outline-ring" onClick={() => onSelectDevice(row.mac, preferredName(device))}>{preferredName(device)}</button> : <p className="font-medium">Unidentified device</p>}<p className="font-mono text-[11px] text-muted-foreground [overflow-wrap:anywhere]">{row.mac}</p></div><span className="max-w-full font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]">{row.ports.length ? row.ports.join(', ') : '—'}</span></div>
        })}</div></div>}
      </CardContent></Card>

      <div className="min-w-0 space-y-4">
        {sw.poe ? <Card className="gap-0 py-0"><CardContent className="space-y-2 px-4 py-4"><h2 className="text-sm font-medium">PoE</h2><div className="flex flex-wrap items-baseline justify-between gap-2"><span className="font-mono text-xl tabular-nums">{sw.poe.draw_w.toFixed(1)} <span className="text-sm text-muted-foreground">/ {sw.poe.budget_w > 0 ? sw.poe.budget_w.toFixed(0) : '—'} W</span></span><span className="text-xs text-muted-foreground">{sw.poe.active_ports} active</span></div>{sw.poe.budget_w > 0 ? <div className="h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden><div data-poe-bar="" className="h-full bg-sky-400" style={{ width: `${poePercent}%` }} /></div> : null}{sw.poe.peak_port ? <p className="text-xs text-muted-foreground">Peak port {sw.poe.peak_port}</p> : null}</CardContent></Card> : null}
        {sw.acl ? <Card className="gap-0 py-0"><CardContent className="space-y-2 px-4 py-4"><h2 className="text-sm font-medium">ACL</h2><p className="font-mono text-xl tabular-nums">{sw.acl.used.toLocaleString()} <span className="text-sm text-muted-foreground">/ {sw.acl.max > 0 ? sw.acl.max.toLocaleString() : '—'}</span></p>{sw.acl.max > 0 ? <div className="h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden><div data-acl-bar="" className={cn('h-full', overCapacity ? 'bg-amber-400' : 'bg-sky-400')} style={{ width: `${aclPercent}%` }} /></div> : null}{overCapacity ? <p className="text-xs text-amber-400">Over reported ACL capacity</p> : null}<dl className="flex flex-wrap gap-4 text-xs"><div><dt className="text-muted-foreground">Control</dt><dd className="mt-1 font-mono">{sw.acl.control}</dd></div><div><dt className="text-muted-foreground">Tracking</dt><dd className="mt-1 font-mono">{sw.acl.tracking}</dd></div></dl></CardContent></Card> : null}
        <details className="@container rounded-xl border bg-card px-4 py-3"><summary className="cursor-pointer text-sm font-medium focus-visible:outline-2 focus-visible:outline-ring">Hardware details</summary><dl className="mt-3 space-y-3 text-xs">{[{ label: 'MAC', value: sw.mac }, { label: 'Model', value: model }, { label: 'Firmware', value: [sw.firmware, sw.version].filter(Boolean).join(' · ') }, { label: 'Uplink', value: [sw.parent_mac, sw.parent_port && `port ${sw.parent_port}`, sw.parent_nic].filter(Boolean).join(' · ') }].filter((r) => r.value).map((r) => <div key={r.label}><dt className="text-muted-foreground">{r.label}</dt><dd className="mt-1 font-mono [overflow-wrap:anywhere]">{r.value}</dd></div>)}</dl></details>
      </div>
    </div>
    {management ? <DeviceTrafficCard timeZone={timeZone} title="Switch management traffic" history={management.traffic_24h} upload={management.upload} download={management.download} periodKnown={false} /> : null}
  </div>
}
