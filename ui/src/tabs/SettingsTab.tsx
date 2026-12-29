import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ContentSkeleton } from '@/components/Skeleton'
import { ArrowLeft, ChevronDown, RefreshCw } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { CopyButton } from '@/components/CopyText'
import {
  anonymizeAgentEvents,
  anonymizeEnrollCmd,
  anonymizeModules,
  anonymizeNameSync,
  createAnon,
} from '@/lib/anonymity'
import { anonymitySalt, isAnonymityOn, setAnonymityOn, subscribeAnonymity } from '@/lib/anonymity-on'
import { api } from '@/lib/api'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'
import type { ModuleInfo, NameSyncRow, NameSyncView } from '@/lib/types'
import { cn } from '@/lib/utils'
import { FeaturesDNSSettingsPage } from '@/tabs/FeaturesDNSSettings'
import { IdentitySettings } from '@/tabs/IdentitySettings'
import { FWAppSettingsPage } from '@/tabs/FWAppSettings'
import { TPLinkSettingsPage } from '@/tabs/TPLinkSettings'

const SECTION_HEADER = 'px-6 pt-6 pb-4'
const SECTION_TITLE = 'text-xl font-normal leading-8 text-muted-foreground'
const TABLE = 'fp-name-review grid w-full gap-x-3 divide-y'
const TABLE_HEAD =
  'sticky top-0 z-10 col-span-full hidden grid-cols-subgrid items-center bg-card px-6 py-2 text-xs text-muted-foreground lg:grid'
const TABLE_ROW = 'col-span-full grid grid-cols-subgrid items-start gap-y-2 px-4 py-3 text-sm lg:items-center lg:px-6 lg:py-2.5'
const ROW_COLS = 'grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_7rem_9rem_4.5rem_8.5rem]'

