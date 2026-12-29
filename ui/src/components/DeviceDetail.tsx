import { useHostPolicySafety } from '@/lib/host-policy-safety'
import { confirmsHostPolicy, isHostPolicy } from '@/lib/host-policy'
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

import { DeviceTrafficCard, DeviceProtectionSummary } from '@/components/DeviceActivity'
import { DeviceDestinationsCard } from '@/components/DeviceDestinations'
import { ReportedDevicePorts } from '@/components/ReportedDevicePorts'
import { protectionOverrideLabel, type ProtectionService } from '@/lib/protection-scopes'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { DeviceIcon } from '@/components/DeviceIcon'
import { Flag } from '@/components/Flag'
import { ContentSkeleton } from '@/components/Skeleton'
import { IndeterminateBar } from '@/components/IndeterminateBar'
import { Toast } from '@/components/Toast'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch as Toggle } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { api } from '@/lib/api'
import {
  deviceOnline,
  fmtBytes,
  netLabel,
  preferredName,
} from '@/lib/format'
import type { PortLoc } from '@/lib/switch-port'
import type { Device, FwAppHostPolicy, ModuleInfo, NetIface, RankedFlow, Tag, WirelessClient } from '@/lib/types'
import { cn } from '@/lib/utils'

const SECTION_HEADER = 'px-6 pt-6 pb-4'
const SECTION_TITLE = 'text-xl font-normal leading-8 text-muted-foreground'
const ROW = 'grid grid-cols-1 gap-1 px-4 py-3 text-sm @min-[24rem]:grid-cols-[7rem_minmax(0,1fr)] @min-[24rem]:gap-4 @min-[24rem]:px-6'

/** Redis local:domain:suffix when known — empty if unset (no invented default). */
export function normalizeDomainSuffix(suffix?: string | null): string {
  return (suffix ?? '').trim().replace(/^\.+|\.+$/g, '').toLowerCase()
}

/** Hostname label only — strip a trailing known suffix if present. */
export function dnsHostnameLabel(host: string, suffix: string): string {
  const h = host.trim()
  const s = normalizeDomainSuffix(suffix)
  if (!h || !s) return h
  const lower = h.toLowerCase()
  const tail = '.' + s
  if (lower.endsWith(tail) && lower.length > tail.length) {
    return h.slice(0, h.length - tail.length)
  }
  return h
}

export function formatLocalFQDN(host: string, suffix?: string | null): string {
  const s = normalizeDomainSuffix(suffix)
  const label = dnsHostnameLabel(host, s)
  if (!label) return ''
  return s ? `${label}.${s}` : label
}

export type DeviceDetailModel = {
  mac: string
  name: string
  ip?: string
  ipv6?: string[]
  vendor?: string
  type?: string
  local_domain?: string
  last_active_ts?: number
  hostname?: string
  os?: string
  upload?: number
  download?: number
  traffic_24h?: Device['traffic_24h']
  destinations_24h?: Device['destinations_24h']
  top_dests?: RankedFlow[]
  tx_kbps?: number
  rx_kbps?: number
  ssid?: string
  band?: string
  ap_mac?: string
  ap_name?: string
  intf_uuid?: string
  tag_ids?: string[]
  dap?: Device['dap']
  ports?: Device['ports']
}

export function deviceFromCatalog(
  d: Device | undefined,
  wifi?: WirelessClient | null,
): DeviceDetailModel | null {
  if (!d && !wifi) return null
  if (!d && wifi) {
    return {
      mac: wifi.mac,
      name: wifi.name?.trim() || wifi.hostname?.trim() || wifi.mac,
      ip: wifi.ip,
      hostname: wifi.hostname,
      os: wifi.os,
      tx_kbps: wifi.tx_kbps,
      rx_kbps: wifi.rx_kbps,
      ssid: wifi.ssid,
      band: wifi.band,
      ap_mac: wifi.ap_mac,
      ap_name: wifi.ap_name,
      last_active_ts: Date.now() / 1000,
    }
  }
  const cat = d!
  return {
    mac: cat.mac,
    name: preferredName(cat),
    ip: cat.ip || wifi?.ip,
    ipv6: cat.ipv6,
    vendor: cat.vendor,
    type: cat.type,
    local_domain: cat.local_domain,
    last_active_ts: cat.last_active_ts,
    hostname: cat.hostname || wifi?.hostname,
    os: cat.os || wifi?.os,
    upload: cat.upload,
    download: cat.download,
    top_dests: cat.top_dests,
    traffic_24h: cat.traffic_24h,
    destinations_24h: cat.destinations_24h,
    tx_kbps: cat.tx_kbps || wifi?.tx_kbps,
    rx_kbps: cat.rx_kbps || wifi?.rx_kbps,
    ssid: cat.ssid || wifi?.ssid,
    band: cat.band || wifi?.band,
    ap_mac: cat.ap_mac || wifi?.ap_mac,
    ap_name: cat.ap_name || wifi?.ap_name,
    intf_uuid: cat.intf_uuid,
    tag_ids: cat.tag_ids,
    dap: cat.dap,
    ports: cat.ports,
  }
}

