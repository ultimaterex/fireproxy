import { CPUBreakdown } from '@/components/CPUBreakdown'
import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Dialog } from 'radix-ui'

import { LiveThroughput } from '@/components/LiveThroughput'
import type { NetIface } from '@/lib/types'
import { DeviceIcon } from '@/components/DeviceIcon'
import { Flag } from '@/components/Flag'
import { Donut } from '@/components/Donut'
import { RegionMap } from '@/components/RegionMap'
import { SourceBadge } from '@/components/SourceBadge'
import { Skeleton } from '@/components/Skeleton'
import { completeHourPoints, DnsChart, SpeedSpark, speedTrend } from '@/components/SpeedSpark'
import { Toast } from '@/components/Toast'
import { TransferChart } from '@/components/TransferChart'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { api } from '@/lib/api'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { DOWN, UP } from '@/lib/brand'
import { cpuBusy, cpuTone, fmtBytes, fmtCount, fmtMbps, fmtPlan, fmtRelative, fmtTime } from '@/lib/format'
import {
  type Dashboard,
  type LatestView,
  type PersistInfo,
  type RankedFlow,
  type SpeedtestWAN,
} from '@/lib/types'
import { cn } from '@/lib/utils'

export function MetricsTab({
  nowMs: suppliedNowMs, latest, liveInitial, liveNetwork = [],
  persist,
  dashboard,
  agentOnline,
  deviceCount,
  ruleCount,
  onOpenDevices,
  onOpenRules,
  onOpenAlarms,
  onOpenUsage,
  onSelectDevice,
  onSelectRegion,
  onDashboard,
}: {
  nowMs?: number
  latest: LatestView | null
  liveInitial?: LatestView | null
  liveNetwork?: NetIface[]
  persist: PersistInfo
  dashboard: Dashboard | null
  agentOnline: boolean
  deviceCount: number
  ruleCount: number
  onOpenDevices: () => void
  onOpenRules: () => void
  onOpenAlarms?: () => void
  onOpenUsage?: () => void
  onSelectDevice?: (mac: string, label: string) => void
  onSelectRegion?: (cc: string, label: string) => void
  onDashboard?: (dash: Dashboard) => void
}) {
  const [mountedAt] = useState(Date.now)
  const [rankReturnFocus, setRankReturnFocus] = useNavigationViewState('metrics.rankReturnFocus', '')
  const rankContainer = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!rankReturnFocus || (!dashboard && rankReturnFocus !== 'usage')) return
    const target = [...(rankContainer.current?.querySelectorAll<HTMLButtonElement>('button[data-rank-focus]') ?? [])]
      .find(button => button.dataset.rankFocus === rankReturnFocus && button.getClientRects().length > 0)
    if (target && (document.activeElement === document.body || document.activeElement === document.documentElement)) target.focus({ preventScroll: true })
    setRankReturnFocus('')
  }, [rankReturnFocus, dashboard, setRankReturnFocus])
  const nowMs = suppliedNowMs ?? mountedAt
  const [detail, setDetail] = useState<'speed' | null>(null)
  const [heroFrom, setHeroFrom] = useState<HeroRect | null>(null)
  const [speedClosing, setSpeedClosing] = useState(false)
  const speedTileRef = useRef<HTMLButtonElement>(null)
  const snap = latest?.snapshot
  if (!snap && !dashboard) {
    return (
      <p className="text-sm text-muted-foreground">
        {agentOnline ? 'No snapshots yet' : 'Firewalla offline'}
      </p>
    )
  }

  const openSpeed = () => {
    const r = speedTileRef.current?.getBoundingClientRect()
    setHeroFrom(r ? { left: r.left, top: r.top, width: r.width, height: r.height } : null)
    setSpeedClosing(false)
    setDetail('speed')
  }

  const beginCloseSpeed = () => setSpeedClosing(true)

  const closeSpeed = () => {
    setDetail(null)
    setHeroFrom(null)
    setSpeedClosing(false)
  }

  const cpuPct = snap?.cpu && Number.isFinite(snap.cpu.idle) && snap.cpu.idle >= 0 && snap.cpu.idle <= 100 ? cpuBusy(snap.cpu) : null
  const disks = snap?.disks ?? []
  const worstDisk = disks.reduce<(typeof disks)[number] | null>((best, d) => {
    if (!d.mount || d.mount.includes('root-ro') || d.mount.includes('home-ro')) return best
    if (!best || d.capacity > best.capacity) return d
    return best
  }, null)

  const wans = snap
    ? Object.entries(snap.wan ?? {})
        .filter(([iface]) => !iface.includes('.'))
        .sort(([a], [b]) => a.localeCompare(b))
    : []

  const monthlyCycle =
    dashboard?.monthly_begin_ts && dashboard?.monthly_end_ts
      ? `${fmtTime(dashboard.monthly_begin_ts)} – ${fmtTime(dashboard.monthly_end_ts)}`
      : null

  // Prefer dashboard provenance; fall back to metrics/latest (old servers omit both).
  const dataSource = dashboard?.source ?? latest?.source
  const dataStale = dashboard?.stale ?? latest?.stale
  const enrichedFrom = dashboard?.enriched_from ?? latest?.enriched_from
  const dataReason = dashboard?.reason ?? latest?.reason
  const fromControl = dataSource === 'fw-app-init'
  const emptyHint = fromControl ? 'Not available from control' : 'Waiting on catalog'
  const dnsResolvers = dashboard?.dns?.resolvers ?? []

  const meta = (
    <p className="text-xs text-muted-foreground">
      {snap ? fmtTime(snap.ts) : dashboard?.ts ? fmtTime(dashboard.ts) : '—'}
      {persist.enabled ? ` · ${persist.retention_days ?? 90}d` : ' · memory'}
    </p>
  )

  const xfer = dashboard?.transfer_24h
  const blocked = dashboard?.blocked
  const blockedAll = blocked?.blocked != null && blocked.allowed != null ? blocked.blocked + blocked.allowed : null
  const monthly = dashboard?.monthly_wans ?? []
  const monthMax = Math.max(1, ...monthly.map((w) => w.upload + w.download))
  const speed = dashboard?.speedtest ?? []
  const hasSpeedHistory = speed.some((wan) => (wan.points?.length ?? 0) > 0)
  const hasSpeedMeasurements = hasSpeedHistory || speed.some((wan) => wan.down != null || wan.up != null)
  const sourceLabel = dataSource === 'agent' ? 'agent' : fromControl || dataSource === 'fw-app-get' ? 'Firewalla control' : 'current source'
  const unavailable = (what: string) => dataStale
    ? `The last received data from the ${sourceLabel} contains no ${what}.`
    : `No ${what} reported by the ${sourceLabel}.`
  const monthlyEmptyHint = unavailable('monthly WAN usage')
  const speedEmptyHint = unavailable('speedtest results')
  const dns = dashboard?.dns
  const dnsHours = completeHourPoints(dns?.queries ?? [], dashboard?.ts || Math.floor(nowMs / 1000))
  const dnsLookups = dnsHours.length ? dnsHours.reduce((n, q) => n + q.count, 0) : null

  return (
    <div ref={rankContainer} className="min-w-0 space-y-3 [&_[data-slot=card]]:min-w-0">
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between sm:gap-2">
        {meta}
        <div className="grid grid-cols-2 gap-x-4 gap-y-2 sm:flex sm:flex-wrap sm:items-center sm:gap-2">
          <StatusGroup label="Firewalla">
            <StatusChip tone={agentOnline ? 'ok' : 'bad'}>
              {agentOnline ? 'Online' : 'Offline'}
            </StatusChip>
          </StatusGroup>
          {(dataSource === 'agent' || dataSource === 'fw-app-init') ? (
            <StatusGroup label="Source">
              <SourceBadge
                source={dataSource}
                stale={dataStale}
                enrichedFrom={enrichedFrom}
                reason={dataReason}
              />
            </StatusGroup>
          ) : null}
          {cpuPct != null ? (
            <StatusGroup label="CPU">
              <StatusChip tone={cpuTone(cpuPct)}>{cpuPct.toFixed(0)}%</StatusChip><CPUBreakdown cpu={snap?.cpu} source={latest?.source} />
            </StatusGroup>
          ) : null}
          {worstDisk ? (
            <StatusGroup label="Disk">
              <StatusChip tone={cpuTone(worstDisk.capacity * 100)}>
                {worstDisk.mount} {(worstDisk.capacity * 100).toFixed(0)}%
              </StatusChip>
            </StatusGroup>
          ) : null}
          {(snap?.dns_svcs?.length ?? 0) > 0 ? (
            <StatusGroup label="DNS">
              {(snap?.dns_svcs ?? []).map((s) => (
                <StatusChip key={s.name} tone={s.ok ? 'ok' : 'bad'}>
                  {dnsSvcLabel(s.name)} {s.ok ? (s.since ? fmtRelative(s.since, nowMs) : 'up') : 'down'}
                </StatusChip>
              ))}
            </StatusGroup>
          ) : dnsResolvers.length > 0 ? (
            <StatusGroup label="DNS">
              {dnsResolvers.map((r) => (
                <StatusChip key={r.server} tone={r.ok ? 'ok' : 'bad'}>
                  {r.server} {r.ok ? 'ok' : 'down'}
                </StatusChip>
              ))}
            </StatusGroup>
          ) : null}
          {wans.length > 0 ? (
            <StatusGroup label="WAN">
              {wans.map(([iface, w]) => (
                <StatusChip key={iface} tone={w.ready ? 'ok' : 'bad'}>
                  {w.name || iface}
                </StatusChip>
              ))}
            </StatusGroup>
          ) : null}
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard label="Devices" value={dashboard?.devices ?? deviceCount} onClick={onOpenDevices} />
        <StatCard label="Alarms" value={dashboard?.alarm_count} onClick={onOpenAlarms} />
        <StatCard label="Rules" value={dashboard?.rules ?? ruleCount} onClick={onOpenRules} />
      </div>

      <LiveThroughput initial={liveInitial ?? latest} networks={liveNetwork} />

      <div className="grid gap-3 lg:grid-cols-[minmax(0,7fr)_minmax(22rem,5fr)] lg:items-stretch">
        <Card className="min-h-0 gap-3 py-4">
          <CardHeader className="shrink-0 px-5">
            <div className="flex flex-wrap items-end justify-between gap-4">
              <div>
                <CardTitle className="text-sm">Network data transferred</CardTitle>
                <CardDescription>Last 24 hours</CardDescription>
              </div>
              <div className="flex min-w-0 flex-wrap gap-x-6 gap-y-3 text-right" aria-label="Transfer totals for the last 24 hours">
                <div>
                  <p className="font-mono text-2xl tabular-nums" style={{ color: UP }}>
                    {fmtBytes(xfer?.upload)}
                  </p>
                  <p className="text-[11px] text-muted-foreground">Upload</p>
                </div>
                <div>
                  <p className="font-mono text-2xl tabular-nums" style={{ color: DOWN }}>
                    {fmtBytes(xfer?.download)}
                  </p>
                  <p className="text-[11px] text-muted-foreground">Download</p>
                </div>
                <div>
                  <p className="font-mono text-2xl tabular-nums">
                    {fmtBytes(xfer?.upload != null && xfer.download != null ? xfer.upload + xfer.download : null)}
                  </p>
                  <p className="text-[11px] text-muted-foreground">Total</p>
                </div>
              </div>
            </div>
          </CardHeader>
          <CardContent className="flex min-h-0 flex-1 flex-col px-5">
            <TransferChart points={xfer?.points ?? []} />
          </CardContent>
        </Card>

        <div className={cn('grid gap-3', monthly.length ? 'lg:grid-rows-2' : 'lg:grid-rows-[auto_1fr]')}>
          <Card className="gap-2 py-4">
            <CardHeader className="px-5">
              <div className="flex items-center justify-between gap-2"><CardTitle className="text-sm">Monthly data usage</CardTitle>{onOpenUsage ? <Button size="sm" variant="ghost" data-rank-focus="usage" onClick={() => { setRankReturnFocus('usage'); onOpenUsage() }}>Details</Button> : null}</div>
              {monthlyCycle ? (
                <CardDescription>{monthlyCycle}</CardDescription>
              ) : null}
            </CardHeader>
            <CardContent className="space-y-3 px-5">
              {monthly.length === 0 ? (
                <p className="text-sm leading-relaxed text-muted-foreground">{monthlyEmptyHint}</p>
              ) : (
                monthly.map((w) => {
                  const used = w.upload + w.download
                  return (
                    <div key={w.uuid} className="space-y-1">
                      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-sm">
                        <span className="min-w-0 [overflow-wrap:anywhere]">{w.name || 'Unnamed WAN'}</span>
                        <span className="font-mono tabular-nums">
                          {fmtBytes(used)} <span className="text-muted-foreground">Used</span>
                        </span>
                      </div>
                      <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                        <div
                          className="h-full rounded-full bg-chart-2"
                          style={{ width: `${Math.max((used / monthMax) * 100, used > 0 ? 2 : 0)}%` }}
                        />
                      </div>
                    </div>
                  )
                })
              )}
            </CardContent>
          </Card>
          <Card className="gap-2 py-4">
            <CardHeader className="px-5">
              <CardTitle className="text-sm">Blocked flows</CardTitle>
              <CardDescription>Last 24 hours</CardDescription>
            </CardHeader>
            <CardContent className="flex items-center gap-4 px-5">
              {blockedAll != null && blockedAll > 0 && blocked?.blocked != null ? <Donut value={blocked.blocked} total={blockedAll} size={96} /> : <p className="w-24 shrink-0 text-xs text-muted-foreground">{blockedAll === 0 ? 'No flows reported' : 'Flow totals unavailable'}</p>}
              <div className="space-y-1 text-sm">
                <p className="flex items-center gap-2">
                  <span className="size-1.5 rounded-full bg-destructive" />
                  <span className="font-mono tabular-nums">{fmtCount(blocked?.blocked)}</span>
                  <span className="text-muted-foreground">blocked</span>
                </p>
                <p className="flex items-center gap-2">
                  <span className="size-1.5 rounded-full bg-muted-foreground" />
                  <span className="font-mono tabular-nums">{fmtCount(blockedAll)}</span>
                  <span className="text-muted-foreground">all</span>
                </p>
              </div>
            </CardContent>
          </Card>
        </div>
      </div>

      <div className="grid gap-3 lg:grid-cols-2 lg:items-stretch">
        <button
          ref={speedTileRef}
          type="button"
          className={cn(
            'min-w-0 text-left rounded-xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
            !hasSpeedHistory && 'self-start',
            detail === 'speed' && !speedClosing && 'invisible pointer-events-none',
          )}
          onClick={openSpeed}
        >
          <Card className={cn('gap-2 py-4 transition-colors hover:bg-accent/40', hasSpeedHistory && 'h-full')}>
            <CardHeader className="px-5">
              <CardTitle className="text-sm">Speedtest</CardTitle>
            </CardHeader>
            <CardContent className="space-y-5 px-5">
              {!hasSpeedMeasurements ? (
                <div className="space-y-2">
                  <p className="text-sm leading-relaxed text-muted-foreground">{speedEmptyHint}</p>
                  <p className="text-xs font-medium">View availability →</p>
                </div>
              ) : (
                speed.map((w, i) => (
                  <div key={w.uuid}>
                    {i > 0 ? <div className="mb-5 border-t border-border/80" /> : null}
                    <IspRow wan={w} />
                  </div>
                ))
              )}
            </CardContent>
          </Card>
        </button>

        <Card className="flex h-full min-h-0 flex-col gap-2 py-4">
          <CardHeader className="shrink-0 px-5">
            <div className="flex flex-wrap items-end justify-between gap-4">
              <div>
                <CardTitle className="text-sm">DNS</CardTitle>
                <CardDescription>Queries over the last 24 hours</CardDescription>
              </div>
              <div className="flex min-w-0 flex-wrap gap-x-6 gap-y-3 text-right">
                <div>
                  <p
                    className={cn(
                      'font-mono text-2xl tabular-nums',
                      latest?.unbound_hit?.life && 'text-muted-foreground',
                    )}
                  >
                    {latest?.unbound_hit != null
                      ? `${latest.unbound_hit.pct.toFixed(0)}%`
                      : '—'}
                  </p>
                  <p className="max-w-36 text-xs leading-relaxed text-muted-foreground">
                    {latest?.unbound_hit?.life ? 'Lifetime cache hit rate' : 'Cache hit rate'}
                  </p>
                </div>
                <div>
                  <p className="font-mono text-2xl tabular-nums">{fmtCount(dnsLookups)}</p>
                  <p className="text-xs text-muted-foreground">Lookups · last 24 hours</p>
                </div>
              </div>
            </div>
          </CardHeader>
          <CardContent className="flex min-h-0 flex-1 flex-col px-5">
            <DnsChart points={dnsHours} color={DOWN} className="h-full min-h-[140px] w-full" />
            <p className="pt-2 text-xs text-muted-foreground">Reported FireRouter DNS restart counter: {Number.isSafeInteger(snap?.dns_restarts_observed) && (snap?.dns_restarts_observed ?? -1) >= 0 ? fmtCount(snap?.dns_restarts_observed) : 'Unknown'}. The counter period and reset history are unknown.</p>
          </CardContent>
        </Card>
      </div>

      {detail === 'speed' ? (
        <SpeedtestDetail
          wans={speed}
          dashboard={dashboard}
          from={heroFrom}
          onCloseBegin={beginCloseSpeed}
          onClose={closeSpeed}
          onDashboard={onDashboard}
          emptyHint={speedEmptyHint}
          onReturnFocus={() => speedTileRef.current?.focus()}
        />
      ) : null}

      <Card className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-sm">Top regions by data transfer</CardTitle>
          <CardDescription>Last 24 hours</CardDescription>
        </CardHeader>
        <CardContent className="px-4">
          {!dashboard?.top_regions?.length ? (
            <p className="py-6 text-sm text-muted-foreground">{emptyHint}</p>
          ) : (
            <div className="grid gap-4 lg:grid-cols-2 lg:items-center">
              <div className="flex justify-center">
                <div className="w-full max-w-md">
                  <RegionMap
                    regions={dashboard.top_regions}
                    onSelectRegion={onSelectRegion ? (cc, label) => { setRankReturnFocus(`region:${cc}`); onSelectRegion(cc, label) } : undefined}
                  />
                </div>
              </div>
              <Table className="table-fixed">
                <TableHeader>
                  <TableRow>
                    <TableHead className="h-8">Region</TableHead>
                    <TableHead className="h-8 w-[4.5rem] text-right text-xs sm:w-24 sm:text-sm">Upload</TableHead>
                    <TableHead className="h-8 w-[4.5rem] text-right text-xs sm:w-24 sm:text-sm">Download</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {dashboard.top_regions.map((r) => {
                    const cc = (r.country || r.id || '').toUpperCase()
                    const clickable = !!cc && !!onSelectRegion
                    return (
                      <TableRow
                        key={r.id || r.name}
                        className={clickable ? 'cursor-pointer hover:bg-accent/40' : undefined}
                        onClick={
                          clickable ? () => { setRankReturnFocus(`region:${cc}`); onSelectRegion?.(cc, r.name) } : undefined
                        }
                      >
                        <TableCell className="whitespace-normal py-2 font-medium [overflow-wrap:anywhere]">
                          <span className="flex min-w-0 items-center gap-2 [&>svg]:shrink-0">
                            <Flag cc={r.country || r.id} />
                            {clickable ? <button type="button" data-rank-focus={`region:${cc}`} className="min-w-0 text-left [overflow-wrap:anywhere] hover:underline focus-visible:outline-2 focus-visible:outline-ring" onClick={(event) => { event.stopPropagation(); setRankReturnFocus(`region:${cc}`); onSelectRegion?.(cc, r.name) }}>{r.name}</button> : r.name}
                          </span>
                        </TableCell>
                        <TableCell className="py-2 text-right font-mono text-[10px] tabular-nums sm:text-sm text-chart-5">
                          {fmtBytes(r.upload)}
                        </TableCell>
                        <TableCell className="py-2 text-right font-mono text-[10px] tabular-nums sm:text-sm text-chart-2">
                          {fmtBytes(r.download)}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>

      <div className="grid gap-3 lg:grid-cols-2">
        <RankTable
          title="Top devices by upload"
          rows={dashboard?.top_upload}
          kind="device"
          metric="upload"
          emptyHint={emptyHint}
          onSelectDevice={onSelectDevice}
          rememberFocus={setRankReturnFocus}
        />
        <RankTable
          title="Top devices by download"
          rows={dashboard?.top_download}
          kind="device"
          metric="download"
          emptyHint={emptyHint}
          onSelectDevice={onSelectDevice}
          rememberFocus={setRankReturnFocus}
        />
        <RankTable
          title="Top destinations by upload"
          rows={dashboard?.top_dest_upload}
          kind="dest"
          metric="upload"
          emptyHint={emptyHint}
        />
        <RankTable
          title="Top destinations by download"
          rows={dashboard?.top_dest_download}
          kind="dest"
          metric="download"
          emptyHint={emptyHint}
        />
      </div>
    </div>
  )
}

function IspRow({ wan }: { wan: SpeedtestWAN }) {
  const hasHistory = (wan.points?.length ?? 0) > 0
  const plan = fmtPlan(wan.plan_down, wan.plan_up)
  const trend = speedTrend(wan.points ?? [])
  const server = [wan.server, wan.location].filter(Boolean).join(' · ')
  const hint = [wan.active ? 'active' : 'standby', plan || null, server || null].filter(Boolean).join(' · ')
  return (
    <div className={cn('grid items-center gap-3', hasHistory && 'grid-cols-[8.5rem_minmax(0,1fr)]')}>
      <div className="min-w-0 space-y-0.5">
        <p className="font-mono text-xl tabular-nums tracking-tight" style={{ color: DOWN }}>
          {fmtMbps(wan.down)}{' '}
          <span className="font-sans text-[11px] text-muted-foreground">down</span>
        </p>
        <p className="font-mono text-xl tabular-nums tracking-tight" style={{ color: UP }}>
          {fmtMbps(wan.up)}{' '}
          <span className="font-sans text-[11px] text-muted-foreground">up</span>
        </p>
        <p className="text-sm">
          {wan.name}{' '}
          <span className="text-muted-foreground">{trend === 1 ? '↗' : trend === -1 ? '↘' : '→'}</span>
        </p>
        <p className="text-[11px] text-muted-foreground">{hint}</p>
      </div>
      {hasHistory ? <SpeedSpark
        points={wan.points ?? []}
        planDown={wan.plan_down}
        planUp={wan.plan_up}
        className="h-[120px] w-full"
      /> : <p className="text-xs text-muted-foreground">No speedtest history reported.</p>}
    </div>
  )
}

type HeroRect = { left: number; top: number; width: number; height: number }

const HERO_OPEN_MS = 280
const HERO_CLOSE_MS = 160
/** Snappy decelerate — less floaty than springy ease-out. */
const HERO_EASE = 'cubic-bezier(0.2, 0, 0, 1)'

function prefersReducedMotion() {
  return typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

function SpeedtestDetail({
  wans,
  dashboard,
  from,
  onCloseBegin,
  onClose,
  onDashboard,
  emptyHint,
  onReturnFocus,
}: {
  wans: SpeedtestWAN[]
  dashboard: Dashboard | null
  from: HeroRect | null
  onCloseBegin: () => void
  onClose: () => void
  onDashboard?: (dash: Dashboard) => void
  emptyHint: string
  onReturnFocus: () => void
}) {
  const backdropRef = useRef<HTMLDivElement>(null)
  const panelRef = useRef<HTMLDivElement>(null)
  const closingRef = useRef(false)
  const rows = wans
    .flatMap((w) => (w.points ?? []).map((p) => ({ ...p, name: w.name })))
    .sort((a, b) => b.ts - a.ts)
  const hasCurrentMeasurements = wans.some((w) => w.down != null || w.up != null)

  const [canRun, setCanRun] = useState(false)
  const [availabilityLoading, setAvailabilityLoading] = useState(true)
  const [availabilityHint, setAvailabilityHint] = useState('Checking Firewalla control availability…')
  const [picking, setPicking] = useState(false)
  const [phase, setPhase] = useState<'idle' | 'running'>('idle')
  const [runError, setRunError] = useState<string | null>(null)
  const [toast, setToast] = useState<string | null>(null)
  const [pickWan, setPickWan] = useState<string | null>(null)
  const [serverId, setServerId] = useState('auto')
  const [servers, setServers] = useState<{ id: string; name: string; sponsor: string; distance?: number }[]>([])
  const [serversErr, setServersErr] = useState<string | null>(null)
  const [serversLoading, setServersLoading] = useState(false)

  useEffect(() => {
    let cancelled = false
    void (async () => {
      try {
        const [stR, modR] = await Promise.all([api('/v1/fw-app/status'), api('/v1/modules')])
        if (cancelled) return
        let lanOk = false
        if (stR.ok) {
          const st = (await stR.json()) as { state?: string; paired?: boolean }
          lanOk = st.state === 'lan-ok'
        }
        let enabled = false
        if (modR.ok) {
          const body = (await modR.json()) as { modules?: { id: string; enabled?: boolean }[] }
          enabled = !!body.modules?.find((m) => m.id === 'fw-app')?.enabled
        }
        const ok = enabled && lanOk && wans.length > 0
        setCanRun(ok)
        setAvailabilityHint(!stR.ok || !modR.ok
          ? 'Control availability could not be checked. Running a test requires enabled Firewalla control, a LAN connection, and a reported WAN.'
          : !enabled
            ? 'To run a test, enable Firewalla control in Settings and connect it on the LAN.'
            : !lanOk
              ? 'To run a test, Firewalla control must be connected on the LAN.'
              : wans.length === 0
                ? 'Firewalla control is connected, but no WAN information has been reported. A reported WAN is required to run a test.'
                : 'Firewalla control is connected. Run starts a speed test on the selected WAN.')
        setAvailabilityLoading(false)
        if (ok) {
          try {
            await api('/v1/fw-app/speedtest/sync', { method: 'POST' })
            const dashR = await api('/v1/dashboard')
            if (!cancelled && dashR.ok) {
              onDashboard?.((await dashR.json()) as Dashboard)
            }
          } catch {
            /* keep current dashboard */
          }
        }
      } catch {
        if (!cancelled) {
          setCanRun(false)
          setAvailabilityLoading(false)
          setAvailabilityHint('Control availability could not be checked. Running a test requires enabled Firewalla control, a LAN connection, and a reported WAN.')
        }
      }
    })()
    return () => {
      cancelled = true
    }
  }, [wans.length, onDashboard])

  const loadServers = async () => {
    setServersErr(null)
    setServersLoading(true)
    try {
      const r = await api('/v1/fw-app/speedtest/servers?limit=20')
      const body = (await r.json()) as {
        error?: string
        servers?: { id: string; name: string; sponsor: string; distance?: number }[]
      }
      if (!r.ok) throw new Error(body.error || `servers ${r.status}`)
      setServers(body.servers ?? [])
    } catch (e) {
      setServers([])
      setServersErr(e instanceof Error ? e.message : 'servers failed')
    } finally {
      setServersLoading(false)
    }
  }

  const dismissToast = useCallback(() => setToast(null), [])

  const applyOptimistic = (
    wanUUID: string,
    result: {
      down?: number
      up?: number
      ping?: number
      ts?: number
      server_id?: string
      server?: string
      location?: string
    },
  ) => {
    if (!onDashboard) return
    const rawTs = result.ts || Math.floor(Date.now() / 1000)
    const ts = rawTs > 1e12 ? Math.floor(rawTs / 1000) : rawTs
    const down = result.down ?? 0
    const up = result.up ?? 0
    const ping = result.ping
    const point = {
      ts,
      down,
      up,
      ...(ping ? { ping } : {}),
      ...(result.server_id ? { server_id: result.server_id } : {}),
      ...(result.server ? { server: result.server } : {}),
      ...(result.location ? { location: result.location } : {}),
    }
    const base = dashboard?.speedtest?.length ? dashboard.speedtest : wans
    let hit = false
    const speedtest = base.map((w) => {
      if (w.uuid !== wanUUID) return w
      hit = true
      const pts = [...(w.points ?? [])]
      if (!pts.some((p) => p.ts === ts)) pts.push(point)
      return {
        ...w,
        down,
        up,
        ping,
        server_id: result.server_id ?? w.server_id,
        server: result.server ?? w.server,
        location: result.location ?? w.location,
        points: pts,
      }
    })
    if (!hit) {
      speedtest.push({
        uuid: wanUUID,
        name: wanUUID,
        down,
        up,
        ping,
        server_id: result.server_id,
        server: result.server,
        location: result.location,
        points: [point],
      })
    }
    onDashboard({ ...(dashboard ?? ({} as Dashboard)), speedtest })
  }

  const startRun = async (wanUUID: string, sid: string) => {
    setPicking(false)
    setRunError(null)
    setPhase('running')
    const picked = sid ? servers.find((s) => s.id === sid) : undefined
    try {
      const r = await api('/v1/fw-app/speedtest', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          wan_uuid: wanUUID,
          ...(sid ? { server_id: sid } : {}),
        }),
      })
      const body = (await r.json()) as {
        error?: string
        job?: { id?: string; state?: string }
      }
      if (!r.ok) throw new Error(body.error || `speedtest ${r.status}`)
      const jobId = body.job?.id
      if (!jobId) throw new Error('no job id')

      const deadline = Date.now() + 180_000
      let result:
        | {
            down?: number
            up?: number
            ping?: number
            ts?: number
            server_id?: string
            server?: string
            location?: string
          }
        | undefined
      while (Date.now() < deadline) {
        await new Promise((res) => setTimeout(res, 1500))
        const jr = await api(`/v1/fw-app/speedtest/${jobId}`)
        if (!jr.ok) throw new Error(`job ${jr.status}`)
        const jb = (await jr.json()) as {
          job?: {
            state?: string
            error?: string
            result?: {
              down?: number
              up?: number
              ping?: number
              ts?: number
              server_id?: string
              server?: string
              location?: string
            }
          }
        }
        const st = jb.job?.state
        if (st === 'error') throw new Error(jb.job?.error || 'speedtest failed')
        if (st === 'done') {
          result = jb.job?.result
          break
        }
      }
      if (!result) throw new Error('speedtest timed out')
      if (!result.server_id && sid) result.server_id = sid
      if (!result.server && picked) result.server = picked.sponsor
      if (!result.location && picked) result.location = picked.name
      const down = result.down ?? 0
      const up = result.up ?? 0
      const ping = result.ping
      const bits = [`↓ ${fmtMbps(down)}`, `↑ ${fmtMbps(up)}`]
      if (ping) bits.push(`${Math.round(ping)} ms`)
      const serverLabel = [result.server, result.location].filter(Boolean).join(' · ')
      if (serverLabel) bits.push(serverLabel)
      applyOptimistic(wanUUID, result)
      setToast(bits.join(' · '))
      setPhase('idle')
      void (async () => {
        try {
          const dashR = await api('/v1/dashboard')
          if (!dashR.ok) return
          const dash = (await dashR.json()) as Dashboard
          const rawTs = result.ts || Math.floor(Date.now() / 1000)
          const ts = rawTs > 1e12 ? Math.floor(rawTs / 1000) : rawTs
          const w = dash.speedtest?.find((x) => x.uuid === wanUUID)
          const has = (w?.points ?? []).some((p) => p.ts === ts || p.ts >= ts - 2)
          if (has) onDashboard?.(dash)
        } catch {
          /* keep optimistic */
        }
      })()
    } catch (e) {
      setRunError(e instanceof Error ? e.message : 'speedtest failed')
      setPhase('idle')
    }
  }

  const onRunClick = () => {
    const preferred = wans.find((w) => w.active)?.uuid ?? wans[0]?.uuid ?? null
    setPickWan(preferred)
    setServerId('auto')
    setPicking(true)
    void loadServers()
  }

  const onConfirmRun = () => {
    const wan = pickWan ?? wans.find((w) => w.active)?.uuid ?? wans[0]?.uuid
    if (!wan) {
      setRunError('Pick ISP')
      return
    }
    void startRun(wan, serverId === 'auto' ? '' : serverId)
  }

  useLayoutEffect(() => {
    const backdrop = backdropRef.current
    const panel = panelRef.current
    if (!backdrop || !panel) return

    if (prefersReducedMotion() || !from || from.width < 8 || from.height < 8) {
      backdrop.style.opacity = '1'
      return
    }

    const to = panel.getBoundingClientRect()
    const sx = from.width / Math.max(to.width, 1)
    const sy = from.height / Math.max(to.height, 1)
    const dx = from.left - to.left
    const dy = from.top - to.top
    panel.style.transformOrigin = 'top left'
    backdrop.style.opacity = '0'

    const bg = backdrop.animate([{ opacity: 0 }, { opacity: 1 }], {
      duration: HERO_OPEN_MS,
      easing: HERO_EASE,
      fill: 'forwards',
    })
    panel.animate(
      [
        { transform: `translate(${dx}px, ${dy}px) scale(${sx}, ${sy})` },
        { transform: 'none' },
      ],
      { duration: HERO_OPEN_MS, easing: HERO_EASE, fill: 'forwards' },
    )
    void bg.finished.then(() => {
      backdrop.style.opacity = '1'
      bg.cancel()
    })
  }, [from])

  const requestClose = () => {
    if (closingRef.current || phase === 'running') return
    closingRef.current = true
    onCloseBegin()
    const backdrop = backdropRef.current
    const panel = panelRef.current
    if (!backdrop || !panel || prefersReducedMotion()) {
      onClose()
      return
    }
    const bg = backdrop.animate([{ opacity: Number(backdrop.style.opacity) || 1 }, { opacity: 0 }], {
      duration: HERO_CLOSE_MS,
      easing: HERO_EASE,
      fill: 'forwards',
    })
    const anim = panel.animate(
      [
        { opacity: 1, transform: 'scale(1)' },
        { opacity: 0, transform: 'scale(0.98)' },
      ],
      { duration: HERO_CLOSE_MS, easing: HERO_EASE, fill: 'forwards' },
    )
    void Promise.all([anim.finished, bg.finished]).then(
      () => onClose(),
      () => onClose(),
    )
  }

  const busy = phase === 'running'

  return (
    <Dialog.Root open onOpenChange={(open) => { if (!open) requestClose() }}>
    <Dialog.Portal>
    <Dialog.Overlay
      ref={backdropRef}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    >
      <Dialog.Content
        ref={panelRef}
        aria-describedby={undefined}
        className={cn('flex max-h-[90dvh] w-full flex-col overflow-hidden rounded-lg border bg-popover shadow-md outline-none will-change-transform', rows.length ? 'max-w-5xl' : 'max-w-lg')}
        onCloseAutoFocus={(event) => { event.preventDefault(); onReturnFocus() }}
        onEscapeKeyDown={(event) => { event.preventDefault(); requestClose() }}
        onPointerDownOutside={(event) => { event.preventDefault(); requestClose() }}
      >
        <div className="flex shrink-0 items-center justify-between gap-3 border-b px-6 py-4">
          <Dialog.Title className="text-base font-medium">Speedtest</Dialog.Title>
          {canRun ? (
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={onRunClick}
            >
              {phase === 'running' ? 'Running…' : 'Run'}
            </Button>
          ) : null}
        </div>
        {busy ? (
          <div className="h-1 w-full overflow-hidden bg-muted">
            <div className="h-full w-1/3 animate-[speedIndeterminate_1.2s_ease-in-out_infinite] bg-foreground/70" />
          </div>
        ) : null}
        {picking ? (
          <div className="shrink-0 space-y-3 border-b px-6 py-4">
            {wans.length > 1 ? (
              <div className="space-y-2">
                <p className="text-sm text-muted-foreground">ISP</p>
                <div className="flex flex-wrap gap-2">
                  {wans.map((w) => (
                    <Button
                      key={w.uuid}
                      type="button"
                      size="sm"
                      variant={pickWan === w.uuid ? 'default' : 'outline'}
                      disabled={busy}
                      onClick={() => setPickWan(w.uuid)}
                    >
                      {w.name}
                    </Button>
                  ))}
                </div>
              </div>
            ) : null}
            <div className="space-y-2">
              <p className="text-sm text-muted-foreground">Server</p>
              {serversLoading ? <div role="status" aria-busy="true"><span className="sr-only">Loading servers…</span><Skeleton className="h-8 w-full max-w-md" /></div> : <Select
                value={serverId || 'auto'}
                onValueChange={setServerId}
                disabled={busy}
              >
                <SelectTrigger className="w-full max-w-md">
                  <SelectValue placeholder="Auto" />
                </SelectTrigger>
                <SelectContent position="popper" className="z-[70]">
                  <SelectItem value="auto">Auto</SelectItem>
                  {servers.map((s) => (
                    <SelectItem key={s.id} value={s.id}>
                      {s.sponsor}
                      {s.name ? ` · ${s.name}` : ''}
                      {s.distance != null ? ` · ${Math.round(s.distance)} km` : ''}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>}
              {serversErr ? <p className="text-sm text-destructive">{serversErr}</p> : null}
            </div>
            <div className="flex flex-wrap gap-2">
              <Button type="button" size="sm" disabled={busy} onClick={onConfirmRun}>
                Start
              </Button>
              <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setPicking(false)}>
                Cancel
              </Button>
            </div>
          </div>
        ) : null}
        {runError ? <p className="px-6 pt-3 text-sm text-destructive">{runError}</p> : null}
        <div className="min-h-0 flex-1 space-y-6 overflow-y-auto px-6 py-5">
          {rows.length === 0 ? (
            <div className="space-y-2">
              <p className="text-sm font-medium">{hasCurrentMeasurements ? 'No speedtest history available' : 'No speedtest measurements yet'}</p>
              <p className="text-sm leading-relaxed text-muted-foreground">{hasCurrentMeasurements ? 'Current WAN summaries are available, but no timestamped measurements were reported.' : emptyHint}</p>
            </div>
          ) : null}
          {availabilityLoading ? <div role="status" aria-busy="true" className="space-y-2"><span className="sr-only">Checking availability…</span><Skeleton className="h-3 w-3/4" /><Skeleton className="h-3 w-1/2" /></div> : <p role="status" className="text-sm leading-relaxed text-muted-foreground">{availabilityHint}</p>}
          {wans.map((w) => {
            const trend = speedTrend(w.points ?? [])
            return (
              <div key={w.uuid} className="space-y-2">
                <div className="flex items-baseline justify-between gap-2 text-sm">
                  <span>
                    {w.name}{' '}
                    <span className="text-muted-foreground">
                      {trend === 1 ? '↗' : trend === -1 ? '↘' : '→'}
                    </span>
                    {fmtPlan(w.plan_down, w.plan_up) ? (
                      <span className="text-muted-foreground"> · {fmtPlan(w.plan_down, w.plan_up)}</span>
                    ) : null}
                    {[w.server, w.location].filter(Boolean).length ? (
                      <span className="text-muted-foreground">
                        {' '}
                        · {[w.server, w.location].filter(Boolean).join(' · ')}
                      </span>
                    ) : null}
                  </span>
                  <span className="font-mono tabular-nums text-muted-foreground">
                    {w.ping ? `${Math.round(w.ping)} ms` : ''}
                  </span>
                </div>
                {(w.points?.length ?? 0) > 0 ? <SpeedSpark
                  points={w.points ?? []}
                  planDown={w.plan_down}
                  planUp={w.plan_up}
                  className="h-[220px] w-full"
                /> : w.down != null || w.up != null ? (
                  <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
                    <p>Download <span className="font-mono tabular-nums">{fmtMbps(w.down)}</span></p>
                    <p>Upload <span className="font-mono tabular-nums">{fmtMbps(w.up)}</span></p>
                  </div>
                ) : <p className="text-sm text-muted-foreground">No measurements reported for this WAN.</p>}
              </div>
            )
          })}
          {rows.length ? (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>When</TableHead>
                  <TableHead>WAN</TableHead>
                  <TableHead>Server</TableHead>
                  <TableHead className="text-right">Down</TableHead>
                  <TableHead className="text-right">Up</TableHead>
                  <TableHead className="text-right">Ping</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((r) => (
                  <TableRow key={`${r.name}-${r.ts}`}>
                    <TableCell className="text-muted-foreground">{fmtTime(r.ts)}</TableCell>
                    <TableCell>{r.name}</TableCell>
                    <TableCell className="text-muted-foreground">
                      {[r.server, r.location].filter(Boolean).join(' · ') || '—'}
                    </TableCell>
                    <TableCell className="text-right font-mono tabular-nums" style={{ color: DOWN }}>
                      {fmtMbps(r.down)}
                    </TableCell>
                    <TableCell className="text-right font-mono tabular-nums" style={{ color: UP }}>
                      {fmtMbps(r.up)}
                    </TableCell>
                    <TableCell className="text-right font-mono tabular-nums text-muted-foreground">
                      {r.ping ? `${Math.round(r.ping)} ms` : '—'}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          ) : null}
        </div>
        <div className="flex shrink-0 justify-end border-t px-6 py-3">
          <button
            type="button"
            className="text-sm font-medium disabled:opacity-50"
            disabled={phase === 'running'}
            onClick={requestClose}
          >
            Close
          </button>
        </div>
      </Dialog.Content>
    </Dialog.Overlay>
      {toast
        ? createPortal(<Toast message={toast} onDismiss={dismissToast} />, document.body)
        : null}
      <style>{`
@keyframes speedIndeterminate {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(400%); }
}
`}</style>
    </Dialog.Portal>
    </Dialog.Root>
  )
}

function StatCard({
  label,
  value,
  onClick,
}: {
  label: string
  value: number | undefined
  onClick?: () => void
}) {
  const inner = (
    <Card className={cn('h-full gap-1 px-5 py-4', onClick && 'transition-colors hover:bg-accent/40')}>
      <p className="text-sm text-muted-foreground">{label}</p>
      <p className="font-mono text-3xl tabular-nums tracking-tight">{fmtCount(value)}</p>
    </Card>
  )
  if (!onClick) return inner
  return (
    <button type="button" className="text-left" onClick={onClick}>
      {inner}
    </button>
  )
}

function RankTable({
  title,
  rows,
  kind,
  metric,
  emptyHint = 'Waiting on catalog',
  onSelectDevice,
  rememberFocus,
}: {
  title: string
  rows?: RankedFlow[]
  kind: 'device' | 'dest'
  metric: 'upload' | 'download'
  emptyHint?: string
  onSelectDevice?: (mac: string, label: string) => void
  rememberFocus?: (key: string) => void
}) {
  const singleMetric = kind === 'dest'
  const metricLabel = metric === 'upload' ? 'Upload' : 'Download'
  return (
    <Card className="@container min-w-0 gap-0 py-0">
      <CardHeader className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 space-y-0 border-b px-4 py-3">
        <CardTitle className="text-sm">{title}</CardTitle>
        <CardDescription>Last 24 hours</CardDescription>
      </CardHeader>
      <CardContent className="px-0">
        {!rows?.length ? (
          <p className="px-6 py-6 text-sm text-muted-foreground">{emptyHint}</p>
        ) : (
          <>
            <div className="divide-y @min-[28rem]:hidden">
              {rows.map((r) => {
                const clickable = kind === 'device' && !!r.id && !!onSelectDevice
                const contents = <>
                  <span className="flex min-w-0 items-start gap-2">
                    {kind === 'dest' ? <Flag cc={r.country} /> : <DeviceIcon type={r.type} className="mt-0.5 size-4 shrink-0" />}
                    <span className="min-w-0 [overflow-wrap:anywhere]">
                      <span className={kind === 'dest' ? 'font-mono' : 'font-medium'}>{r.name}</span>
                      {kind === 'dest' && r.region ? <span className="mt-0.5 block text-xs text-muted-foreground">{r.region}</span> : null}
                    </span>
                  </span>
                  <span className="shrink-0 space-y-1 text-right font-mono text-xs tabular-nums">
                    <span className="block font-semibold"><span aria-hidden>{metric === 'upload' ? '↑' : '↓'} </span><span className="sr-only">{metricLabel} </span>{fmtBytes(metric === 'upload' ? r.upload : r.download)}</span>
                    {!singleMetric ? <span className="block text-muted-foreground"><span aria-hidden>{metric === 'upload' ? '↓' : '↑'} </span><span className="sr-only">{metric === 'upload' ? 'Download' : 'Upload'} </span>{fmtBytes(metric === 'upload' ? r.download : r.upload)}</span> : null}
                  </span>
                </>
                const rowClass = 'flex w-full min-w-0 items-center justify-between gap-3 px-4 py-3 text-left text-sm'
                const focusKey = `${metric}:${r.id?.toUpperCase()}`
                return clickable ? <button key={r.id || r.name} type="button" data-rank-focus={focusKey} className={`${rowClass} hover:bg-accent/40 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring`} onClick={() => { rememberFocus?.(focusKey); onSelectDevice?.(r.id!.toUpperCase(), r.name) }}>{contents}</button> : <div key={r.id || r.name} className={rowClass}>{contents}</div>
              })}
            </div>
            <div className="hidden @min-[28rem]:block">
          <Table className="table-fixed">
            <TableHeader>
              <TableRow>
                <TableHead>{kind === 'dest' ? 'Destination' : 'Device'}</TableHead>
                {kind === 'dest' ? <TableHead className="w-24">Region</TableHead> : null}
                {singleMetric ? (
                  <TableHead className="w-24 text-right">{metricLabel}</TableHead>
                ) : (
                  <>
                    <TableHead className="w-24 text-right">Upload</TableHead>
                    <TableHead className="w-24 text-right">Download</TableHead>
                  </>
                )}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => {
                const clickable = kind === 'device' && !!r.id && !!onSelectDevice
                return (
                  <TableRow
                    key={r.id || r.name}
                    className={clickable ? 'cursor-pointer hover:bg-accent/40' : undefined}
                    onClick={
                      clickable
                        ? () => { rememberFocus?.(`${metric}:${r.id!.toUpperCase()}`); onSelectDevice?.(r.id!.toUpperCase(), r.name) }
                        : undefined
                    }
                  >
                    <TableCell className={cn('whitespace-normal [overflow-wrap:anywhere]', kind === 'dest' ? 'font-mono' : 'font-medium')}>
                      <span className="flex min-w-0 items-center gap-2 [&>svg]:shrink-0">
                        {kind === 'dest' ? (
                          <Flag cc={r.country} />
                        ) : (
                          <DeviceIcon type={r.type} className="size-4" />
                        )}
                        {clickable ? <button type="button" data-rank-focus={`${metric}:${r.id!.toUpperCase()}`} className="min-w-0 text-left [overflow-wrap:anywhere] hover:underline focus-visible:outline-2 focus-visible:outline-ring" onClick={(event) => { event.stopPropagation(); rememberFocus?.(`${metric}:${r.id!.toUpperCase()}`); onSelectDevice?.(r.id!.toUpperCase(), r.name) }}>{r.name}</button> : r.name}
                      </span>
                    </TableCell>
                    {kind === 'dest' ? (
                      <TableCell className="whitespace-normal [overflow-wrap:anywhere] text-muted-foreground">{r.region || '—'}</TableCell>
                    ) : null}
                    {singleMetric ? (
                      <TableCell className="text-right font-mono tabular-nums">
                        {fmtBytes(metric === 'upload' ? r.upload : r.download)}
                      </TableCell>
                    ) : (
                      <>
                        <TableCell className="text-right font-mono tabular-nums">
                          {fmtBytes(r.upload)}
                        </TableCell>
                        <TableCell className="text-right font-mono tabular-nums">
                          {fmtBytes(r.download)}
                        </TableCell>
                      </>
                    )}
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
            </div>
          </>
        )}
      </CardContent>
    </Card>
  )
}

function StatusGroup({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className={cn(
      'flex min-w-0 items-center justify-between gap-2 border-b border-border/60 py-1.5 sm:justify-start sm:gap-1.5 sm:rounded-md sm:border sm:border-border/80 sm:bg-card/40 sm:px-2 sm:py-1',
      label === 'DNS' && 'col-span-2 order-last sm:order-none',
    )}>
      <span className="shrink-0 text-[10px] font-medium tracking-wide text-muted-foreground uppercase">{label}</span>
      <div className="flex min-w-0 flex-wrap justify-end gap-x-2 gap-y-1 sm:justify-start sm:gap-1 [&_[data-slot=badge]]:max-sm:rounded-none [&_[data-slot=badge]]:max-sm:border-0 [&_[data-slot=badge]]:max-sm:bg-transparent [&_[data-slot=badge]]:max-sm:px-0">{children}</div>
    </div>
  )
}

function StatusChip({ tone, children }: { tone: 'ok' | 'warn' | 'bad'; children: ReactNode }) {
  return (
    <Badge
      variant={tone === 'bad' ? 'destructive' : 'outline'}
      className={cn(
        tone === 'ok' && 'border-emerald-500/40 bg-emerald-500/15 text-emerald-400',
        tone === 'warn' && 'border-amber-500/40 bg-amber-500/15 text-amber-400',
      )}
    >
      {children}
    </Badge>
  )
}

function dnsSvcLabel(name: string): string {
  switch (name) {
    case 'unbound':
      return 'Unbound'
    case 'dnsmasq':
      return 'Dnsmasq'
    case 'firerouter':
      return 'Firerouter'
    default:
      return name
  }
}
