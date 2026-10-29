import { useRef, useState, type ReactNode } from 'react'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { Dialog } from 'radix-ui'
import { EthernetPort, MonitorSmartphone, Network, Server, Shield, Wifi } from 'lucide-react'

import { CopyText } from '@/components/CopyText'
import { AccessPane } from './AccessPane'
import { SourceBadge } from '@/components/SourceBadge'

import { Flag } from '@/components/Flag'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { netLabel } from '@/lib/format'
import { makerLabel, makerLogo } from '@/lib/maker'
import { managerKind, wanTypeLabel } from '@/lib/ports'
import type { BoxInfo, BoxMAC, Device, ModuleInfo, NetIface, Policy, Switch, UnifiConsole } from '@/lib/types'
import { cn } from '@/lib/utils'

type Mode = 'firewalla' | 'unifi' | 'access'

const MODES: { id: Mode; maker?: 'firewalla' | 'unifi'; label: string }[] = [
  { id: 'firewalla', maker: 'firewalla', label: 'Firewalla' },
  { id: 'unifi', maker: 'unifi', label: 'UniFi' },
  { id: 'access', label: 'Access' },
]

export function InventoryTab({
  box,
  source,
  stale,
  reason,
  unifi,
  console: ucon,
  devices,
  network,
  switches,
  policies,
}: {
  box: BoxInfo | null
  source?: string
  stale?: boolean
  reason?: string
  unifi: ModuleInfo | null
  console: UnifiConsole | null
  devices: Device[]
  network: NetIface[]
  switches: Switch[]
  policies: Policy[]
}) {
  const [mode, setMode] = useNavigationViewState<Mode>('inventory.mode', 'firewalla')
  const unifiOn = !!unifi?.enabled
  const active: Mode = mode === 'access' ? 'access' : unifiOn && mode === 'unifi' ? 'unifi' : 'firewalla'
  const modes = unifiOn ? MODES : MODES.filter((m) => m.id !== 'unifi')

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-lg font-semibold tracking-tight">Inventory</h1>
        {modes.length > 1 ? (
          <div className="flex flex-wrap rounded-md border p-0.5">
            {modes.map((m) => (
              <Button
                key={m.id}
                type="button"
                size="xs"
                variant="ghost"
                className={cn(
                  'relative z-10 hover:bg-transparent dark:hover:bg-transparent',
                  active === m.id ? 'bg-accent text-foreground' : 'text-muted-foreground',
                )}
                onClick={() => setMode(m.id)}
                aria-pressed={active === m.id}
              >
                {m.maker ? <img src={makerLogo(m.maker)} alt="" className="size-4 rounded-sm object-contain" /> : null}
                {m.label}
              </Button>
            ))}
          </div>
        ) : null}
      </div>
      {active === 'access' ? <AccessPane timeZone={box?.timezone} /> : active === 'firewalla' ? (
        <FirewallaPane
          box={box}
          source={source}
          stale={stale}
          reason={reason}
          devices={devices}
          network={network}
          switches={switches}
          policies={policies}
        />
      ) : (
        <UnifiPane unifi={unifi} console={ucon} />
      )}
    </div>
  )
}