function fmtRate(kbps?: number): string {
  if (kbps == null || kbps <= 0) return ''
  if (kbps >= 1_000_000) return `${(kbps / 1_000_000).toFixed(1)} Gbps`
  if (kbps >= 1000) return `${Math.round(kbps / 1000)} Mbps`
  return `${kbps} kbps`
}

function FactRows({ rows, empty = true }: { rows: { label: string; value: string; title?: string }[]; empty?: boolean }) {
  if (rows.length === 0) {
    return empty ? <p className="px-6 py-6 text-sm text-muted-foreground">—</p> : null
  }
  return (
    <>
      {rows.map((r) => (
        <div key={r.label} className={ROW}>
          <div className="text-muted-foreground">{r.label}</div>
          <div title={r.title} className="min-w-0 [overflow-wrap:anywhere] font-medium">{r.value}</div>
        </div>
      ))}
    </>
  )
}

export function DeviceDetail({
  device,
  nowMs,
  lan,
  port,
  groupLabel,
  tags = [],
  writesAllowed = true,
  labelTag,
  unifi,
  domainSuffix,
  trafficSource,
  timeZone,
  onRenamed,
  onDNSUpdated,
  onGroupUpdated,
  onOpenFlows,
  onOpenProtectionScope,
  policyInputs,
}: {
  device: DeviceDetailModel
  nowMs: number
  lan?: NetIface
  port?: PortLoc
  groupLabel?: string
  writesAllowed?: boolean
  tags?: Tag[]
  labelTag?: (id: string, preferType?: string) => string
  unifi?: ModuleInfo | null
  trafficSource?: string
  timeZone?: string
  domainSuffix?: string | null
  onRenamed?: (mac: string, name: string) => void
  onDNSUpdated?: (mac: string, hostname: string) => void
  onGroupUpdated?: (mac: string, tagIds: string[]) => void
  onOpenFlows?: () => void
  onOpenProtectionScope?: (service: ProtectionService) => void
  policyInputs?: ReactNode
}) {
  const [sectionValue, setSection] = useNavigationViewState('device.section', 'activity')
  const section = ['protection', 'details'].includes(sectionValue) ? sectionValue : 'activity'
  const online = deviceOnline(
    { mac: device.mac, name: device.name, last_active_ts: device.last_active_ts },
    nowMs,
  )
  const wireless = !!(device.ssid || device.band || device.ap_mac)
  const suffix = normalizeDomainSuffix(domainSuffix)
  const [controlAvailable, setControlReady] = useState(false)
  const controlReady = writesAllowed && controlAvailable
  const [wakeBusy, setWakeBusy] = useState(false)
  const [toast, setToast] = useState<string | null>(null)
  const [displayName, setDisplayName] = useState(device.name)
  const [displayDomain, setDisplayDomain] = useState(
    () => dnsHostnameLabel(device.local_domain ?? '', suffix),
  )
  const [renaming, setRenaming] = useState(false)
  const [editingDNS, setEditingDNS] = useState(false)
  const [draftName, setDraftName] = useState(device.name)
  const [draftDNS, setDraftDNS] = useState(() => dnsHostnameLabel(device.local_domain ?? '', suffix))
  const [pushUnifi, setPushUnifi] = useState(false)
  const [renameBusy, setRenameBusy] = useState(false)
  const [dnsBusy, setDnsBusy] = useState(false)
  const [hostPolValue, setHostPol] = useState<FwAppHostPolicy | null>(null)
  const hostPol = isHostPolicy(hostPolValue, device.mac) ? hostPolValue : null
  const [polBusy, setPolBusy] = useState(false)
  const [policyLocks, setPolicyLocks] = useHostPolicySafety()
  const polUncertain = !!policyLocks[device.mac]
  const setPolUncertain = (locked: boolean) => setPolicyLocks((prev) => ({ ...prev, [device.mac]: locked }))
  const [draftNote, setDraftNote] = useState('')

  const groupTags = useMemo(
    () =>
      tags
        .filter((t) => !t.type || t.type === 'group')
        .slice()
        .sort((a, b) => a.name.localeCompare(b.name)),
    [tags],
  )
  const groupTagLabel = (id: string) => {
    const t = groupTags.find((g) => g.id === id)
    if (!t) return id
    const fromApp = labelTag?.(t.id, 'group')
    if (fromApp && fromApp !== t.id) return fromApp
    return t.name || id
  }
  const selectedGroupId = hostPol?.tags?.[0] ?? device.tag_ids?.[0] ?? ''

  const unifiPushAvailable =
    !!unifi?.enabled && unifi.status === 'ok' && !!unifi.name_sync_enabled

  useEffect(() => {
    const label = dnsHostnameLabel(device.local_domain ?? '', suffix)
    setDisplayName(device.name)
    setDraftName(device.name)
    setDisplayDomain(label)
    setDraftDNS(label)
    setRenaming(false)
    setEditingDNS(false)
  }, [device.name, device.local_domain, device.mac, suffix])

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      try {
        const r = await api('/v1/fw-app/status')
        if (!r.ok || cancelled) return
        const st = (await r.json()) as { paired?: boolean; state?: string }
        if (!cancelled) setControlReady(!!st.paired && st.state === 'lan-ok')
      } catch {
        if (!cancelled) setControlReady(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    if (!controlReady) {
      setHostPol(null)
      return
    }
    const controller = new AbortController()
    setPolBusy(true)
    void (async () => {
      try {
        const r = await api(`/v1/fw-app/hosts/policy?mac=${encodeURIComponent(device.mac)}`, {
          cache: 'no-store', signal: controller.signal,
        })
        if (!r.ok) throw new Error('unavailable')
        const body = await r.json() as { policy?: unknown }
        if (!isHostPolicy(body.policy, device.mac)) throw new Error('invalid policy response')
        if (!controller.signal.aborted) {
          setHostPol(body.policy)
          setDraftNote(body.policy.note ?? '')
        }
      } catch {
        if (!controller.signal.aborted) setHostPol(null)
      } finally { if (!controller.signal.aborted) setPolBusy(false) }
    })()
    return () => controller.abort()
  }, [controlReady, device.mac])

  function startRename() {
    setEditingDNS(false)
    setDraftName(displayName)
    setPushUnifi(unifiPushAvailable && !!unifi?.name_sync_auto)
    setRenaming(true)
  }

  function startDNS() {
    setRenaming(false)
    setDraftDNS(displayDomain)
    setEditingDNS(true)
  }

  async function wake() {
    if (!controlReady || wakeBusy) return
    setWakeBusy(true)
    try {
      const r = await api('/v1/fw-app/wol', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mac: device.mac }),
      })
      const body = (await r.json().catch(() => ({}))) as { error?: string }
      if (!r.ok) {
        setToast(body.error || 'Wake failed')
        return
      }
      setToast(`Wake sent · ${displayName}`)
    } catch {
      setToast('Wake failed')
    } finally {
      setWakeBusy(false)
    }
  }

  async function saveRename() {
    if (!controlReady || renameBusy) return
    const name = draftName.trim()
    if (!name) {
      setToast('Name required')
      return
    }
    setRenameBusy(true)
    try {
      const r = await api('/v1/fw-app/hosts/rename', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          mac: device.mac,
          name,
          push_unifi: unifiPushAvailable ? pushUnifi : false,
        }),
      })
      const body = (await r.json().catch(() => ({}))) as {
        error?: string
        name?: string
        unifi_warning?: string
        unifi_pushed?: boolean
      }
      if (!r.ok) {
        setToast(body.error || 'Rename failed')
        return
      }
      const next = body.name || name
      setDisplayName(next)
      setRenaming(false)
      onRenamed?.(device.mac, next)
      setToast(body.unifi_warning ? `Renamed · ${body.unifi_warning}` : 'Renamed')
    } catch {
      setToast('Rename failed')
    } finally {
      setRenameBusy(false)
    }
  }

  async function saveDNS() {
    if (!controlReady || dnsBusy) return
    const hostname = dnsHostnameLabel(draftDNS, suffix)
    setDnsBusy(true)
    try {
      const r = await api('/v1/fw-app/hosts/dns', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mac: device.mac, hostname }),
      })
      const body = (await r.json().catch(() => ({}))) as {
        error?: string
        hostname?: string
      }
      if (!r.ok) {
        setToast(body.error || 'DNS update failed')
        return
      }
      const next = dnsHostnameLabel(body.hostname ?? hostname, suffix)
      setDisplayDomain(next)
      setEditingDNS(false)
      onDNSUpdated?.(device.mac, next)
      setToast('Saved')
    } catch {
      setToast('DNS update failed')
    } finally {
      setDnsBusy(false)
    }
  }

  async function setPolicy(patch: {
    monitor?: boolean
    isolation?: boolean
    emergency?: boolean
    adblock?: boolean
    family?: boolean
    note?: string
    tags?: string[]
  }) {
    if (!controlReady || polBusy || polUncertain || !hostPol || Object.keys(patch).some((field) => hostPol.known?.[field] !== true)) return
    const prev = hostPol
    setPolBusy(true)
    try {
      const r = await api('/v1/fw-app/hosts/policy', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mac: device.mac, baseline: prev, ...patch }),
        cache: 'no-store',
      })
      const body = (await r.json().catch(() => ({}))) as {
        error?: string
        policy?: FwAppHostPolicy
      }
      if (!r.ok || !confirmsHostPolicy(body.policy, device.mac, patch)) {
        setHostPol(prev)
        setPolUncertain(true)
        setToast(r.status === 409 ? 'Policy changed; no change submitted. Reload policy before another edit.' : 'Policy outcome could not be confirmed. Reload policy before another edit.')
        return
      }
      setHostPol(body.policy)
      setDraftNote(body.policy.note ?? '')
      if (patch.tags) onGroupUpdated?.(device.mac, body.policy.tags ?? [])
    } catch {
      setHostPol(prev)
      setPolUncertain(true)
      setToast('Policy outcome could not be confirmed. Reload policy before another edit.')
    } finally {
      setPolBusy(false)
    }
  }

  async function reloadPolicy() {
    if (polBusy) return
    setPolBusy(true)
    try {
      const r = await api(`/v1/fw-app/hosts/policy?mac=${encodeURIComponent(device.mac)}&refresh=1`, { cache: 'no-store' })
      const body = await r.json() as { policy?: FwAppHostPolicy }
      if (!r.ok || !isHostPolicy(body.policy, device.mac)) throw new Error('unavailable')
      setHostPol(body.policy)
      if (!polUncertain || draftNote === (hostPol?.note ?? '')) setDraftNote(body.policy.note ?? '')
      setPolUncertain(false)
    } catch { setToast('Policy could not be reloaded. Previous observations retained.') }
    finally { setPolBusy(false) }
  }

  async function saveNote() {
    if (!controlReady || polBusy || polUncertain) return
    await setPolicy({ note: draftNote.trim() })
  }

  const identity = useMemo(() => {
    const rows: { label: string; value: string; title?: string }[] = []
    if (device.hostname && device.hostname !== displayName) {
      rows.push({ label: 'Hostname', value: device.hostname })
    }
    if (device.vendor) rows.push({ label: 'Manufacturer', value: device.vendor })
    if (device.type) rows.push({ label: 'Type', value: device.type === 'nas&server' ? 'Server / NAS' : device.type === 'sensor&automation' ? 'Sensor / automation' : device.type.replace(/_/g, ' ') })
    if (device.os) rows.push({ label: 'OS', value: device.os })
    if (groupLabel && !controlReady) rows.push({ label: 'Group', value: groupLabel })
    return rows
  }, [device, groupLabel, displayName, controlReady])

  const showDomainRow = controlReady || !!displayDomain

  const link = useMemo(() => {
    const rows: { label: string; value: string; title?: string }[] = []
    if (lan) rows.push({ label: 'Network', value: netLabel(lan) })
    if (port) rows.push({ label: 'Port', value: port.label })
    if (device.ssid) rows.push({ label: 'SSID', value: device.ssid })
    if (device.band) rows.push({ label: 'Band', value: `${device.band} GHz` })
    if (device.ap_name || device.ap_mac) {
      rows.push({ label: 'AP', value: device.ap_name || device.ap_mac || '—' })
    }
    const tx = fmtRate(device.tx_kbps)
    const rx = fmtRate(device.rx_kbps)
    if (tx || rx) {
      rows.push({
        label: 'Rate',
        value: [tx && `↑ ${tx}`, rx && `↓ ${rx}`].filter(Boolean).join(' · '),
      })
    }
    if (device.ipv6?.length) rows.push({ label: 'IPv6', value: device.ipv6.join(', ') })
    return rows
  }, [device, lan, port])

  return (
    <div className="space-y-4">
      <Card className="@container gap-0 py-0">
        <CardContent className="grid grid-cols-[3rem_minmax(0,1fr)] items-center gap-3 px-4 py-4 @min-[32rem]:flex @min-[32rem]:flex-wrap @min-[32rem]:gap-4 @min-[32rem]:px-6 @min-[32rem]:py-5">
          <div className="flex size-12 shrink-0 items-center justify-center rounded-xl border bg-muted/40">
            <DeviceIcon type={device.type || (wireless ? 'phone' : undefined)} className="size-6 text-[#027BFF]" />
          </div>
          <div className="min-w-0 flex-1">
            <div className="text-lg font-semibold tracking-tight [overflow-wrap:anywhere]">{displayName}</div>
            <div className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
              <span className="min-w-0 font-mono [overflow-wrap:anywhere]">{device.mac}</span>
              {device.ip ? <span className="min-w-0 font-mono [overflow-wrap:anywhere]">{device.ip}</span> : null}
            </div>
          </div>
          <div className="col-span-2 flex min-w-0 flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-2 text-sm">
              <span className={cn('size-2 rounded-full', online ? 'bg-emerald-500' : 'bg-zinc-500')} />
              {online ? 'Online' : 'Offline'}
            </span>
            {controlReady ? (
              <>
                <Button type="button" size="sm" variant="outline" disabled={renaming} onClick={startRename}>
                  Rename
                </Button>
                <Button type="button" size="sm" variant="outline" disabled={wakeBusy} onClick={wake}>
                  Wake
                </Button>
              </>
            ) : null}
            {device.ssid ? <Badge variant="secondary">{device.ssid}</Badge> : null}
            {device.band ? <Badge variant="outline">{device.band} GHz</Badge> : null}
            {device.ap_name ? <Badge variant="outline">{device.ap_name}</Badge> : null}
          </div>
        </CardContent>
        {renaming ? (
          <div className="space-y-3 border-t px-6 py-4">
            <Input
              aria-label="Device name"
              value={draftName}
              onChange={(e) => setDraftName(e.target.value)}
              maxLength={64}
              autoFocus
              disabled={renameBusy}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void saveRename()
                if (e.key === 'Escape') setRenaming(false)
              }}
            />
            {unifiPushAvailable ? (
              <label className="flex items-center gap-2 text-sm">
                <Toggle checked={pushUnifi} onCheckedChange={setPushUnifi} disabled={renameBusy} />
                Also update UniFi
              </label>
            ) : null}
            <div className="flex gap-2">
              <Button type="button" size="sm" disabled={renameBusy} onClick={() => void saveRename()}>
                Save
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={renameBusy}
                onClick={() => setRenaming(false)}
              >
                Cancel
              </Button>
            </div>
          </div>
        ) : null}
      </Card>

      {toast
        ? createPortal(<Toast message={toast} onDismiss={() => setToast(null)} />, document.body)
        : null}

      <DeviceTrafficCard timeZone={timeZone} showHistory={section === 'activity'} history={device.traffic_24h} upload={device.upload} download={device.download} periodKnown={trafficSource === 'agent'} />
      {section === 'activity' && onOpenFlows ? <div><Button size="sm" variant="secondary" onClick={onOpenFlows}>Explore device flows</Button></div> : null}
      <div className="grid grid-cols-3 gap-1 rounded-lg border p-1 sm:flex" role="group" aria-label="Device sections">
        {(['activity', 'protection', 'details'] as const).map((tab) => <Button key={tab} type="button" className="min-w-0 text-xs transition-colors sm:text-sm" variant={section === tab ? 'secondary' : 'ghost'} size="sm" aria-pressed={section === tab} onClick={() => setSection(tab)}>{tab[0].toUpperCase() + tab.slice(1)}</Button>)}
      </div>
      <div className={cn('grid min-w-0 items-start gap-4 [&_[data-slot=card]]:min-w-0', section === 'activity' ? 'lg:grid-cols-[minmax(0,1.6fr)_minmax(16rem,1fr)]' : 'lg:grid-cols-2')}>
        {section === 'details' ? (<Card className="@container gap-0 py-0">
          <CardHeader className={SECTION_HEADER}>
            <CardTitle className={SECTION_TITLE}>Identity</CardTitle>
          </CardHeader>
          <CardContent className="divide-y px-0">
            {showDomainRow ? (
              <div className={ROW}>
                <div className="text-muted-foreground">Domain</div>
                <div className="min-w-0">
                  {controlReady && editingDNS ? (
                    <div className="flex flex-wrap items-center gap-2">
                      <div className="flex min-w-0 max-w-xs items-center gap-0.5 font-mono text-sm">
                        <Input
                          aria-label="Device hostname"
                          className="h-8 min-w-0 flex-1"
                          value={draftDNS}
                          onChange={(e) => setDraftDNS(e.target.value)}
                          maxLength={63}
                          autoFocus
                          disabled={dnsBusy}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') void saveDNS()
                            if (e.key === 'Escape') setEditingDNS(false)
                          }}
                        />
                        {suffix ? (
                          <span className="shrink-0 text-muted-foreground">.{suffix}</span>
                        ) : null}
                      </div>
                      <Button type="button" size="xs" disabled={dnsBusy} onClick={() => void saveDNS()}>
                        Save
                      </Button>
                      <Button
                        type="button"
                        size="xs"
                        variant="ghost"
                        disabled={dnsBusy}
                        onClick={() => setEditingDNS(false)}
                      >
                        Cancel
                      </Button>
                    </div>
                  ) : controlReady ? (
                    <button
                      type="button"
                      className="[overflow-wrap:anywhere] text-left font-medium hover:text-[#027BFF]"
                      onClick={startDNS}
                    >
                      {displayDomain ? formatLocalFQDN(displayDomain, suffix) : '—'}
                    </button>
                  ) : (
                    <div className="[overflow-wrap:anywhere] font-medium">
                      {displayDomain ? formatLocalFQDN(displayDomain, suffix) : displayDomain}
                    </div>
                  )}
                </div>
              </div>
            ) : null}
            <FactRows rows={identity} empty={!showDomainRow} />
          </CardContent>
        </Card>) : null}
        {section === 'protection' && device.dap ? <DeviceProtectionSummary timeZone={timeZone} dap={device.dap} /> : null}
        {section === 'protection' ? policyInputs : null}
        {section === 'protection' && controlReady ? <div className="flex flex-wrap items-center justify-between gap-2">
          <p role="status" className="text-sm text-muted-foreground">{polUncertain ? hostPol ? 'Policy needs reloading. Previous observations shown; reload before another edit.' : 'Policy needs reloading before another edit.' : polBusy && !hostPol ? 'Reading device policy observations…' : !hostPol ? 'Device policy observations are unavailable. Reload policy to try again.' : 'Device policy observations; inherited enforcement may differ.'}</p>
          <Button size="sm" variant="secondary" disabled={polBusy} onClick={() => void reloadPolicy()}>Reload policy</Button>
        </div> : null}
        {section === 'protection' && controlReady && polBusy && !hostPol ? <ContentSkeleton label="Loading device policy" rows={2} /> : null}
        {section === 'protection' && controlReady && hostPol ? (
          <Card className="@container gap-0 py-0">
            <CardHeader className={SECTION_HEADER}>
              <CardTitle className={SECTION_TITLE}>Device policy</CardTitle>
            </CardHeader>
            {polBusy ? <IndeterminateBar /> : null}
            <CardContent className="divide-y px-0">
              <div className={ROW}>
                <div className="text-muted-foreground">Monitoring</div>
                <div className="flex justify-end">
                  {hostPol.known?.monitor === true ? <Toggle
                    aria-label="Monitoring"
                    checked={hostPol.monitor}
                    disabled={polBusy || polUncertain}
                    onCheckedChange={(v) => void setPolicy({ monitor: v })}
                  /> : <span className="text-sm text-muted-foreground">Not reported</span>}
                </div>
              </div>
              <div className={ROW}>
                <div className="text-muted-foreground">Ad Block device override<div className="text-xs">{protectionOverrideLabel(hostPol.adblock_state || (hostPol.adblock ? 'on' : 'unknown'))}</div></div>
                <div className="flex justify-end">
                  {onOpenProtectionScope ? <Button size="sm" variant="secondary" disabled={polBusy || polUncertain} onClick={() => onOpenProtectionScope('adblock')}>Edit scope</Button> : hostPol.known?.adblock === true ? <Toggle
                    aria-label={hostPol.adblock ? 'Adblock: use inherited policy' : 'Adblock: enable device override'}
                    checked={!!hostPol.adblock}
                    disabled={polBusy || polUncertain}
                    onCheckedChange={(v) => void setPolicy({ adblock: v })}
                  /> : <span className="text-sm text-muted-foreground">Not reported</span>}
                </div>
              </div>
              <div className={ROW}>
                <div className="text-muted-foreground">Family device override<div className="text-xs">{hostPol.known?.family !== true ? 'Not reported; effective protection is unknown' : hostPol.family ? 'Enabled on this device' : 'Inherited or excluded; effective protection may differ'}</div></div>
                <div className="flex justify-end">
                  {hostPol.known?.family === true ? <Toggle
                    aria-label={hostPol.family ? 'Family: use inherited policy' : 'Family: enable device override'}
                    checked={!!hostPol.family}
                    disabled={polBusy || polUncertain}
                    onCheckedChange={(v) => void setPolicy({ family: v })}
                  /> : <span className="text-sm text-muted-foreground">Not reported</span>}
                </div>
              </div>
              <div className={ROW}>
                <div className="text-muted-foreground">Device Isolation</div>
                <div className="flex justify-end">
                  {hostPol.known?.isolation === true ? <Toggle
                    aria-label="Device isolation"
                    checked={hostPol.isolated}
                    disabled={polBusy || polUncertain}
                    onCheckedChange={(v) => {
                      const ok = window.confirm(
                        v
                          ? 'Isolate this device from the internet?'
                          : 'Remove isolation for this device?',
                      )
                      if (!ok) return
                      void setPolicy({ isolation: v })
                    }}
                  /> : <span className="text-sm text-muted-foreground">Not reported</span>}
                </div>
              </div>
              <div className={ROW}>
                <div className="text-muted-foreground">Emergency Access</div>
                <div className="flex justify-end">
                  {hostPol.known?.emergency === true ? <Toggle
                    aria-label="Device emergency access"
                    checked={!!hostPol.emergency}
                    disabled={polBusy || polUncertain}
                    onCheckedChange={(v) => {
                      const ok = window.confirm(
                        v
                          ? 'Enable emergency access (bypass host ACLs)?'
                          : 'Disable emergency access?',
                      )
                      if (!ok) return
                      void setPolicy({ emergency: v })
                    }}
                  /> : <span className="text-sm text-muted-foreground">Not reported</span>}
                </div>
              </div>
              <div className={ROW}>
                <div className="text-muted-foreground">Group</div>
                <div className="min-w-0">
                  <Select
                    value={hostPol.known?.tags === true ? selectedGroupId || '__none__' : '__unknown__'}
                    disabled={polBusy || polUncertain || hostPol.known?.tags !== true}
                    onValueChange={(v) => {
                      const tags = v === '__none__' ? [] : [v]
                      void setPolicy({ tags })
                    }}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent position="popper">
                      {hostPol.known?.tags !== true ? <SelectItem value="__unknown__">Not reported</SelectItem> : null}
                      <SelectItem value="__none__">None</SelectItem>
                      {groupTags.map((t) => (
                        <SelectItem key={t.id} value={t.id}>
                          {groupTagLabel(t.id)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className={ROW}>
                <div className="text-muted-foreground">Note</div>
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <Input
                    className="h-8 min-w-0 flex-1"
                    aria-label="Device note"
                    aria-describedby={draftNote !== (hostPol.note ?? '') ? 'device-policy-note-source' : undefined}
                    value={draftNote}
                    placeholder={hostPol.known?.note === true ? undefined : "Not reported"}
                    onChange={(e) => setDraftNote(e.target.value)}
                    disabled={polBusy || polUncertain || hostPol.known?.note !== true}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') void saveNote()
                    }}
                  />
                  <Button type="button" size="xs" disabled={polBusy || polUncertain || hostPol.known?.note !== true} onClick={() => void saveNote()}>
                    Save
                  </Button>
                  {draftNote !== (hostPol.note ?? '') ? <p id="device-policy-note-source" className="basis-full text-xs text-muted-foreground [overflow-wrap:anywhere]">Reported note: {hostPol.note || 'Empty'}</p> : null}
                </div>
              </div>
            </CardContent>
          </Card>
        ) : null}
{section === 'details' ? (<Card className="@container gap-0 py-0">
          <CardHeader className={SECTION_HEADER}>
            <CardTitle className={SECTION_TITLE}>Link</CardTitle>
          </CardHeader>
          <CardContent className="divide-y px-0">
            <FactRows rows={link} />
          </CardContent>
        </Card>) : null}

        {section === 'activity' && device.destinations_24h ? <DeviceDestinationsCard value={device.destinations_24h} history={device.traffic_24h} timeZone={timeZone} /> : null}
        {section === 'activity' && !device.destinations_24h && device.top_dests?.length ? (
          <Card className="@container min-w-0 gap-0 py-0">
            <CardHeader className={SECTION_HEADER}>
              <CardTitle className={SECTION_TITLE}>Top destinations</CardTitle>
              <p className="text-xs text-muted-foreground">Recent sample</p>
            </CardHeader>
            <CardContent className="px-0 pb-2">
              <div className="divide-y @min-[32rem]:hidden">
                {device.top_dests.map((t) => (
                  <div key={t.id || t.name} className="flex min-w-0 items-center justify-between gap-3 px-4 py-3 text-sm">
                    <div className="min-w-0">
                      <p className="font-mono [overflow-wrap:anywhere]">{t.name}</p>
                      {t.region || t.country ? <p className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground"><Flag cc={t.country} />{t.region || t.country}</p> : null}
                    </div>
                    <div className="shrink-0 space-y-1 text-right font-mono text-xs tabular-nums">
                      <p><span aria-hidden>↑ </span><span className="sr-only">Upload </span>{fmtBytes(t.upload)}</p>
                      <p className="text-muted-foreground"><span aria-hidden>↓ </span><span className="sr-only">Download </span>{fmtBytes(t.download)}</p>
                    </div>
                  </div>
                ))}
              </div>
              <div className="hidden @min-[32rem]:block">
              <Table className="table-fixed">
                <TableHeader>
                  <TableRow>
                    <TableHead>Destination</TableHead>
                    <TableHead className="w-24">Region</TableHead>
                    <TableHead className="w-24 text-right">Upload</TableHead>
                    <TableHead className="w-24 text-right">Download</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {device.top_dests.map((t) => (
                    <TableRow key={t.id || t.name}>
                      <TableCell className="whitespace-normal font-mono [overflow-wrap:anywhere]">{t.name}</TableCell>
                      <TableCell className="whitespace-normal text-muted-foreground [overflow-wrap:anywhere]">
                        <span className="inline-flex max-w-full flex-wrap items-center gap-1">
                          <Flag cc={t.country} />
                          {t.region || t.country || '—'}
                        </span>
                      </TableCell>
                      <TableCell className="text-right font-mono tabular-nums">
                        {fmtBytes(t.upload)}
                      </TableCell>
                      <TableCell className="text-right font-mono tabular-nums">
                        {fmtBytes(t.download)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              </div>
            </CardContent>
          </Card>
        ) : null}
        {section === 'activity' ? <>
          {!device.destinations_24h && !device.top_dests?.length ? <Card className="gap-0 py-0"><CardContent className="px-4 py-4 text-sm text-muted-foreground">No destination sample reported.</CardContent></Card> : null}
          <div className="hidden min-w-0 space-y-4 lg:block">
            <Card className="@container gap-0 py-0"><CardHeader className="px-4 pt-4 pb-2"><CardTitle className="text-sm font-medium">Device</CardTitle></CardHeader><CardContent className="px-0 pb-2"><FactRows rows={[...identity.slice(0, 3), ...link.filter((row) => row.label === 'Network' || row.label === 'Port')]} /><div className="px-4 pt-2"><Button size="xs" variant="ghost" onClick={() => setSection('details')}>All details</Button></div></CardContent></Card>
            {device.dap ? <div className="space-y-1"><DeviceProtectionSummary timeZone={timeZone} dap={device.dap} /><Button size="xs" variant="ghost" onClick={() => setSection('protection')}>Open protection</Button></div> : null}
          </div>
        </> : null}
        {section === 'protection' ? <>
          {onOpenProtectionScope ? <div className="flex flex-wrap gap-2"><Button size="sm" variant="secondary" disabled={!writesAllowed} onClick={() => onOpenProtectionScope('adblock')}>Ad Block scope</Button><Button size="sm" variant="secondary" disabled={!writesAllowed} onClick={() => onOpenProtectionScope('safe_search')}>Safe Search scope</Button></div> : null}
          {device.ports ? <ReportedDevicePorts value={device.ports} /> : null}
          {!device.dap && !device.ports && !(controlReady && hostPol) ? <p className="py-2 text-sm text-muted-foreground">No protection details reported.</p> : null}
        </> : null}
      </div>
    </div>
  )
}

export function groupNameFor(
  d: DeviceDetailModel,
  labelTag: (id: string, preferType?: string) => string,
): string | undefined {
  const id = d.tag_ids?.[0]
  if (!id) return undefined
  return labelTag(id, 'group')
}
