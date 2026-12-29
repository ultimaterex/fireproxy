import { useEffect, useState, type ReactNode } from 'react'
import { ArrowLeftRight, EthernetPort, Shuffle, Wifi } from 'lucide-react'
import { SourceBadge } from '@/components/SourceBadge'
import { NetworkSkeleton } from '@/components/NetworkSkeleton'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { api } from '@/lib/api'
import { useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { anonymizeVPN, type Anon } from '@/lib/anonymity'
import { fmtBytes, fmtRelative, netLabel } from '@/lib/format'
import { managerKind, portChips, wanTypeLabel, type PortChip, type RouterPort } from '@/lib/ports'
import type {
  NetIface,
  Provenance,
  VirtWAN,
  WanFeatures,
  WanTest,
  VPNClientFamily,
  VPNInventory,
  VPNPeer,
  VPNVIP,
  VPNVirtWAN,
} from '@/lib/types'
import { cn } from '@/lib/utils'
import { virtualWanScope } from '@/lib/virtual-wan'

const SECTION_HEADER = 'px-6 pt-6 pb-4'
const SECTION_TITLE = 'text-xl font-normal leading-8 text-muted-foreground'
const LAN_GRID =
  'grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 px-4 py-3 text-sm sm:px-6 xl:grid-cols-[minmax(8rem,1fr)_minmax(0,12rem)_5.5rem_1.5rem_auto]'
const WAN_GRID =
  'grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 px-4 py-3 text-sm sm:px-6 @min-[40rem]:grid-cols-[minmax(4rem,1fr)_minmax(0,12rem)_3rem_4.5rem_4.5rem_auto]'

type NetworkTabProps = {
  network: NetIface[]
  wanType?: string
  anon?: Anon | null
  refreshKey?: number
  features?: WanFeatures
  extrasProvenance?: Provenance
  wanTest?: WanTest
  virtWans?: VirtWAN[]
  nowMs: number
  onSelectLan: (uuid: string) => void
  networkState?: 'loading' | 'ready' | 'error'
  routerPorts?: RouterPort[]
  onOpenSettings?: (section: 'services' | 'ddns' | 'queue') => void
}
const VPN_GRID =
  'grid w-full grid-cols-1 items-center gap-2 px-6 py-3 text-sm lg:grid-cols-[minmax(0,1fr)_minmax(0,12rem)_minmax(0,1fr)] lg:gap-x-3'

const FAMILY_LABEL: Record<string, string> = {
  wireguard: 'WireGuard clients',
  amneziawg: 'AmneziaWG clients',
  openvpn: 'OpenVPN clients',
  ssl: 'SSL VPN clients',
  ipsec: 'IPSec clients',
  trojan: 'Trojan clients',
  clash: 'Clash clients',
  nebula: 'Nebula clients',
  tailscale: 'Tailscale clients',
  zerotier: 'ZeroTier clients',
  gost: 'Gost clients',
  hysteria: 'Hysteria clients',
  generic: 'VPN profiles',
}

export function NetworkTab({
  network,
  wanType,
  anon,
  refreshKey,
  features,
  extrasProvenance,
  wanTest,
  virtWans,
  nowMs,
  onSelectLan,
  networkState = 'ready',
  routerPorts = [],
  onOpenSettings,
}: NetworkTabProps) {
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('network.settingsReturnFocus', true, true)
  const lans = network.filter((n) => managerKind(n) === 'lan').sort(lanOrder)
  const wans = network.filter((n) => managerKind(n) === 'wan')
  const [vpn, setVpn] = useState<VPNInventory | null>(null)
  const [vpnState, setVpnState] = useState<'loading' | 'ready' | 'unavailable' | 'error'>('loading')
  const [vpnRetry, setVpnRetry] = useState(0)
  const wanGroups = (virtWans ?? []).filter((group) => virtualWanScope(group, network, vpn) !== 'vpn')
  const vpnGroups = (vpn?.virt_wans ?? []).filter((group) => virtualWanScope(group, network, vpn) !== 'wan')

  useEffect(() => {
    let cancelled = false
    const controller = new AbortController()
    ;(async () => {
      try {
        const r = await api('/v1/vpn', { signal: controller.signal })
        if (r.status === 404) {
          if (!cancelled) {
            setVpnState('unavailable')
          }
          return
        }
        if (!r.ok) {
          if (!cancelled) {
            setVpnState('error')
          }
          return
        }
        const data = (await r.json()) as VPNInventory
        if (!cancelled) {
          setVpn(data)
          setVpnState('ready')
        }
      } catch {
        if (!cancelled) {
          setVpnState('error')
        }
      }
    })()
    return () => {
      cancelled = true
      controller.abort()
    }
  }, [refreshKey, vpnRetry])

  return (
    <div ref={container} className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2"><h1 className="text-lg font-semibold tracking-tight">Network</h1>{onOpenSettings ? <div className="flex flex-wrap gap-2"><Button size="sm" variant="secondary" data-record-focus="queue" onClick={() => { remember('queue'); onOpenSettings('queue') }}>Smart Queue</Button><Button size="sm" variant="secondary" data-record-focus="services" onClick={() => { remember('services'); onOpenSettings('services') }}>Services</Button><Button size="sm" variant="secondary" data-record-focus="ddns" onClick={() => { remember('ddns'); onOpenSettings('ddns') }}>DDNS</Button></div> : null}</div>
      {networkState === 'error' && network.length > 0 ? <p role="status" className="text-sm text-muted-foreground">Network data could not be refreshed. Showing the last received interfaces.</p> : null}

      <Card className="gap-0 py-0">
        <CardHeader className={SECTION_HEADER}>
          <CardTitle className={SECTION_TITLE}>Local</CardTitle>
        </CardHeader>
        <CardContent className="divide-y px-0">
          {networkState === 'loading' && lans.length === 0 ? <NetworkSkeleton label="Loading local networks…" /> : lans.length === 0 ? (
            <p role="status" className="px-6 py-6 text-sm text-muted-foreground">{networkState === 'loading' ? 'Loading local networks…' : networkState === 'error' ? 'Local networks could not be loaded.' : 'No local networks reported by the current source.'}</p>
          ) : (
            lans.map((n) => (
              <NetworkRow
                key={n.uuid || n.name}
                n={n}
                routerPorts={routerPorts}
                onClick={() => n.uuid && onSelectLan(n.uuid)}
                clickable={!!n.uuid}
              />
            ))
          )}
        </CardContent>
      </Card>

      <Card className="gap-0 py-0">
        <CardHeader className={`${SECTION_HEADER} flex flex-wrap items-start justify-between gap-3`}>
          <CardTitle className={SECTION_TITLE} title={wanTest ? wanCheckTooltip(wanTest, nowMs) : undefined}>WAN</CardTitle>
          <CardAction className="min-w-0 max-w-full">
            <div className="flex flex-wrap items-center gap-2">
              {extrasProvenance ? (
                <>
                  <SourceBadge {...extrasProvenance} />
                  {extrasProvenance.stale ? <Badge variant="outline">WAN settings may be outdated</Badge> : null}
                </>
              ) : null}
              <FeatureChip value={features?.dual_wan} on="Dual WAN" />
              <FeatureChip
                value={features?.single_wan_conn_check}
                on="Connection checks on"
              />
              <MultiWanChip wanType={wanType} wans={wans} />
            </div>
          </CardAction>
        </CardHeader>
        <CardContent className="px-0">
          {networkState === 'loading' && wans.length === 0 ? <NetworkSkeleton label="Loading WAN interfaces…" rows={1} /> : wans.length === 0 ? (
            <p role="status" className="px-6 py-6 text-sm text-muted-foreground">{networkState === 'loading' ? 'Loading WAN interfaces…' : networkState === 'error' ? 'WAN interfaces could not be loaded.' : 'No WAN interfaces reported by the current source.'}</p>
          ) : (
            <div className="divide-y">
              {wans.map((n) => <WanRow key={n.uuid || n.name} n={n} routerPorts={routerPorts} />)}
            </div>
          )}
          {vpnState !== 'loading' && wanGroups.length > 0 ? <VirtWanStrip virtWans={wanGroups} /> : null}
        </CardContent>
      </Card>

      <VPNRegion
        vpn={vpn ? (anon ? anonymizeVPN(anon, { ...vpn, virt_wans: vpnGroups }) : { ...vpn, virt_wans: vpnGroups }) : null}
        state={vpnState}
        onRetry={() => { setVpnState('loading'); setVpnRetry((value) => value + 1) }}
      />
    </div>
  )
}

function VPNRegion({ vpn, state, onRetry }: { vpn: VPNInventory | null; state: 'loading' | 'ready' | 'unavailable' | 'error'; onRetry: () => void }) {
  const peers = [...(vpn?.wg_peers ?? []), ...(vpn?.awg_peers ?? [])]
  const families = (vpn?.client_profiles ?? []).filter((f) => (f.profiles?.length ?? 0) > 0)
  const vips = vpn?.vips ?? []
  const virt = vpn?.virt_wans ?? []
  const hasData = peers.length > 0 || families.length > 0 || vips.length > 0 || virt.length > 0

  return (
    <Card className="gap-0 py-0">
      <CardHeader className={`${SECTION_HEADER} flex flex-wrap items-center justify-between gap-3`}>
        <CardTitle className={SECTION_TITLE}>VPN</CardTitle>
        <CardAction>
          <SourceBadge source={vpn?.source} stale={vpn?.stale} reason={vpn?.reason} />
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-4 px-0 pb-4">
        {state === 'loading' && !hasData ? <NetworkSkeleton label="Loading VPN inventory…" /> : state !== 'ready' || !hasData ? <div className="space-y-2 px-6 py-2 text-sm text-muted-foreground">
          <p role="status">{state === 'loading' ? 'Loading VPN inventory…' : state === 'unavailable' ? 'VPN inventory is unavailable from the current source.' : state === 'error' ? 'VPN inventory could not be refreshed.' : 'No VPN peers, profiles, or virtual networks reported by the current source.'}{hasData && (state === 'error' || state === 'unavailable') ? ' Showing the last received inventory.' : ''}</p>
          {state === 'error' || state === 'unavailable' ? <button type="button" className="rounded-sm font-medium text-foreground underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-ring" onClick={onRetry}>Retry</button> : null}
        </div> : null}
        {peers.length > 0 ? (
          <VPNSection title="WireGuard peers">
            {peers.map((p, i) => (
              <PeerRow key={`${p.name}-${p.intf}-${i}`} p={p} />
            ))}
          </VPNSection>
        ) : null}
        {families.map((f) => (
          <VPNSection key={f.family} title={FAMILY_LABEL[f.family] || f.family}>
            {f.profiles.map((p) => (
              <ProfileRow key={p.profile_id || p.display_name} p={p} />
            ))}
          </VPNSection>
        ))}
        {vips.length > 0 ? (
          <VPNSection title="Virtual IPs (VIP)">
            {vips.map((v) => (
              <VIPRow key={v.uid || v.ip || v.name} v={v} />
            ))}
          </VPNSection>
        ) : null}
        {virt.length > 0 ? (
          <VPNSection title="Virtual WANs">
            {virt.map((v) => (
              <VirtRow key={v.uuid || v.name} v={v} />
            ))}
          </VPNSection>
        ) : null}
      </CardContent>
    </Card>
  )
}

function VPNSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <div className="px-6 pb-2 text-sm font-medium text-muted-foreground">{title}</div>
      <div className="divide-y">{children}</div>
    </div>
  )
}