export function SettingsTab({
  openModule = null,
  timeZone,
  onOpenModule,
  onModulesChange,
}: {
  timeZone?: string
  openModule?: string | null
  onOpenModule?: (id: string | null) => void
  onModulesChange?: (modules: ModuleInfo[]) => void
} = {}) {
  const [mods, setMods] = useState<ModuleInfo[] | null>(null)
  const [agentOnline, setAgentOnline] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [openLocal, setOpenLocal] = useState<string | null>(null)
  const controlled = onOpenModule != null
  const open = controlled ? (openModule ?? null) : openLocal
  const setOpen = (id: string | null) => {
    if (controlled) onOpenModule(id)
    else setOpenLocal(id)
  }
  const [rows, setRows] = useState<NameSyncRow[] | null>(null)
  const [excluded, setExcluded] = useState<NameSyncRow[]>([])
  const [rowsHint, setRowsHint] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [anonOn, setAnonOn] = useState(isAnonymityOn)
  const modsVersionRef = useRef(0)
  const toggleInFlightRef = useRef(0)

  useEffect(() => subscribeAnonymity(() => setAnonOn(isAnonymityOn())), [])
  const anon = useMemo(() => (anonOn ? createAnon(anonymitySalt()) : null), [anonOn])

  function replaceMods(next: ModuleInfo[]) {
    setMods(next)
    onModulesChange?.(next)
  }

  useEffect(() => {
    let cancelled = false
    async function load() {
      if (toggleInFlightRef.current > 0) return
      const version = modsVersionRef.current
      try {
        const [modR, agentR] = await Promise.all([api('/v1/modules'), api('/v1/settings/agent')])
        if (!modR.ok) throw new Error(`modules ${modR.status}`)
        const body = (await modR.json()) as { modules?: ModuleInfo[] }
        if (!cancelled && toggleInFlightRef.current === 0 && modsVersionRef.current === version) {
          replaceMods(body.modules ?? [])
        }
        if (agentR.ok) {
          const agentBody = (await agentR.json()) as { agent?: { online?: boolean } }
          if (!cancelled) setAgentOnline(!!agentBody.agent?.online)
        }
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : 'load failed')
      }
    }
    void load()
    const id = window.setInterval(load, 2000)
    return () => {
      cancelled = true
      window.clearInterval(id)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- poll; publish via replaceMods
  }, [])

  const loadRows = useCallback(async (enabled: boolean, moduleOn: boolean) => {
    if (!enabled) {
      setRows(null)
      setExcluded([])
      setRowsHint(null)
      return
    }
    if (!moduleOn) {
      setRows([])
      setExcluded([])
      setRowsHint('Enable UniFi')
      return
    }
    try {
      const r = await api('/v1/unifi/name-sync')
      if (r.status === 404) {
        const text = (await r.text()).trim()
        setRows([])
        setExcluded([])
        setRowsHint(text.includes('devices') ? 'No devices yet' : 'Enable UniFi')
        return
      }
      if (r.status === 503) {
        setRows([])
        setExcluded([])
        setRowsHint((await r.text()).trim() || 'UniFi down')
        return
      }
      if (!r.ok) throw new Error(`name-sync ${r.status}`)
      const body = (await r.json()) as NameSyncView
      setRows(body.rows ?? [])
      setExcluded(body.excluded ?? [])
      setRowsHint(null)
    } catch (e) {
      setRows([])
      setExcluded([])
      setRowsHint(e instanceof Error ? e.message : 'load failed')
    }
  }, [])

  const unifi = mods?.find((m) => m.id === 'unifi-sync')
  const tplink = mods?.find((m) => m.id === 'tplink-sync')
  const fwApp = mods?.find((m) => m.id === 'fw-app')

  const unifiEnabled = unifi?.enabled
  const nameSyncEnabled = unifi?.name_sync_enabled
  useEffect(() => {
    if (open !== 'unifi-sync' || unifiEnabled == null) return
    void loadRows(!!nameSyncEnabled, unifiEnabled)
  }, [open, unifiEnabled, nameSyncEnabled, loadRows])

  if (!mods && !error) return <ContentSkeleton label="Loading settings" variant="cards" />

  if (open === 'tplink-sync' && tplink) {
    return (
      <TPLinkSettingsPage
        mod={tplink}
        onBack={() => setOpen(null)}
        onToggle={(on) => void toggle(tplink.id, on)}
      />
    )
  }

  if (open === 'fw-app' && fwApp) {
    return (
      <FWAppSettingsPage
        mod={fwApp}
        onBack={() => setOpen(null)}
        onToggle={(on) => void toggle(fwApp.id, on)}
      />
    )
  }

  if (open === 'features-dns' && fwApp?.enabled) {
    return <FeaturesDNSSettingsPage anonymous={!!anon} onBack={() => setOpen(null)} />
  }

  async function toggle(id: string, enabled: boolean) {
    setError(null)
    modsVersionRef.current += 1
    toggleInFlightRef.current += 1
    setMods((prev) => {
      if (!prev) return prev
      const next = prev.map((m) => (m.id === id ? { ...m, enabled } : m))
      onModulesChange?.(next)
      return next
    })
    try {
      const r = await api('/v1/modules', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id, enabled }),
      })
      if (!r.ok) throw new Error(`save ${r.status}`)
      const body = (await r.json()) as { modules?: ModuleInfo[] }
      modsVersionRef.current += 1
      replaceMods(body.modules ?? [])
    } catch (e) {
      modsVersionRef.current += 1
      setMods((prev) => {
        if (!prev) return prev
        const rolled = prev.map((m) => (m.id === id ? { ...m, enabled: !enabled } : m))
        onModulesChange?.(rolled)
        return rolled
      })
      setError(e instanceof Error ? e.message : 'save failed')
    } finally {
      toggleInFlightRef.current = Math.max(0, toggleInFlightRef.current - 1)
    }
  }

  async function setNameSync(patch: Record<string, unknown>) {
    setError(null)
    try {
      const r = await api('/v1/unifi/name-sync', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(patch),
      })
      if (!r.ok) throw new Error(`name-sync ${r.status}`)
      const body = (await r.json()) as { name_sync_enabled?: boolean; name_sync_auto?: boolean }
      setMods(
        (prev) =>
          prev?.map((m) =>
            m.id === 'unifi-sync'
              ? {
                  ...m,
                  name_sync_enabled: !!body.name_sync_enabled,
                  name_sync_auto: !!body.name_sync_auto,
                }
              : m,
          ) ?? prev,
      )
      const mod = (await (await api('/v1/modules')).json()) as { modules?: ModuleInfo[] }
      replaceMods(mod.modules ?? [])
      const u = mod.modules?.find((m) => m.id === 'unifi-sync')
      if (u?.enabled && u.name_sync_enabled) {
        await loadRows(true, true)
      } else if (patch.name_sync_enabled === false) {
        setRows(null)
        setExcluded([])
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'save failed')
      const r = await api('/v1/modules')
      if (r.ok) {
        const body = (await r.json()) as { modules?: ModuleInfo[] }
        replaceMods(body.modules ?? [])
      }
    }
  }

  async function apply(macs?: string[]) {
    if (!unifi?.enabled || !unifi.name_sync_enabled) return
    setBusy(true)
    setError(null)
    try {
      const r = await api('/v1/unifi/name-sync/apply', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(macs ? { macs } : {}),
      })
      if (!r.ok) throw new Error((await r.text()).trim() || `apply ${r.status}`)
      await loadRows(true, true)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'apply failed')
    } finally {
      setBusy(false)
    }
  }

  async function excludeMac(mac: string) {
    setBusy(true)
    setError(null)
    try {
      await setNameSync({ exclude_add: [mac] })
    } finally {
      setBusy(false)
    }
  }

  async function includeMac(mac: string) {
    setBusy(true)
    setError(null)
    try {
      await setNameSync({ exclude_remove: [mac] })
    } finally {
      setBusy(false)
    }
  }

  if (open === 'firewalla') {
    return <FirewallaSettings timeZone={timeZone} onBack={() => setOpen(null)} />
  }

  if (open === 'identity') {
    return <IdentitySettings onBack={() => setOpen(null)} />
  }

  if (open === 'unifi-sync' && unifi) {
    const syncOn = !!unifi.name_sync_enabled
    const canApply = unifi.enabled && syncOn && unifi.status === 'ok' && !busy
    return (
      <div className="space-y-4">
        <div className="flex items-center gap-3">
          <button
            type="button"
            className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
            onClick={() => setOpen(null)}
          >
            <ArrowLeft className="size-4" />
            Back
          </button>
          <h1 className="text-lg font-semibold tracking-tight">{unifi.label}</h1>
        </div>
        {error && <p className="text-sm text-destructive">{anon ? 'Settings request failed' : error}</p>}
        <Card className="gap-0 py-0">
          <CardContent className="divide-y px-0">
            <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-center gap-4 px-6 py-3 text-sm">
              <div className="text-muted-foreground">Enabled</div>
              <div className="flex items-center justify-end">
                <Switch checked={unifi.enabled} onCheckedChange={(on) => void toggle(unifi.id, on)} />
              </div>
            </div>
            <Meta label="Status" value={unifi.enabled ? (unifi.status === 'ok' ? 'Connected' : 'Down') : 'Off'} />
            {unifi.enabled && unifi.status === 'ok' ? <Meta label="Version" value={unifi.detail || '—'} /> : null}
            {unifi.enabled && unifi.status === 'ok' ? (
              <Meta
                label="Site"
                value={(anon ? anonymizeModules(anon, [unifi])[0]?.site : unifi.site) || '—'}
              />
            ) : null}
            {unifi.enabled && unifi.status === 'down' ? <Meta label="Error" value={unifi.detail || '—'} /> : null}
            <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-center gap-4 px-6 py-3 text-sm">
              <div className="text-muted-foreground">Client name sync</div>
              <div className="flex items-center justify-end">
                <Switch
                  checked={syncOn}
                  onCheckedChange={(on) => void setNameSync({ name_sync_enabled: on })}
                />
              </div>
            </div>
            <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-center gap-4 px-6 py-3 text-sm">
              <div className="text-muted-foreground">Auto-fill blanks</div>
              <div className="flex items-center justify-end">
                <Switch
                  checked={!!unifi.name_sync_auto}
                  disabled={!syncOn}
                  onCheckedChange={(on) => void setNameSync({ name_sync_auto: on })}
                />
              </div>
            </div>
          </CardContent>
        </Card>

        {syncOn ? (
          <>
            <Card className="gap-0 py-0">
              <CardHeader className={cn(SECTION_HEADER, 'flex flex-row items-center justify-between gap-3')}>
                <CardTitle className={SECTION_TITLE}>Review names</CardTitle>
                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void loadRows(syncOn, unifi.enabled)}
                  >
                    Refresh
                  </Button>
                  <Button
                    type="button"
                    size="xs"
                    disabled={!canApply || !(rows && rows.length > 0)}
                    onClick={() => void apply()}
                  >
                    Overwrite all
                  </Button>
                </div>
              </CardHeader>
              <CardContent className="max-h-[65vh] overflow-auto px-0 pb-2">
                {rowsHint ? (
                  <p className="px-6 py-4 text-sm text-muted-foreground">{anon ? 'Name review unavailable' : rowsHint}</p>
                ) : rows === null && unifi.enabled && unifi.name_sync_enabled ? (
                  <ContentSkeleton label="Loading name changes" />
                ) : !rows || rows.length === 0 ? (
                  <p className="px-6 py-4 text-sm text-muted-foreground">No name changes</p>
                ) : (
                  <div className={cn(TABLE, ROW_COLS)}>
                    <div className={TABLE_HEAD}>
                      <div>Firewalla</div>
                      <div>UniFi</div>
                      <div>IP</div>
                      <div>MAC</div>
                      <div>Status</div>
                      <div />
                    </div>
                    {rows.map((row) => {
                      const d = anon ? (anonymizeNameSync(anon, [row])[0] ?? row) : row
                      return (
                      <div key={row.mac} className={TABLE_ROW}>
                        <div data-label="Firewalla" className="min-w-0 font-medium">{d.firewalla_name}</div>
                        <div data-label="UniFi" className="min-w-0 text-muted-foreground">{d.unifi_name || '—'}</div>
                        <div data-label="IP" className="min-w-0 text-muted-foreground">{d.ip || '—'}</div>
                        <div data-label="MAC" className="min-w-0 font-mono text-xs text-muted-foreground">{d.mac}</div>
                        <div className={cn('text-xs', row.status === 'conflict' ? '' : 'text-muted-foreground')}>
                          {row.status}
                        </div>
                        <div className="flex justify-end gap-1">
                          <Button
                            type="button"
                            size="xs"
                            variant="ghost"
                            disabled={busy || !unifi.enabled}
                            onClick={() => void excludeMac(row.mac)}
                          >
                            Exclude
                          </Button>
                          <Button
                            type="button"
                            size="xs"
                            variant="outline"
                            disabled={!canApply}
                            onClick={() => void apply([row.mac])}
                          >
                            Apply
                          </Button>
                        </div>
                      </div>
                      )
                    })}
                  </div>
                )}
              </CardContent>
            </Card>

            {excluded.length > 0 ? (
              <Card className="gap-0 py-0 opacity-60">
                <CardHeader className={SECTION_HEADER}>
                  <CardTitle className={SECTION_TITLE}>Excluded</CardTitle>
                </CardHeader>
                <CardContent className="max-h-[65vh] overflow-auto px-0 pb-2">
                  <div className={cn(TABLE, ROW_COLS)}>
                    <div className={TABLE_HEAD}>
                      <div>Firewalla</div>
                      <div>UniFi</div>
                      <div>IP</div>
                      <div>MAC</div>
                      <div>Status</div>
                      <div />
                    </div>
                    {excluded.map((row) => {
                      const d = anon ? (anonymizeNameSync(anon, [row])[0] ?? row) : row
                      return (
                      <div key={row.mac} className={TABLE_ROW}>
                        <div data-label="Firewalla" className="min-w-0">{d.firewalla_name}</div>
                        <div data-label="UniFi" className="min-w-0">{d.unifi_name || '—'}</div>
                        <div data-label="IP" className="min-w-0">{d.ip || '—'}</div>
                        <div data-label="MAC" className="min-w-0 font-mono text-xs">{d.mac}</div>
                        <div className="text-xs">{row.status}</div>
                        <div className="flex justify-end">
                          <Button
                            type="button"
                            size="xs"
                            variant="outline"
                            disabled={busy || !unifi.enabled}
                            onClick={() => void includeMac(row.mac)}
                          >
                            Include
                          </Button>
                        </div>
                      </div>
                      )
                    })}
                  </div>
                </CardContent>
              </Card>
            ) : null}
          </>
        ) : null}
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <h1 className="text-lg font-semibold tracking-tight">Settings</h1>
      {error && <p className="text-sm text-destructive">{anon ? 'Settings request failed' : error}</p>}

      <SettingsSection title="Firewalla">
        <Card className="gap-0 py-0">
          <button type="button" className="flex w-full items-center gap-2 rounded-xl px-6 py-5 text-left text-base font-medium hover:bg-accent/30 focus-visible:outline-2 focus-visible:outline-ring" onClick={() => setOpen('firewalla')}>
            <span className="truncate">Agent</span>
            <span
              className={cn(
                'size-2 shrink-0 rounded-full',
                agentOnline ? 'bg-emerald-500' : 'bg-red-500',
              )}
            />
            <span className="sr-only">{agentOnline ? 'Online' : 'Offline'}</span>
          </button>
        </Card>
        {fwApp ? (
          <ModuleSettingsCard
            mod={fwApp}
            label="Control"
            onOpen={() => setOpen(fwApp.id)}
            onToggle={(on) => void toggle(fwApp.id, on)}
          />
        ) : null}
        {fwApp?.enabled ? (
          <Card className="gap-0 py-0">
            <button type="button" className="flex w-full items-center gap-2 rounded-xl px-6 py-5 text-left text-base font-medium hover:bg-accent/30 focus-visible:outline-2 focus-visible:outline-ring" onClick={() => setOpen('features-dns')}>
              <span className="truncate">Features &amp; DNS</span>
            </button>
          </Card>
        ) : null}
      </SettingsSection>

      <SettingsSection title="Integrations">
        {(mods ?? [])
          .filter((m) => m.id !== 'fw-app')
          .map((m) => (
            <ModuleSettingsCard
              key={m.id}
              mod={m}
              onOpen={
                m.id === 'unifi-sync' || m.id === 'tplink-sync'
                  ? () => setOpen(m.id)
                  : undefined
              }
              onToggle={(on) => void toggle(m.id, on)}
            />
          ))}
        {(mods ?? []).filter((m) => m.id !== 'fw-app').length === 0 ? (
          <p className="text-sm text-muted-foreground sm:col-span-2">No modules</p>
        ) : null}
      </SettingsSection>

      <SettingsSection title="Access">
        <Card className="gap-0 py-0">
          <button type="button" className="flex w-full items-center gap-2 rounded-xl px-6 py-5 text-left text-base font-medium hover:bg-accent/30 focus-visible:outline-2 focus-visible:outline-ring" onClick={() => setOpen('identity')}>
            <span className="truncate">Identity & Access</span>
          </button>
        </Card>
      </SettingsSection>

      <SettingsSection title="General">
        <div className="sm:col-span-2">
          <GeneralSettingsCard />
        </div>
      </SettingsSection>
    </div>
  )
}

function SettingsSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-2">
      <h2 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">{title}</h2>
      <div className="grid gap-3 sm:grid-cols-2">{children}</div>
    </section>
  )
}

function ModuleSettingsCard({
  mod,
  label,
  onOpen,
  onToggle,
}: {
  mod: ModuleInfo
  label?: string
  onOpen?: () => void
  onToggle: (on: boolean) => void
}) {
  const locked = mod.id === 'ha-mqtt'
  const clickable = !!onOpen && !locked
  return (
    <Card className={cn('gap-0 py-0', locked && 'opacity-60')}>
      <div className="flex items-center justify-between gap-3 px-6 py-5">
        <div className="inline-flex min-w-0 flex-1 items-center gap-2 text-base font-medium">
          {clickable ? <button type="button" className="min-w-0 flex-1 rounded text-left hover:underline focus-visible:outline-2 focus-visible:outline-ring" onClick={onOpen}>{label ?? mod.label}</button> : <span className="truncate">{label ?? mod.label}</span>}
          {locked ? (
            <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 text-[10px] font-normal uppercase tracking-wide text-muted-foreground">
              Coming soon
            </span>
          ) : null}
          {!locked && mod.enabled ? (
            <span
              className={cn(
                'size-2 shrink-0 rounded-full',
                mod.status === 'ok'
                  ? 'bg-emerald-500'
                  : mod.status === 'ready'
                    ? 'bg-amber-400'
                    : 'bg-red-500',
              )}
            />
          ) : null}
        </div>
        <Switch
          aria-label={`Enable ${label ?? mod.label}`}
          checked={locked ? false : mod.enabled}
          disabled={locked}
          onClick={(e) => e.stopPropagation()}
          onCheckedChange={(on) => {
            if (locked) return
            onToggle(on)
          }}
        />
      </div>
    </Card>
  )
}