function FirewallaPane({
  box,
  source,
  stale,
  reason,
  devices,
  network,
  switches,
  policies,
}: {
  box: BoxInfo | null
  source?: string
  stale?: boolean
  reason?: string
  devices: Device[]
  network: NetIface[]
  switches: Switch[]
  policies: Policy[]
}) {
  const [macOpen, setMacOpen] = useState(false)
  const macButtonRef = useRef<HTMLButtonElement>(null)
  if (!box) {
    return <p className="text-sm text-muted-foreground">Waiting on catalog</p>
  }

  const macs = labeledMacs(box.macs)
  const fwSwitches = switches.filter((s) => s.source !== 'unifi' && s.kind !== 'ap')
  const lans = network.filter((n) => managerKind(n) === 'lan')
  const wans = network.filter((n) => managerKind(n) === 'wan')
  const wanNames = wans.map(netLabel).filter(Boolean)
  const wan = wanTypeLabel(box.wan_type)
  const wanValue = [wan, wanNames.join(', ')].filter(Boolean).join(' · ')

  const rows: { label: string; value: ReactNode }[] = []
  if (box.public_ip) rows.push({ label: 'Public IP', value: <CopyText value={box.public_ip} /> })
  if (box.public_ips && Object.keys(box.public_ips).length) {
    rows.push({
      label: 'Public IPs',
      value: (
        <span className="space-y-1">
          {Object.entries(box.public_ips).map(([iface, ip]) => (
            <div key={iface} className="flex items-center gap-2">
              <span className="text-muted-foreground">{iface}</span>
              <CopyText value={ip} />
            </div>
          ))}
        </span>
      ),
    })
  }
  if (wanValue) rows.push({ label: 'WAN', value: wanValue })
  if (box.cloud_connected != null) {
    rows.push({ label: 'Cloud', value: box.cloud_connected ? 'Connected' : 'Disconnected' })
  }
  if (box.uptime_sec != null) rows.push({ label: 'Uptime', value: formatUptime(box.uptime_sec) })
  if (box.os_uptime_sec != null) rows.push({ label: 'OS uptime', value: formatUptime(box.os_uptime_sec) })
  if (box.version) rows.push({ label: 'Version', value: box.version })
  if (box.mode) rows.push({ label: 'Mode', value: modeLabel(box.mode) })
  if (box.region) {
    rows.push({
      label: 'Location',
      value: (
        <span className="inline-flex items-center gap-2">
          <Flag cc={box.country} />
          {box.region}
        </span>
      ),
    })
  }
  if (box.timezone) rows.push({ label: 'Timezone', value: box.timezone })
  if (box.eid) rows.push({ label: 'Device ID (EID)', value: box.eid })
  if (box.ddns) rows.push({ label: 'DDNS', value: <CopyText value={box.ddns} mono /> })
  if (macs.length) {
    rows.push({
      label: 'MAC Addresses',
      value: (
        <button ref={macButtonRef} type="button" aria-haspopup="dialog" aria-expanded={macOpen} className="cursor-pointer rounded-sm font-medium underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" onClick={() => setMacOpen(true)}>
          {macs.length} address{macs.length === 1 ? '' : 'es'}
        </button>
      ),
    })
  }

  return (
    <div className="space-y-3">
      <Card className="gap-0 py-0">
        <CardHeader className="px-6 pt-6 pb-4">
          <CardTitle className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 text-xl font-normal leading-8">
            <img src={makerLogo('firewalla')} alt="" className="size-8 rounded-sm object-contain" />
            <span className="min-w-0 [overflow-wrap:anywhere]">{box.name || makerLabel('firewalla')}</span>
            <SourceBadge source={source} stale={stale} reason={reason} />
            {box.license ? (
              <span className="min-w-0 text-sm text-muted-foreground [overflow-wrap:anywhere] sm:ml-auto">{box.license}</span>
            ) : null}
          </CardTitle>
        </CardHeader>
        <CardContent className="divide-y px-0">
          <div className="flex flex-wrap gap-6 px-6 py-4 text-sm">
            <Count icon={MonitorSmartphone} n={devices.length} label="clients" />
            <Count icon={EthernetPort} n={fwSwitches.length} label="switches" />
            <Count icon={Network} n={lans.length} label="LANs" />
            <Count icon={Shield} n={policies.length} label="rules" />
          </div>
          <InventoryRows rows={rows} />
        </CardContent>
      </Card>
      {macOpen ? <MacModal addrs={macs} onClose={() => setMacOpen(false)} onReturnFocus={() => macButtonRef.current?.focus()} /> : null}
    </div>
  )
}

function UnifiPane({ unifi, console: c }: { unifi: ModuleInfo | null; console: UnifiConsole | null }) {
  if (!unifi?.enabled) {
    return <p className="text-sm text-muted-foreground">Enable UniFi in Settings.</p>
  }
  if (!c) {
    return <p className="text-sm text-muted-foreground">No UniFi data yet.</p>
  }

  const rows: { label: string; value: ReactNode }[] = []
  if (c.ip) rows.push({ label: 'Server IP', value: c.ip })
  if (c.uptime_sec) rows.push({ label: 'Uptime', value: formatUptime(c.uptime_sec) })
  if (c.network_version) {
    rows.push({
      label: `Network ${c.network_version}`,
      value: c.network_update ? 'Update available' : 'Up to date',
    })
  }
  if (c.hardware) rows.push({ label: 'Hardware', value: c.hardware })
  if (c.site) rows.push({ label: 'Site', value: c.site })
  if (c.inform) rows.push({ label: 'Inform URL', value: <CopyText value={c.inform} /> })
  if (c.cloud != null) rows.push({ label: 'Cloud', value: c.cloud ? 'Connected' : 'Offline' })

  const status =
    unifi.status === 'ok' ? 'Connected' : unifi.status === 'down' ? unifi.detail || 'Down' : '—'

  return (
    <Card className="gap-0 py-0">
      <CardHeader className="px-6 pt-6 pb-4">
        <CardTitle className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 text-xl font-normal leading-8">
          <img src={makerLogo('unifi')} alt="" className="size-8 rounded-sm object-contain" />
          <span className="min-w-0 [overflow-wrap:anywhere]">{c.name || makerLabel('unifi')}</span>
          <span className="min-w-0 text-sm text-muted-foreground [overflow-wrap:anywhere] sm:ml-auto">{status}</span>
        </CardTitle>
      </CardHeader>
      <CardContent className="divide-y px-0">
        <div className="flex flex-wrap gap-6 px-6 py-4 text-sm">
          <Count icon={Server} n={c.devices} label={c.devices_scope === 'lan-adopted' ? 'LAN adopted' : c.devices_scope === 'aps-and-switches' ? 'APs + switches' : 'reported devices'} />
          <Count icon={Wifi} n={c.aps} label="APs" />
          <Count icon={EthernetPort} n={c.switches} label="switches" />
          <Count icon={MonitorSmartphone} n={c.clients} label="clients" />
        </div>
        <InventoryRows rows={rows} />
      </CardContent>
    </Card>
  )
}