function PeerRow({ p }: { p: VPNPeer }) {
  const key = p.public_key ? `${p.public_key.slice(0, 8)}…` : '—'
  return (
    <div className="space-y-1.5 px-6 py-3 text-sm">
      <span className="font-medium [overflow-wrap:anywhere]" title={p.public_key ? `Public key: ${key}` : undefined}>{p.name || '—'}</span>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
        {p.intf ? <span className="font-mono [overflow-wrap:anywhere]">{p.intf}</span> : null}
        {p.rx_bytes != null || p.tx_bytes != null ? <span className="inline-flex flex-wrap gap-x-3 gap-y-1 tabular-nums">
          <span><span aria-hidden>↓ </span><span className="sr-only">Received </span>{fmtBytes(p.rx_bytes)}</span>
          <span><span aria-hidden>↑ </span><span className="sr-only">Sent </span>{fmtBytes(p.tx_bytes)}</span>
        </span> : null}
      </div>
    </div>
  )
}

function ProfileRow({ p }: { p: VPNClientFamily['profiles'][number] }) {
  const label = p.display_name || (p.profile_id ? `Profile ID: ${p.profile_id}` : 'Unnamed profile')
  const status = p.status || '—'
  const state = status.toLowerCase()
  return (
    <div className="flex items-start justify-between gap-4 px-6 py-3 text-sm">
      <div className="min-w-0 space-y-1">
        <div className="font-medium [overflow-wrap:anywhere]">{label}</div>
        {p.remote_ip || p.local_ip ? <div className="font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]" title={p.remote_ip ? 'Remote IP' : 'Local IP'}>{p.remote_ip || p.local_ip}</div> : null}
      </div>
      <span className="inline-flex shrink-0 items-center gap-1.5 pt-0.5 text-xs text-muted-foreground">
        <span aria-hidden className={cn('size-1.5 rounded-full', state === 'connected' ? 'bg-emerald-400' : state === 'connecting' ? 'bg-amber-400' : state === 'error' || state === 'failed' ? 'bg-red-400' : 'bg-muted-foreground/40')} />
        {status.charAt(0).toUpperCase() + status.slice(1)}
      </span>
    </div>
  )
}