function FirewallaSettings({ onBack, timeZone }: { onBack: () => void; timeZone?: string }) {
  const zone = alarmZone(timeZone)
  const [initialLoading, setInitialLoading] = useState(true)
  const [anonOn, setAnonOn] = useState(isAnonymityOn)
  useEffect(() => subscribeAnonymity(() => setAnonOn(isAnonymityOn())), [])
  const anon = anonOn ? createAnon(anonymitySalt()) : null
  const [publicURL, setPublicURL] = useState(() => window.location.origin)
  const [cmd, setCmd] = useState('')
  const [status, setStatus] = useState<{ kind: 'success' | 'error'; text: string } | null>(null)
  const [agent, setAgent] = useState<{
    online?: boolean
    host?: string
    version?: string
    last_seen?: number
  }>({})
  const [pkgMissing, setPkgMissing] = useState(false)
  const [pkgVer, setPkgVer] = useState('')
  const [boxVer, setBoxVer] = useState('')
  const [updateAvailable, setUpdateAvailable] = useState(false)
  const [busy, setBusy] = useState(false)
  const [catalogBusy, setCatalogBusy] = useState(false)
  const [logOpen, setLogOpen] = useState(false)
  const [events, setEvents] = useState<AgentEventRow[]>([])
  const [pageCursor, setPageCursor] = useState(0)
  const [beforeStack, setBeforeStack] = useState<number[]>([])
  const [logBusy, setLogBusy] = useState(false)
  const [logError, setLogError] = useState(false)

  const refresh = useCallback(async () => {
    const [agentR, boxR] = await Promise.all([api('/v1/settings/agent'), api('/v1/box')])
    if (agentR.ok) {
      const body = (await agentR.json()) as {
        public_base_url?: string
        package_missing?: boolean
        package_version?: string
        update_available?: boolean
        agent?: { online?: boolean; host?: string; version?: string; last_seen?: number }
      }
      if (body.public_base_url) setPublicURL(body.public_base_url)
      setPkgMissing(!!body.package_missing)
      setPkgVer(body.package_version ?? '')
      setUpdateAvailable(!!body.update_available)
      setAgent(body.agent ?? {})
    }
    if (boxR.ok) {
      const body = (await boxR.json()) as { box?: { version?: string } }
      setBoxVer(body.box?.version?.trim() || '')
    } else {
      setBoxVer('')
    }
  }, [])

  useEffect(() => {
    void refresh().catch(() => {}).finally(() => setInitialLoading(false))
    const id = window.setInterval(() => void refresh(), 3000)
    return () => window.clearInterval(id)
  }, [refresh])

  async function loadEvents(beforeId = 0) {
    setLogBusy(true)
    setLogError(false)
    try {
      const q = new URLSearchParams({ limit: '25' })
      if (beforeId > 0) q.set('before_id', String(beforeId))
      const r = await api(`/v1/agent/events?${q}`)
      if (!r.ok) throw new Error('Events unavailable')
      const body = (await r.json()) as { events?: AgentEventRow[] }
      setEvents(body.events ?? [])
      setPageCursor(beforeId)
    } catch {
      setLogError(true)
    } finally {
      setLogBusy(false)
    }
  }

  useEffect(() => {
    if (!logOpen) return
    setBeforeStack([])
    void loadEvents(0)
  }, [logOpen])

  async function generate() {
    if (busy) return
    setBusy(true)
    setStatus(null)
    setCmd('')
    try {
      const r = await api('/v1/agent/enroll/code', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ public_base_url: publicURL }),
      })
      if (!r.ok) {
        setStatus({ kind: 'error', text: (await r.text()) || `enroll ${r.status}` })
        return
      }
      const body = (await r.json()) as { command?: string; public_base_url?: string }
      setCmd(body.command ?? '')
      if (body.public_base_url) setPublicURL(body.public_base_url)
    } finally {
      setBusy(false)
    }
  }

  async function pushUpdate() {
    if (busy) return
    setBusy(true)
    setStatus(null)
    try {
      const r = await api('/v1/agent/update', { method: 'POST' })
      if (!r.ok) {
        setStatus({ kind: 'error', text: (await r.text()) || `update ${r.status}` })
        return
      }
      const body = (await r.json()) as { status?: string }
      const st = body.status ?? 'ok'
      setStatus({
        kind: st === 'ok' || st === 'up_to_date' ? 'success' : 'error',
        text: st,
      })
      await refresh()
    } catch (e) {
      setStatus({ kind: 'error', text: e instanceof Error ? e.message : 'update failed' })
    } finally {
      setBusy(false)
    }
  }

  async function pushCatalog() {
    setStatus(null)
    setCatalogBusy(true)
    try {
      const r = await api('/v1/agent/catalog', { method: 'POST' })
      if (!r.ok) {
        setStatus({ kind: 'error', text: (await r.text()) || `catalog ${r.status}` })
        return
      }
      const body = (await r.json()) as { status?: string }
      const st = body.status ?? 'unknown'
      if (st === 'ok') {
        setStatus({ kind: 'success', text: 'catalog fetched' })
      } else {
        setStatus({
          kind: 'error',
          text:
            st === 'uncertain'
              ? 'This agent cannot correlate the catalog response. Completion is uncertain; upgrade the agent to verify it.'
              : st === 'catalog_error'
                ? 'The agent could not fetch the catalog.'
                : st,
        })
      }
    } finally {
      setCatalogBusy(false)
    }
  }

  const lastSeen = agent.last_seen && anon ? anon.shiftTS(agent.last_seen) : agent.last_seen
  const seen =
    lastSeen && lastSeen > 0
      ? new Date(lastSeen * 1000).toLocaleTimeString()
      : '—'
  const showHost = agent.host && anon ? anon.fakeName('host', agent.host) : agent.host
  const showCmd = anon && cmd ? anonymizeEnrollCmd(anon, cmd) : cmd
  const showEvents = anon ? anonymizeAgentEvents(anon, events) : events

  if (initialLoading) return <ContentSkeleton label="Loading agent settings" />

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <button
          type="button"
          className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
          onClick={onBack}
        >
          <ArrowLeft className="size-4" />
          Back
        </button>
        <h1 className="text-lg font-semibold tracking-tight">Firewalla</h1>
      </div>

      <Card className="gap-0 py-0">
        <CardContent className="divide-y px-0">
          <Meta label="Status" value={agent.online === undefined ? 'Unavailable' : agent.online ? 'Online' : 'Offline'} />
          {boxVer ? <Meta label="Version" value={boxVer} /> : null}
          {agent.online ? <Meta label="Agent" value={agent.version || '—'} /> : null}
          {agent.online && showHost ? <Meta label="Host" value={showHost} /> : null}
          {agent.online ? <Meta label="Seen" value={seen} /> : null}
          <Meta label="Package" value={pkgMissing ? 'missing' : pkgVer || '—'} />
          <div className="flex flex-wrap items-center justify-end gap-2 px-6 py-3">
            {pkgMissing ? <span className="mr-auto text-sm text-destructive">package missing</span> : null}
            {updateAvailable ? <span className="mr-auto text-sm text-muted-foreground">Update available</span> : null}
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={!agent.online || catalogBusy}
              onClick={() => void pushCatalog()}
            >
              <RefreshCw className={cn('size-3.5', catalogBusy && 'animate-spin')} />
              Push catalog
            </Button>
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={!agent.online || !updateAvailable || busy}
              onClick={() => void pushUpdate()}
            >
              Push update
            </Button>
            <Button type="button" size="xs" disabled={anonOn || busy || pkgMissing} onClick={() => void generate()}>
              Generate command
            </Button>
          </div>
          {status ? (
            <p
              className={cn(
                'px-6 py-3 text-sm',
                status.kind === 'success'
                  ? 'text-muted-foreground'
                  : 'text-destructive',
              )}
            >
              {anon && status.kind === 'error' ? 'Agent request failed' : status.text}
            </p>
          ) : null}
        </CardContent>
      </Card>

      {showCmd ? (
        <Card className="gap-0 py-0">
          <CardContent className="space-y-3 px-6 py-4">
            <pre className="overflow-auto rounded-md border border-border bg-[#121214] p-3 text-xs text-zinc-200 whitespace-pre-wrap break-all">
              {showCmd}
            </pre>
            <div className="flex justify-end">
              <CopyButton value={showCmd} />
            </div>
          </CardContent>
        </Card>
      ) : null}

      <Card className="gap-0 py-0">
        <button
          type="button"
          className="flex w-full items-center justify-between px-6 py-3 text-left text-sm"
          aria-expanded={logOpen}
          onClick={() => setLogOpen((o) => !o)}
        >
          <span>Agent event log</span>
          <span className="inline-flex items-center gap-2 text-muted-foreground">
            {events.length ? `${events.length}` : null}
            <ChevronDown className={cn('size-4 transition-transform', logOpen && 'rotate-180')} />
          </span>
        </button>
        {logOpen ? (
          <CardContent className="space-y-3 border-t px-6 py-3">
            <p className="text-xs text-muted-foreground">FireProxy agent lifecycle events · {zone}.</p>
            {logError && showEvents.length > 0 ? <p role="status" className="text-sm text-destructive">Events could not be refreshed; showing the previous response.</p> : null}
            {showEvents.length === 0 ? (
              logBusy ? <ContentSkeleton label="Loading agent events" rows={2} /> : <p className="text-sm text-muted-foreground">{logError ? 'Events unavailable' : 'No events'}</p>
            ) : (
              <ul className="space-y-1.5 text-sm">
                {showEvents.map((e) => (
                  <li key={e.id} className="grid grid-cols-[6.5rem_minmax(0,1fr)] gap-x-3 [overflow-wrap:anywhere]">
                    <span className="text-muted-foreground tabular-nums">{eventDate(e.ts, zone)}</span>
                    <span>{anon && !['updated', 'offline', 'restarted', 'enrolled', 'update_failed'].includes(e.kind) ? 'Agent event' : agentEventLabel(e)}</span>
                  </li>
                ))}
              </ul>
            )}
            <div className="flex justify-between gap-2">
              <Button
                type="button"
                size="xs"
                variant="ghost"
                disabled={beforeStack.length === 0 || logBusy}
                onClick={() => {
                  const prev = beforeStack[beforeStack.length - 1] ?? 0
                  setBeforeStack((s) => s.slice(0, -1))
                  void loadEvents(prev)
                }}
              >
                Newer
              </Button>
              <Button
                type="button"
                size="xs"
                variant="ghost"
                disabled={events.length < 25 || logBusy}
                onClick={() => {
                  const last = events[events.length - 1]
                  if (!last) return
                  setBeforeStack((s) => [...s, pageCursor])
                  void loadEvents(last.id)
                }}
              >
                Older
              </Button>
            </div>
          </CardContent>
        ) : null}
      </Card>
    </div>
  )
}