function InventoryRows({ rows }: { rows: { label: string; value: ReactNode }[] }) {
  return (
    <dl className="divide-y">
      {rows.map((row) => (
        <div key={row.label} className="grid grid-cols-1 gap-1.5 px-6 py-4 text-sm sm:grid-cols-[12rem_minmax(0,1fr)] sm:gap-4">
          <dt className="text-muted-foreground">{row.label}</dt>
          <dd className="min-w-0 font-medium [overflow-wrap:anywhere]">{row.value}</dd>
        </div>
      ))}
    </dl>
  )
}

function Count({
  icon: Icon,
  n,
  label,
}: {
  icon: typeof Server
  n?: number
  label: string
}) {
  if (n == null) return null
  return (
    <div className="inline-flex items-center gap-2 text-muted-foreground">
      <Icon className="size-4" />
      <span className="font-medium text-foreground tabular-nums">{n}</span>
      <span>{n === 1 ? ({ clients: 'client', switches: 'switch', LANs: 'LAN', rules: 'rule', devices: 'device', 'reported devices': 'reported device', APs: 'AP' }[label] ?? label) : label}</span>
    </div>
  )
}

function formatUptime(sec: number): string {
  if (sec < 0) return '—'
  const m = Math.floor(sec / 2592000)
  const w = Math.floor((sec % 2592000) / 604800)
  const d = Math.floor((sec % 604800) / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const parts = []
  if (m) parts.push(`${m}m`)
  if (w || m) parts.push(`${w}w`)
  if (d || w || m) parts.push(`${d}d`)
  parts.push(`${h}h`)
  return parts.join(' ')
}

function labeledMacs(raw?: Array<BoxMAC | string>): BoxMAC[] {
  return (raw ?? []).map((m, i) =>
    typeof m === 'string' ? { name: `Address ${i + 1}`, mac: m } : m,
  )
}

function MacModal({ addrs, onClose, onReturnFocus }: { addrs: BoxMAC[]; onClose: () => void; onReturnFocus: () => void }) {
  return (
    <Dialog.Root open onOpenChange={(open) => { if (!open) onClose() }}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <Dialog.Content
            aria-describedby={undefined}
            onCloseAutoFocus={(event) => { event.preventDefault(); onReturnFocus() }}
            className="flex max-h-[90dvh] w-full max-w-160 flex-col overflow-hidden rounded-lg border bg-popover shadow-md outline-none"
          >
            <Dialog.Title className="shrink-0 border-b px-6 py-4 text-base font-medium">MAC Addresses</Dialog.Title>
            <div role="region" aria-label="MAC address list" tabIndex={0} className="min-h-0 overflow-y-auto px-6 py-5 text-sm">
            <dl className="space-y-4">
              {addrs.map((address) => (
                <div key={address.mac} className="grid grid-cols-1 gap-1.5 sm:grid-cols-[10rem_minmax(0,1fr)] sm:gap-4">
                  <dt className="min-w-0 text-muted-foreground [overflow-wrap:anywhere]">{address.name}</dt>
                  <dd className="min-w-0 font-mono [overflow-wrap:anywhere]">{address.mac}</dd>
                </div>
              ))}
            </dl>
            </div>
            <div className="flex shrink-0 justify-end border-t px-6 py-3">
              <Dialog.Close asChild><Button type="button" variant="ghost" size="sm">Close</Button></Dialog.Close>
            </div>
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

function modeLabel(mode?: string): string {
  switch (mode) {
    case 'router':
      return 'Router'
    case 'dhcp':
      return 'DHCP'
    case 'spoof':
      return 'Simple'
    case 'dhcpSpoof':
      return 'DHCP Spoof'
    case 'manualSpoof':
      return 'Manual Spoof'
    case 'none':
      return 'Bridge'
    default:
      return mode || '—'
  }
}