function VIPRow({ v }: { v: VPNVIP }) {
  return (
    <div className={VPN_GRID}>
      <div className="min-w-0 [overflow-wrap:anywhere] font-medium">{v.name || (v.uid ? `ID: ${v.uid}` : 'Unnamed virtual IP')}</div>
      <div className="min-w-0 [overflow-wrap:anywhere] font-mono text-muted-foreground">{v.ip ? `IP address: ${v.ip}` : 'IP address not reported'}</div>
      <div />
    </div>
  )
}

function VirtRow({ v }: { v: VPNVirtWAN }) {
  return (
    <div className={VPN_GRID}>
      <div className="min-w-0 [overflow-wrap:anywhere] font-medium">{v.name || (v.uuid ? `ID: ${v.uuid}` : 'Unnamed virtual WAN')}</div>
      <div className="min-w-0 text-muted-foreground [overflow-wrap:anywhere]">{readableWanType(v.type)}</div>
      <div className="min-w-0 [overflow-wrap:anywhere] text-muted-foreground">{v.conn_state || null}</div>
    </div>
  )
}

function FeatureChip({
  value,
  on,
}: {
  value?: boolean
  on: string
}) {
  if (value !== true) return null
  return <Badge variant="outline">{on}</Badge>
}

function readableWanType(value?: string): string {
  return wanTypeLabel(value) || value?.replace(/_/g, ' ') || 'Type not reported'
}