type AgentEventRow = {
  id: number
  ts: number
  kind: string
  detail?: string
  from_ver?: string
  to_ver?: string
}

function agentEventLabel(e: AgentEventRow): string {
  switch (e.kind) {
    case 'updated':
      return `updated ${e.from_ver || '?'} → ${e.to_ver || '?'}`
    case 'offline':
      return `offline ${e.detail || ''}`.trim()
    case 'restarted':
      return 'restarted'
    case 'enrolled':
      return 'enrolled'
    case 'update_failed':
      return `update failed: ${e.detail || 'error'}`
    default:
      return e.kind
  }
}

function GeneralSettingsCard() {
  const [initialLoading, setInitialLoading] = useState(true)
  const [anonOn, setAnonOn] = useState(isAnonymityOn)
  useEffect(() => subscribeAnonymity(() => setAnonOn(isAnonymityOn())), [])
  const [publicURL, setPublicURL] = useState(() => window.location.origin)
  const urlDirty = useRef(false)
  const logsDirty = useRef(false)
  const historyDirty = useRef(false)
  const urlInFlight = useRef(false)
  const logsInFlight = useRef(false)
  const historyInFlight = useRef(false)
  const [savingURL, setSavingURL] = useState(false)
  const [savingLogs, setSavingLogs] = useState(false)
  const [savingHistory, setSavingHistory] = useState(false)
  const [days, setDays] = useState(7)
  const [historyDays, setHistoryDays] = useState(365)
  const [err, setErr] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    void (async () => {
      try {
        const [agentR, logsR, historyR] = await Promise.all([
          api('/v1/settings/agent'),
          api('/v1/settings/logs'),
          api('/v1/settings/history'),
        ])
        if (agentR.ok) {
          const body = (await agentR.json()) as { public_base_url?: string }
          if (!cancelled && body.public_base_url && !urlDirty.current) {
            setPublicURL(body.public_base_url)
          }
        }
        if (logsR.ok) {
          const body = (await logsR.json()) as { retention_days?: number }
          if (!cancelled && body.retention_days && !logsDirty.current) setDays(body.retention_days)
        }
        if (historyR.ok) {
          const body = (await historyR.json()) as { retention_days?: number }
          if (!cancelled && body.retention_days && !historyDirty.current) setHistoryDays(body.retention_days)
        }
      } catch {
        /* ignore */
      } finally {
        if (!cancelled) setInitialLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  async function saveURL() {
    if (!urlDirty.current || urlInFlight.current) return
    urlInFlight.current = true
    setSavingURL(true)
    setErr(null)
    const next = publicURL.trim().replace(/\/$/, '')
    try {
      const r = await api('/v1/settings/agent', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ public_base_url: next }),
      })
      if (!r.ok) throw new Error(`save ${r.status}`)
      setPublicURL(next)
      urlDirty.current = false
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'save failed')
    } finally {
      urlInFlight.current = false
      setSavingURL(false)
    }
  }

  async function saveDays(n: number) {
    if (!logsDirty.current || logsInFlight.current) return
    logsInFlight.current = true
    setSavingLogs(true)
    setErr(null)
    setDays(n)
    try {
      const r = await api('/v1/settings/logs', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ retention_days: n }),
      })
      if (!r.ok) throw new Error(`save ${r.status}`)
      logsDirty.current = false
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'save failed')
    } finally {
      logsInFlight.current = false
      setSavingLogs(false)
    }
  }

  async function saveHistoryDays(n: number) {
    if (!historyDirty.current || historyInFlight.current) return
    historyInFlight.current = true
    setSavingHistory(true)
    const clamped = clampHistoryDays(n)
    setErr(null)
    setHistoryDays(clamped)
    try {
      const r = await api('/v1/settings/history', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ retention_days: clamped }),
      })
      if (!r.ok) throw new Error(`save ${r.status}`)
      const body = (await r.json()) as { retention_days?: number }
      if (typeof body.retention_days === 'number') setHistoryDays(body.retention_days)
      historyDirty.current = false
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'save failed')
    } finally {
      historyInFlight.current = false
      setSavingHistory(false)
    }
  }

  return (
    <Card className="gap-0 py-0">
      {initialLoading ? <ContentSkeleton label="Loading general settings" /> : <CardContent className="divide-y px-0">
        <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-center gap-4 px-6 py-3 text-sm">
          <div className="text-muted-foreground">Anonymity mode</div>
          <div className="flex justify-end">
            <Switch aria-label="Anonymity mode" checked={anonOn} onCheckedChange={setAnonymityOn} />
          </div>
        </div>
        <div className="grid grid-cols-1 items-center gap-2 px-6 py-3 text-sm sm:grid-cols-[8rem_minmax(0,1fr)] sm:gap-4">
          <label htmlFor="settings-public-url" className="text-muted-foreground">Public URL</label>
          <div className="flex min-w-0 items-center gap-2 sm:justify-end">
            <input
              id="settings-public-url"
              disabled={savingURL}
              className="min-w-0 flex-1 rounded-md border border-border bg-background px-2 py-1 text-sm"
              value={publicURL}
              onChange={(e) => {
                urlDirty.current = true
                setPublicURL(e.target.value)
              }}
              onBlur={() => void saveURL()}
            />
            <Button type="button" size="xs" variant="outline" disabled={savingURL} onClick={() => void saveURL()}>
              Save
            </Button>
          </div>
        </div>
        <div className="grid grid-cols-1 items-center gap-2 px-6 py-3 text-sm sm:grid-cols-[8rem_minmax(0,1fr)] sm:gap-4">
          <label htmlFor="settings-log-retention" className="text-muted-foreground">Log retention</label>
          <div className="flex items-center gap-2 sm:justify-end">
            <input
              id="settings-log-retention"
              disabled={savingLogs}
              type="number"
              min={1}
              max={90}
              className="w-20 rounded-md border border-border bg-background px-2 py-1 text-sm"
              value={days}
              onChange={(e) => { logsDirty.current = true; setDays(Number(e.target.value) || 7) }}
              onBlur={() => void saveDays(days)}
            />
            <span className="text-muted-foreground">days</span>
          </div>
        </div>
        <div className="grid grid-cols-1 items-center gap-2 px-6 py-3 text-sm sm:grid-cols-[8rem_minmax(0,1fr)] sm:gap-4">
          <label htmlFor="settings-history-retention" className="text-muted-foreground">History retention</label>
          <div className="flex items-center gap-2 sm:justify-end">
            <input
              id="settings-history-retention"
              disabled={savingHistory}
              type="number"
              min={1}
              max={3650}
              className="w-20 rounded-md border border-border bg-background px-2 py-1 text-sm"
              value={historyDays}
              onChange={(e) => { historyDirty.current = true; setHistoryDays(clampHistoryDays(Number(e.target.value))) }}
              onBlur={() => void saveHistoryDays(historyDays)}
            />
            <span className="text-muted-foreground">days</span>
          </div>
        </div>
        {err ? <p className="px-6 py-3 text-sm text-destructive">{err}</p> : null}
      </CardContent>}
    </Card>
  )
}

function clampHistoryDays(n: number): number {
  if (!Number.isFinite(n)) return 365
  return Math.min(3650, Math.max(1, Math.trunc(n)))
}

function Meta({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-center gap-4 px-6 py-3 text-sm">
      <div className="text-muted-foreground">{label}</div>
      <div className="min-w-0 break-all text-right font-medium">{value}</div>
    </div>
  )
}