function VirtWanStrip({ virtWans }: { virtWans: VirtWAN[] }) {
  return (
    <div className="space-y-1 border-t border-dashed px-6 py-3 text-xs text-muted-foreground [overflow-wrap:anywhere]">
      {virtWans.map((wan, i) => {
        const parts = [wan.name || (wan.uuid ? `ID: ${wan.uuid}` : 'Virtual WAN'), wan.type ? readableWanType(wan.type) : null, wan.conn_state].filter(Boolean)
        if (wan.failback) parts.push('Failback')
        if (wan.strict_vpn) parts.push('Strict VPN')
        return <div key={wan.uuid || wan.name || i}>{parts.join(' · ')}</div>
      })}
    </div>
  )
}

function wanCheckTooltip(wanTest: WanTest, nowMs: number): string | undefined {
  const checks = Object.entries(wanTest.wans).flatMap(([iface, wan]) => {
    if (wan.ts == null) return []
    const tsSec = wan.ts > 1e12 ? wan.ts / 1000 : wan.ts
    const age = fmtRelative(tsSec, nowMs)
    return [`${iface} · Checked ${age === 'now' ? 'just now' : `${age} ago`}${wan.failures?.length ? ` · ${wan.failures.join(' · ')}` : ''}`]
  })
  return checks.length ? checks.join('\n') : undefined
}

function lanBucket(n: NetIface): number {
  const name = n.name
  if (name.startsWith('wg') || name.startsWith('tun_fwvpn')) return 3
  if ((n.intfs ?? []).some((i) => i.startsWith('wlan'))) return 2
  if (n.vid) return 1
  return 0
}

function lanOrder(a: NetIface, b: NetIface): number {
  const d = lanBucket(a) - lanBucket(b)
  if (d !== 0) return d
  return netLabel(a).localeCompare(netLabel(b), undefined, { sensitivity: 'base' })
}

function MultiWanChip({ wanType, wans }: { wanType?: string; wans: NetIface[] }) {
  const label = wanTypeLabel(wanType)
  if (!label && wans.length < 2) return null
  if (label === 'Single' && wans.length < 2) return null

  const primary = wans.find((w) => w.wan_active)
  const standby = wans.find((w) => w.wan_active === false)
  const failover = label === 'Failover' || wanType === 'primary_standby'
  const Icon = failover ? ArrowLeftRight : Shuffle

  return (
    <div className="inline-flex min-w-0 max-w-full flex-wrap items-center gap-2 rounded-md border bg-muted/50 px-2.5 py-1 text-xs [overflow-wrap:anywhere]">
      <Icon className="size-3.5 shrink-0 text-muted-foreground" />
      <span className="font-medium">{label || 'Multi-WAN'}</span>
      {primary && standby ? (
        <span className="text-muted-foreground">
          {netLabel(primary)}
          <span className="mx-1">→</span>
          {netLabel(standby)}
        </span>
      ) : null}
    </div>
  )
}

function NetworkRow({
  n,
  onClick,
  clickable,
  routerPorts,
}: {
  n: NetIface
  onClick: () => void
  clickable: boolean
  routerPorts: RouterPort[]
}) {
  const chips = portChips(n.intfs, n.vid, routerPorts)
  const hasWifi = (n.intfs ?? []).some((i) => i.startsWith('wlan'))
  const vpn = n.name.startsWith('wg') || n.name.startsWith('tun_fwvpn')
  const cidr = n.subnet || n.ip || '—'

  const inner = (
    <div className={LAN_GRID}>
      <div className="min-w-0 space-y-1 xl:contents">
        <div className="min-w-0 [overflow-wrap:anywhere] font-medium">{netLabel(n)}</div>
        <div className="min-w-0 [overflow-wrap:anywhere] font-mono text-xs text-muted-foreground xl:text-sm">{cidr}</div>
      </div>
      <div className="flex max-w-36 flex-wrap items-center justify-end gap-2 xl:contents">
        <div>
          {n.vid ? <Badge variant="outline" className="font-mono">VLAN {n.vid}</Badge> : null}
        </div>
        <div className="flex size-6 items-center justify-center empty:hidden xl:empty:flex">
          {hasWifi ? <WifiChip /> : null}
        </div>
        <div className={cn(vpn && 'hidden xl:invisible xl:block')}>
          <GoldPortChips chips={chips} />
        </div>
      </div>
    </div>
  )

  if (clickable) {
    return (
      <button type="button" className="w-full text-left hover:bg-accent/40 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring" onClick={onClick}>
        {inner}
      </button>
    )
  }
  return inner
}

function WanRow({ n, routerPorts }: { n: NetIface; routerPorts: RouterPort[] }) {
  const interfaces = n.intfs?.length ? n.intfs : [n.name]
  const chips = portChips(interfaces, undefined, routerPorts)
  const addr = n.ip || n.subnet || '—'
  const mode = n.dhcp ? 'DHCP' : 'Static'
  const status = n.wan_active == null ? null : n.wan_active ? 'Active' : 'Standby'

  return (
    <div className="@container">
      <div className={WAN_GRID}>
        <div className="min-w-0 space-y-1 @min-[40rem]:contents">
          <div className="min-w-0 [overflow-wrap:anywhere] font-medium">{netLabel(n)}</div>
          <div className="min-w-0 [overflow-wrap:anywhere] font-mono text-muted-foreground">{addr}</div>
        </div>
        <div className="flex max-w-40 flex-wrap items-center justify-end gap-2 @min-[40rem]:contents">
          <div className="text-muted-foreground">{mode}</div>
          <div className="text-muted-foreground">{n.wan_ready == null ? '—' : n.wan_ready ? 'Ready' : 'Not ready'}</div>
          <div>{status ? <Badge variant={n.wan_active ? 'default' : 'secondary'}>{status}</Badge> : null}</div>
          <GoldPortChips chips={chips} />
        </div>
      </div>
    </div>
  )
}

function WifiChip() {
  return (
    <span
      title="Wi-Fi"
      className="inline-flex size-6 items-center justify-center rounded border border-transparent bg-sky-500 text-white"
    >
      <Wifi className="size-3.5" aria-label="Wi-Fi" />
    </span>
  )
}

function GoldPortChips({ chips, up }: { chips: PortChip[]; up?: boolean[] }) {
  return (
    <div className="inline-flex max-w-full flex-wrap gap-1">
      {chips.map((c, i) => (
        <span
          key={c.n}
          title={`${c.label ?? `Port ${c.n}`}${c.tagged ? ' tagged' : ''}`}
          role="img"
          aria-label={`${c.label ?? `Port ${c.n}`}: ${c.unused ? 'not assigned to this network' : c.tagged ? 'tagged' : 'assigned'}`}
          className={cn(
            'inline-flex size-6 items-center justify-center rounded border',
            c.unused && 'border-dashed border-muted-foreground/30 text-muted-foreground/40',
            !c.unused && !c.tagged && 'border-transparent bg-foreground/80 text-background',
            !c.unused &&
              c.tagged &&
              'border-muted-foreground bg-[repeating-linear-gradient(-45deg,transparent,transparent_2px,rgba(128,128,128,0.25)_2px,rgba(128,128,128,0.25)_4px)]',
            up && up[i] === false && 'opacity-40',
          )}
        >
          <EthernetPort className="size-3.5" aria-hidden />
        </span>
      ))}
    </div>
  )
}

export { GoldPortChips }
