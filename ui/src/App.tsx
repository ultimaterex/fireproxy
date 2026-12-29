import { HostPolicySafetyContext } from '@/lib/host-policy-safety'
import { confirmsHostPolicy, isHostPolicy } from '@/lib/host-policy'
import { hostTagsAdd, hostTagsRemove } from '@/lib/host-tags'
import { lazy, Suspense, useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react'
import { alarmNotifData, alarmNotifReducer, INITIAL_ALARM_NOTIF_STATE } from '@/lib/alarm-notif-state'
import {
  Bell,
  RefreshCw,
} from 'lucide-react'

import { DesktopNavigation, MobileNavigation } from '@/components/Navigation'
import { NAV } from '@/lib/navigation-items'
import { reportedRouterPorts } from '@/lib/ports'
import { readUiSession, writeUiSession } from '@/lib/ui-session'
import { useNavigationScroll } from '@/lib/navigation-scroll'
import { NavigationViewStateContext } from '@/lib/navigation-view-state'
import { AlarmInboxList } from '@/components/AlarmInboxList'
import { ViewToggle } from '@/components/ViewToggle'
import { Breadcrumb } from '@/components/Breadcrumb'
import { UpdateBanner } from '@/components/UpdateBanner'
import { deviceFromCatalog, groupNameFor } from '@/lib/device-detail-model'
import {
  anonymityEntities,
  anonymizeAlarms,
  anonymizeAudit,
  anonymizeBox,
  anonymizeDashboard,
  anonymizeDevices,
  anonymizeHistory,
  anonymizeLatest,
  anonymizeNetwork,
  anonymizePolicies,
  anonymizeTags,
  anonymizeTopo,
  anonymizeUnifi,
  anonymizeVirtWans,
  anonymizeWireless,
  createAnon,
  lanCidrsFromNetwork,
} from '@/lib/anonymity'
import { anonymitySalt, isAnonymityOn, subscribeAnonymity } from '@/lib/anonymity-on'
import { alarmCountLimited, formatAlarmCount } from '@/lib/alarms'
import { api, AUTH_EVENT } from '@/lib/api'
import { isDebugEnabled } from '@/lib/debug'
import { LoginPage } from '@/pages/LoginPage'
import { netLabel, preferredName, affiliatedUserByGroup, resolveTagName } from '@/lib/format'
import {
  crumbLabel,
  findLast,
  popTo,
  pushFrame,
  resetTab,
  tabOf,
  type NavFrame,
  type WirelessMode,
} from '@/lib/nav'
import { indexDevicePorts, isWholeSwitchFilter } from '@/lib/switch-port'
import {
  DAY,
  SEEN_OPTIONS,
  type ChartRange,
  type BoxInfo,
  type Dashboard,
  type Device,
  type HistoryPoint,
  type LatestView,
  type ModuleInfo,
  type NetIface,
  type NetworkView,
  type PersistInfo,
  type AgentHealth,
  type Policy,
  type Provenance,
  type AlarmSample,
  type AlarmsView,
  type SeenId,
  type Tab,
  type Tag,
  type TagCapabilities,
  type TopoView,
  type ViewMode,
  type UnifiConsole,
  type WirelessView,
  type AuditView,
} from '@/lib/types'
import { cn } from '@/lib/utils'
import { loadVRackSims } from '@/lib/vrack-sim'
import {
  isTopoDemoOn,
  loadTopoDemo,
  mergeExtraSims,
} from '@/lib/topo-demo'
import { loadAllViewModes, saveViewMode } from '@/lib/view-mode'
import type { LegacyPage } from '@/tabs/LegacyTab'
import { alarmTypeLabel } from '@/lib/alarm-presentation'
import type { RetainedAlarms, RetainedAlarmState } from '@/lib/retained-alarms'
import { ContentSkeleton } from '@/components/Skeleton'
import { RouteBoundary } from '@/components/RouteBoundary'
import { apLabel, netKey, clientLabel } from '@/lib/wireless-labels'
import type { AuditFocus, AuditSectionId } from '@/tabs/AuditTab'
import {
  countUnsnoozedOffline,
  isOfflineSnoozed,
} from '@/lib/audit-snooze'

const DeviceDetail = lazy(() => import('@/components/DeviceDetail').then(module => ({ default: module.DeviceDetail })))
const WirelessTab = lazy(() => import('@/tabs/WirelessTab').then(module => ({ default: module.WirelessTab })))
const WirelessAPDetail = lazy(() => import('@/tabs/WirelessTab').then(module => ({ default: module.WirelessAPDetail })))
const WirelessNetworkDetail = lazy(() => import('@/tabs/WirelessTab').then(module => ({ default: module.WirelessNetworkDetail })))
const DebugTab = lazy(() => import('@/tabs/DebugTab').then(module => ({ default: module.DebugTab })))
const DevicesTab = lazy(() => import('@/tabs/DevicesTab').then(module => ({ default: module.DevicesTab })))
const InventoryTab = lazy(() => import('@/tabs/InventoryTab').then(module => ({ default: module.InventoryTab })))
const GroupsTab = lazy(() => import('@/tabs/GroupsTab').then(module => ({ default: module.GroupsTab })))
const AlarmsTab = lazy(() => import('@/tabs/AlarmsTab').then(module => ({ default: module.AlarmsTab })))
const AlarmArchive = lazy(() => import('@/tabs/AlarmArchive').then(module => ({ default: module.AlarmArchive })))
const MetricsTab = lazy(() => import('@/tabs/MetricsTab').then(module => ({ default: module.MetricsTab })))
const UsageDetail = lazy(() => import('@/components/UsageDetail').then(module => ({ default: module.UsageDetail })))
const UsagePlanEditor = lazy(() => import('@/tabs/UsagePlanEditor').then(module => ({ default: module.UsagePlanEditor })))
const NetworkTab = lazy(() => import('@/tabs/NetworkTab').then(module => ({ default: module.NetworkTab })))
const NetworkServicesDetail = lazy(() => import('@/tabs/NetworkServicesDetail').then(module => ({ default: module.NetworkServicesDetail })))
const DNSRecordsEditor = lazy(() => import('@/tabs/DNSRecordsEditor').then(module => ({ default: module.DNSRecordsEditor })))
const DDNSDetail = lazy(() => import('@/tabs/DDNSDetail').then(module => ({ default: module.DDNSDetail })))
const DDNSConfigEditor = lazy(() => import('@/tabs/DDNSConfigEditor').then(module => ({ default: module.DDNSConfigEditor })))
const DoHResolverEditor = lazy(() => import('@/tabs/DoHResolverEditor').then(module => ({ default: module.DoHResolverEditor })))
const QueueConfigEditor = lazy(() => import('@/tabs/QueueConfigEditor').then(module => ({ default: module.QueueConfigEditor })))
const QueueRuleEditor = lazy(() => import('@/tabs/QueueRuleEditor').then(module => ({ default: module.QueueRuleEditor })))
const SafeSearchConfigEditor = lazy(() => import('@/tabs/SafeSearchConfigEditor').then(module => ({ default: module.SafeSearchConfigEditor })))
const AdBlockConfigEditor = lazy(() => import('@/tabs/AdBlockConfigEditor').then(module => ({ default: module.AdBlockConfigEditor })))
const PassiveScanResultDetail = lazy(() => import('@/components/PassiveScanResultDetail').then(module => ({ default: module.PassiveScanResultDetail })))
const DevicePolicyInputs = lazy(() => import('@/components/DevicePolicyInputs').then(module => ({ default: module.DevicePolicyInputs })))
const ProtectionWorkspace = lazy(() => import('@/tabs/ProtectionWorkspace').then(module => ({ default: module.ProtectionWorkspace })))
const ProtectionScopesEditor = lazy(() => import('@/tabs/ProtectionScopesEditor').then(module => ({ default: module.ProtectionScopesEditor })))
const AppBlockCreate = lazy(() => import('@/tabs/AppBlockCreate').then(module => ({ default: module.AppBlockCreate })))
const RegionControls = lazy(() => import('@/tabs/RegionControls').then(module => ({ default: module.RegionControls })))
const CategoryRuleEditor = lazy(() => import('@/tabs/CategoryRuleEditor').then(module => ({ default: module.CategoryRuleEditor })))
const CategoryControls = lazy(() => import('@/tabs/CategoryControls').then(module => ({ default: module.CategoryControls })))
const QueueRuleCreate = lazy(() => import('@/tabs/QueueRuleCreate').then(module => ({ default: module.QueueRuleCreate })))
const DNSRecordCreate = lazy(() => import('@/tabs/DNSRecordCreate').then(module => ({ default: module.DNSRecordCreate })))
const RulesTab = lazy(() => import('@/tabs/RulesTab').then(module => ({ default: module.RulesTab })))
const SettingsTab = lazy(() => import('@/tabs/SettingsTab').then(module => ({ default: module.SettingsTab })))
const TopologyTab = lazy(() => import('@/tabs/TopologyTab').then(module => ({ default: module.TopologyTab })))
const HistoryTab = lazy(() => import('@/tabs/HistoryTab').then(module => ({ default: module.HistoryTab })))
const EventsTab = lazy(() => import('@/tabs/EventsTab').then(module => ({ default: module.EventsTab })))
const FlowsTab = lazy(() => import('@/tabs/FlowsTab').then(module => ({ default: module.FlowsTab })))
const LogsTab = lazy(() => import('@/tabs/LogsTab').then(module => ({ default: module.LogsTab })))
const RegionDetail = lazy(() => import('@/components/RegionDetail').then(module => ({ default: module.RegionDetail })))
const LegacyTab = lazy(() => import('@/tabs/LegacyTab').then(module => ({ default: module.LegacyTab })))
const AuditTab = lazy(() => import('@/tabs/AuditTab').then(module => ({ default: module.AuditTab })))

const MODE_TABS: Tab[] = ['rules']
const TABS: Tab[] = [...NAV.map((n) => n.id), 'settings', 'debug', 'legacy']
const EMPTY_ALARM_PREVIEW: AlarmSample[] = []

function App() {
  const debugOn = isDebugEnabled()
  const [savedUi] = useState(readUiSession)
  const [stack, setStack] = useState<NavFrame[]>(savedUi.stack)
  const [categoryReturnRuleID, setCategoryReturnRuleID] = useState('')
  const tab = tabOf(stack)
  const [modes, setModes] = useState<Record<Tab, ViewMode>>(() => loadAllViewModes(TABS))
  const [wirelessMode, setWirelessMode] = useState<WirelessMode>(savedUi.wirelessMode)
  const [view, setView] = useState<LatestView | null>(null)
  const [alarmCaptures, setAlarmCaptures] = useState<Partial<Record<RetainedAlarmState, RetainedAlarms>>>({})
  const rememberAlarmCapture = useCallback((capture: RetainedAlarms) => setAlarmCaptures(previous => ({ ...previous, [capture.state]: capture })), [])
  const [history, setHistory] = useState<HistoryPoint[]>([])
  const [devices, setDevices] = useState<Device[]>([])
  const [network, setNetwork] = useState<NetIface[]>([])
  const [networkState, setNetworkState] = useState<'loading' | 'ready' | 'error'>('loading')
  const [bootstrapLoading, setBootstrapLoading] = useState(true)
  const [networkExtras, setNetworkExtras] = useState<Omit<NetworkView, 'network'>>({})
  const [topoView, setTopoView] = useState<TopoView | null>(null)
  const [wireless, setWireless] = useState<WirelessView | null>(null)
  const [audit, setAudit] = useState<AuditView | null>(null)
  const [simTick, setSimTick] = useState(0)
  const [policies, setPolicies] = useState<Policy[]>([])
  const [tags, setTags] = useState<Tag[]>([])
  const [tagCaps, setTagCaps] = useState<TagCapabilities>({})
  const [invMeta, setInvMeta] = useState<{ ts?: number; host?: string }>({})
  const [error, setError] = useState<string | null>(null)
  const [seenId, setSeenId] = useState<SeenId>(savedUi.seenId)
  const [chartRange, setChartRange] = useState<ChartRange>(savedUi.chartRange)
  const [persist, setPersist] = useState<PersistInfo>({})
  const [agentOnline, setAgentOnline] = useState(false)
  const [query, setQuery] = useState(savedUi.query)
  const [dashboard, setDashboard] = useState<Dashboard | null>(null)
  const [box, setBox] = useState<BoxInfo | null>(null)
  const [devicesProv, setDevicesProv] = useState<Provenance>({})
  const [boxProv, setBoxProv] = useState<Provenance>({})
  const [nowMs, setNowMs] = useState(() => Date.now())
  const [legacyPage, setLegacyPage] = useState<LegacyPage>('metrics')
  const [unifiMod, setUnifiMod] = useState<ModuleInfo | null>(null)
  const [tplinkMod, setTPLinkMod] = useState<ModuleInfo | null>(null)
  const [unifiConsole, setUnifiConsole] = useState<UnifiConsole | null>(null)
  const [settingsOpen, setSettingsOpen] = useState<string | null>(savedUi.settingsOpen)
  const [notifOpen, setNotifOpen] = useState(false)
  const [alarmNotif, dispatchAlarmNotif] = useReducer(alarmNotifReducer, INITIAL_ALARM_NOTIF_STATE)
  const [initRefreshing, setInitRefreshing] = useState(false)
  const [controlLanOk, setControlLanOk] = useState(false)
  const loadBootstrapRef = useRef<(() => Promise<void>) | null>(null)
  const bootstrapAbortRef = useRef<AbortController | null>(null)
  const bootstrapGenRef = useRef(0)
  const refreshInFlightRef = useRef(false)
  const [auditFocus, setAuditFocus] = useState<AuditFocus | null>(null)
  const [anonOn, setAnonOn] = useState(isAnonymityOn)
  const previousAnonOn = useRef(anonOn)
  const [auth, setAuth] = useState<'checking' | 'needed' | 'ok'>('checking')
  const { contentRef, key: navigationViewKey } = useNavigationScroll(stack, auth === 'ok' && networkState !== 'loading')
  const [hostPolicyLocks, setHostPolicyLocks] = useState(() => savedUi.hostPolicyLocks)
  const [viewStates] = useState(() => savedUi.viewStates)
  let navigationViewState = viewStates.get(navigationViewKey)
  if (!navigationViewState) {
    navigationViewState = new Map()
    viewStates.set(navigationViewKey, navigationViewState)
  }
  useEffect(() => {
    if (auth !== 'ok') return
    const save = () => writeUiSession({ stack, query, wirelessMode, settingsOpen, seenId, chartRange, viewStates, hostPolicyLocks })
    const hidden = () => { if (document.visibilityState === 'hidden') save() }
    save()
    window.addEventListener('pagehide', save)
    document.addEventListener('visibilitychange', hidden)
    return () => {
      window.removeEventListener('pagehide', save)
      document.removeEventListener('visibilitychange', hidden)
    }
  }, [auth, stack, query, wirelessMode, settingsOpen, seenId, chartRange, viewStates, hostPolicyLocks])
  const [oidcEnabled, setOidcEnabled] = useState(false)
  const [oidcName, setOidcName] = useState('')

  useEffect(() => subscribeAnonymity(() => setAnonOn(isAnonymityOn())), [])

  useEffect(() => {
    const onNeed = () => {
      bootstrapAbortRef.current?.abort()
      bootstrapAbortRef.current = null
      bootstrapGenRef.current += 1
      refreshInFlightRef.current = false
      setAlarmCaptures({})
      setBootstrapLoading(true)
      setNetworkState('loading')
      setError(null)
      setControlLanOk(false)
      setNotifOpen(false)
      setInitRefreshing(false)
      dispatchAlarmNotif({ type: 'RESET' })
      setView(null)
      setHistory([])
      setDevices([])
      setNetwork([])
      setNetworkExtras({})
      setTopoView(null)
      setWireless(null)
      setAudit(null)
      setPolicies([])
      setTags([])
      setTagCaps({})
      setInvMeta({})
      setPersist({})
      setAgentOnline(false)
      setDashboard(null)
      setBox(null)
      setDevicesProv({})
      setBoxProv({})
      setUnifiMod(null)
      setTPLinkMod(null)
      setUnifiConsole(null)
      setAuditFocus(null)
      setAuth('needed')
    }
    window.addEventListener(AUTH_EVENT, onNeed)
    return () => window.removeEventListener(AUTH_EVENT, onNeed)
  }, [])

  useEffect(() => {
    let cancelled = false
    async function checkAuth() {
      try {
        const [optRes, meRes] = await Promise.all([
          api('/v1/auth/login-options'),
          api('/v1/auth/me'),
        ])
        if (cancelled) return
        if (optRes.ok) {
          const opts = (await optRes.json()) as { oidc_enabled?: boolean; oidc_name?: string }
          setOidcEnabled(!!opts.oidc_enabled)
          setOidcName(opts.oidc_name?.trim() || '')
        }
        if (meRes.ok) {
          const me = (await meRes.json()) as { authenticated?: boolean }
          if (me.authenticated) {
            setAuth('ok')
            return
          }
        }
        setAuth(meRes.status === 401 || !meRes.ok ? 'needed' : 'ok')
      } catch {
        if (!cancelled) setAuth('needed')
      }
    }
    void checkAuth()
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    if (previousAnonOn.current === anonOn) return
    previousAnonOn.current = anonOn
    setStack((s) => {
      const tabFrame = s.find((f) => f.kind === 'tab')
      return tabFrame ? [tabFrame] : resetTab('metrics')
    })
    setAuditFocus(null)
  }, [anonOn])

  const anon = useMemo(() => (anonOn ? createAnon(anonymitySalt(), anonymityEntities(devices, topoView, wireless)) : null), [anonOn, devices, topoView, wireless])

  useEffect(() => {
    if (auth !== 'ok') return
    let cancelled = false
    async function load() {
      bootstrapAbortRef.current?.abort()
      const controller = new AbortController()
      bootstrapAbortRef.current = controller
      const gen = ++bootstrapGenRef.current
      const isStale = () => cancelled || controller.signal.aborted || gen !== bootstrapGenRef.current
      const reqInit = { signal: controller.signal }

      setNowMs(Date.now())
      try {
        const [mRes, hRes, dRes, nRes, tRes, wRes, pRes, gRes, healthRes, dashRes, boxRes, modRes, uRes, aRes, fwRes] =
          await Promise.all([
          api('/v1/metrics/latest', reqInit),
          api(`/v1/metrics/history?range=${chartRange}`, reqInit),
          api('/v1/devices', reqInit),
          api('/v1/network', reqInit),
          api('/v1/topology', reqInit),
          api('/v1/wireless', reqInit),
          api('/v1/policies', reqInit),
          api('/v1/tags', reqInit),
          api('/v1/health', reqInit),
          api('/v1/dashboard', reqInit),
          api('/v1/box', reqInit),
          api('/v1/modules', reqInit),
          api('/v1/unifi', reqInit),
          api('/v1/audit', reqInit),
          api('/v1/fw-app/status', reqInit),
        ])
        if (isStale()) return
        setError(null)

        if (fwRes.ok) {
          const st = (await fwRes.json()) as { paired?: boolean; state?: string }
          if (!isStale()) setControlLanOk(!!st.paired && st.state === 'lan-ok')
        } else if (!isStale()) {
          setControlLanOk(false)
        }

        if (mRes.ok) {
          const data = (await mRes.json()) as LatestView
          if (!isStale()) setView(data)
        } else if (mRes.status === 404 && !isStale()) {
          setView(null)
        }

        if (hRes.ok) {
          const data = (await hRes.json()) as { points?: HistoryPoint[] }
          if (!isStale()) setHistory(data.points ?? [])
        }

        if (dRes.ok) {
          const data = (await dRes.json()) as {
            ts: number
            host: string
            devices: Device[]
            source?: string
            fetched_at?: string
            stale?: boolean
            reason?: string
          }
          if (!isStale()) {
            setDevices(data.devices ?? [])
            setInvMeta({ ts: data.ts, host: data.host })
            setDevicesProv({
              source: data.source,
              fetched_at: data.fetched_at,
              stale: data.stale,
              reason: data.reason,
            })
          }
        } else if (dRes.status === 404 && !isStale()) {
          setDevices([])
          setDevicesProv({})
        }

        if (nRes.ok) {
          const data = (await nRes.json()) as NetworkView
          if (!isStale()) {
            setNetwork(data.network ?? [])
            setNetworkState('ready')
            setNetworkExtras({
              extras_provenance: data.extras_provenance,
              features: data.features,
              wan_test: data.wan_test,
              virt_wans: data.virt_wans,
              capabilities: data.capabilities,
            })
          }
        } else if (!isStale()) {
          setNetworkState('error')
        }

        if (tRes.ok) {
          const data = (await tRes.json()) as TopoView
          if (!isStale()) {
            setTopoView({
              ts: data.ts,
              host: data.host,
              box: data.box,
              switches: data.switches ?? [],
              tree: data.tree ?? [],
              wan_type: data.wan_type,
            })
          }
        } else if (tRes.status === 404 && !isStale()) {
          setTopoView(null)
        }

        if (wRes.ok) {
          const data = (await wRes.json()) as WirelessView
          if (!isStale()) setWireless(data)
        } else if (wRes.status === 404 && !isStale()) {
          setWireless(null)
        }

        if (aRes.ok) {
          const data = (await aRes.json()) as AuditView
          if (!isStale()) setAudit(data)
        }

        if (uRes.ok) {
          const data = (await uRes.json()) as UnifiConsole
          if (!isStale()) setUnifiConsole(data)
        } else if (uRes.status === 404 && !isStale()) {
          setUnifiConsole(null)
        }

        if (pRes.ok) {
          const data = (await pRes.json()) as { policies: Policy[] }
          if (!isStale()) setPolicies(data.policies ?? [])
        }

        if (gRes.ok) {
          const data = (await gRes.json()) as { tags: Tag[]; capabilities?: TagCapabilities }
          if (!isStale()) {
            setTags(data.tags ?? [])
            setTagCaps(data.capabilities ?? {})
          }
        }

        if (healthRes.ok) {
          const data = (await healthRes.json()) as { persist?: PersistInfo; agent?: AgentHealth }
          if (!isStale()) {
            setPersist(data.persist ?? {})
            setAgentOnline(!!data.agent?.online)
          }
        }

        if (dashRes.ok) {
          const data = (await dashRes.json()) as Dashboard
          if (!isStale()) setDashboard(data)
        } else if (dashRes.status === 404 && !isStale()) {
          setDashboard(null)
        }

        if (boxRes.ok) {
          const data = (await boxRes.json()) as {
            box?: BoxInfo
            source?: string
            fetched_at?: string
            stale?: boolean
            reason?: string
          }
          if (!isStale()) {
            setBox(data.box ?? null)
            setBoxProv({
              source: data.source,
              fetched_at: data.fetched_at,
              stale: data.stale,
              reason: data.reason,
            })
          }
        } else if (boxRes.status === 404 && !isStale()) {
          setBox(null)
          setBoxProv({})
        }

        if (modRes.ok) {
          const data = (await modRes.json()) as { modules?: ModuleInfo[] }
          if (!isStale()) {
            setUnifiMod(data.modules?.find((m) => m.id === 'unifi-sync') ?? null)
            setTPLinkMod(data.modules?.find((m) => m.id === 'tplink-sync') ?? null)
          }
        }
      } catch (e) {
        if (!isStale()) {
          setError(e instanceof Error ? e.message : String(e))
          setNetworkState('error')
        }
      } finally {
        if (!isStale()) setBootstrapLoading(false)
      }
    }
    loadBootstrapRef.current = load
    void load()
    const id = window.setInterval(() => {
      if (!refreshInFlightRef.current) void load()
    }, 5000)
    return () => {
      cancelled = true
      bootstrapAbortRef.current?.abort()
      bootstrapAbortRef.current = null
      bootstrapGenRef.current += 1
      loadBootstrapRef.current = null
      window.clearInterval(id)
    }
  }, [chartRange, auth])

  async function refreshFromControl() {
    if (initRefreshing || !controlLanOk) return
    refreshInFlightRef.current = true
    bootstrapAbortRef.current?.abort()
    bootstrapAbortRef.current = null
    bootstrapGenRef.current += 1
    setInitRefreshing(true)
    setNotifOpen(false)
    try {
      const r = await api('/v1/fw-app/init/refresh', { method: 'POST' })
      if (!r.ok) {
        const msg = (await r.text().catch(() => '')) || `Refresh failed (${r.status})`
        setError(msg)
        return
      }
      await loadBootstrapRef.current?.()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      refreshInFlightRef.current = false
      setInitRefreshing(false)
    }
  }

  const cidrs = useMemo(() => (anon ? lanCidrsFromNetwork(anon, network) : []), [anon, network])
  const showNetwork = useMemo(
    () => (anon ? anonymizeNetwork(anon, network) : network),
    [anon, network],
  )
  const showVirtWans = useMemo(
    () =>
      anon && networkExtras.virt_wans
        ? anonymizeVirtWans(anon, networkExtras.virt_wans)
        : networkExtras.virt_wans,
    [anon, networkExtras.virt_wans],
  )
  const showDevices = useMemo(
    () => (anon ? anonymizeDevices(anon, devices, cidrs) : devices),
    [anon, devices, cidrs],
  )
  const showTags = useMemo(() => (anon ? anonymizeTags(anon, tags) : tags), [anon, tags])
  const showView = useMemo(() => (anon && view ? anonymizeLatest(anon, view) : view), [anon, view])
  const showHistory = useMemo(
    () => (anon ? anonymizeHistory(anon, history) : history),
    [anon, history],
  )
  const showDash = useMemo(
    () => (anon && dashboard ? anonymizeDashboard(anon, dashboard, cidrs) : dashboard),
    [anon, dashboard, cidrs],
  )
  const showBox = useMemo(() => (anon && box ? anonymizeBox(anon, box) : box), [anon, box])
  const showWireless = useMemo(
    () => (anon && wireless ? anonymizeWireless(anon, wireless, cidrs) : wireless),
    [anon, wireless, cidrs],
  )
  const showAudit = useMemo(
    () => (anon && audit ? anonymizeAudit(anon, audit, cidrs) : audit),
    [anon, audit, cidrs],
  )
  const showPolicies = useMemo(
    () => (anon ? anonymizePolicies(anon, policies, cidrs) : policies),
    [anon, policies, cidrs],
  )
  const showUnifi = useMemo(
    () => (anon && unifiConsole ? anonymizeUnifi(anon, unifiConsole, cidrs) : unifiConsole),
    [anon, unifiConsole, cidrs],
  )
  const showNowMs = anon ? nowMs + anon.offsetSec * 1000 : nowMs
  const showInvMeta =
    anon && invMeta.host
      ? { ...invMeta, ts: invMeta.ts ? anon.shiftTS(invMeta.ts) : invMeta.ts, host: anon.fakeName('host', invMeta.host) }
      : invMeta

  const uuidToNet = useMemo(() => {
    const m = new Map<string, NetIface>()
    for (const n of showNetwork) {
      if (n.uuid) m.set(n.uuid, n)
    }
    return m
  }, [showNetwork])

  const tagByKey = useMemo(() => {
    const m = new Map<string, Tag>()
    for (const t of showTags) {
      m.set(`${t.type ?? 'group'}:${t.id}`, t)
      if (!m.has(t.id) || t.type === 'group') m.set(t.id, t)
    }
    return m
  }, [showTags])

  const groupTags = useMemo(
    () => showTags.filter((t) => !t.type || t.type === 'group'),
    [showTags],
  )

  const afUsers = useMemo(() => affiliatedUserByGroup(showTags), [showTags])

  const labelTag = useCallback((id: string, preferType?: string) => {
    if (preferType) {
      const t = tagByKey.get(`${preferType}:${id}`)
      if (t) return resolveTagName(t, afUsers)
    }
    const t = tagByKey.get(id)
    return t ? resolveTagName(t, afUsers) : id
  }, [tagByKey, afUsers])

  const lanFilter = findLast(stack, 'lan')?.uuid ?? ''
  const groupFrame = findLast(stack, 'group')
  const groupFilter = groupFrame?.id ?? ''
  const groupTagType = groupFrame?.tagType ?? 'group'
  const switchMacs = findLast(stack, 'ports')?.macs ?? []
  const selectedApMac = findLast(stack, 'ap')?.mac
  const selectedNetKey = findLast(stack, 'ssid')?.key
  const selectedDeviceMac = findLast(stack, 'device')?.mac
  const selectedRegionCc = findLast(stack, 'region')?.cc

  const seenMs = SEEN_OPTIONS.find((o) => o.id === seenId)?.ms ?? 7 * DAY

  const filteredDevices = useMemo(() => {
    const q = query.trim().toLowerCase()
    const cutoff = (showNowMs - seenMs) / 1000
    return showDevices
      .filter((d) => {
        if (!d.last_active_ts || d.last_active_ts < cutoff) return false
        if (groupFilter) {
          const inTag =
            groupTagType === 'device'
              ? (d.device_tag_ids ?? []).includes(groupFilter)
              : groupTagType === 'user'
                ? (d.user_tag_ids ?? []).includes(groupFilter)
                : (d.tag_ids ?? []).includes(groupFilter)
          if (!inTag) return false
        }
        if (lanFilter && d.intf_uuid !== lanFilter) return false
        if (!q) return true
        const lan = d.intf_uuid ? uuidToNet.get(d.intf_uuid) : undefined
        const hay = [
          preferredName(d),
          d.ip,
          d.mac,
          d.vendor,
          d.local_domain,
          lan?.desc,
          lan?.name,
          ...(d.tag_ids ?? []).map((id) => labelTag(id, 'group')),
          ...(d.device_tag_ids ?? []).map((id) => labelTag(id, 'device')),
        ]
          .filter(Boolean)
          .join(' ')
          .toLowerCase()
        return hay.includes(q)
      })
      .sort((a, b) => (b.last_active_ts ?? 0) - (a.last_active_ts ?? 0))
  }, [showDevices, seenMs, query, showNowMs, groupFilter, groupTagType, lanFilter, uuidToNet, labelTag])

  const groups = useMemo(() => {
    return showTags
      .filter((t) => {
        const typ = t.type || 'group'
        return typ === 'group' || typ === 'user' || typ === 'device'
      })
      .map((t) => {
        const typ = (t.type || 'group') as 'group' | 'user' | 'device'
        const user = typ === 'group' ? afUsers.get(t.id) : undefined
        const count =
          typ === 'device'
            ? showDevices.filter((d) => (d.device_tag_ids ?? []).includes(t.id)).length
            : typ === 'user'
              ? showDevices.filter((d) => (d.user_tag_ids ?? []).includes(t.id)).length
              : showDevices.filter((d) => (d.tag_ids ?? []).includes(t.id)).length
        return {
          ...t,
          name: user ? user.name : t.name,
          kind: (user || typ === 'user' ? 'user' : typ === 'device' ? 'device' : 'group') as
            | 'user'
            | 'group'
            | 'device',
          type: typ,
          count,
        }
      })
      .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
  }, [showTags, showDevices, afUsers])

  const setMode = (mode: ViewMode) => {
    setModes((prev) => ({ ...prev, [tab]: mode }))
    saveViewMode(tab, mode)
  }

  const selectTab = useCallback((next: Tab) => {
    // Reselecting a mounted root retains its view preferences. Otherwise a
    // detail opened next would return to an empty cache despite the visible UI.
    if (next !== tab || stack.length > 1) viewStates.clear()
    setQuery('')
    setWirelessMode('radios')
    if (next !== 'settings') setSettingsOpen(null)
    setStack(resetTab(next))
  }, [tab, stack.length, viewStates])

  useEffect(() => {
    if (debugOn) return
    if (tab === 'debug' || tab === 'legacy') selectTab('metrics')
  }, [debugOn, tab, selectTab])

  const names = unifiMod?.audit_names ?? unifiMod?.name_sync_pending ?? audit?.names.count ?? 0
  const vlan = unifiMod?.audit_vlan ?? audit?.vlan.count ?? 0
  const stp = unifiMod?.audit_stp ?? audit?.stp.count ?? 0
  const pending = unifiMod?.audit_pending ?? audit?.pending.count ?? 0
  const settingsHealthy =
    agentOnline &&
    (!unifiMod?.enabled || unifiMod.status === 'ok') &&
    (!tplinkMod?.enabled || tplinkMod.status === 'ok' || tplinkMod.status === 'ready')
  const [, setSnoozeRev] = useState(0)
  const offlineMacs = audit?.offline.rows.map((r) => r.mac) ?? null
  // Snoozes are stored outside React; each revision rerenders their count.
  const offline = offlineMacs == null ? unifiMod?.audit_offline ?? 0 : countUnsnoozedOffline(offlineMacs)
  // Unknown is soft: Audit tab only, never the bell.
  const notifCount = names + vlan + stp + offline + pending
  // Seed from dashboard until first /v1/alarms open-fetch (no metrics-tick poll).
  const alarmNotifSnapshot = alarmNotifData(alarmNotif)
  const alarmNotifFromApi = alarmNotifSnapshot !== null
  const alarmNotifCount = alarmNotifSnapshot?.count ?? 0
  const alarmNotifLimited = alarmNotifSnapshot?.limited ?? false
  const alarmPreview = alarmNotifSnapshot?.preview ?? EMPTY_ALARM_PREVIEW
  const alarmNotifLoading = alarmNotif.status === 'loading'
  const alarmNotifFailed = alarmNotif.status === 'error'
  const alarmBellCount = alarmNotifFromApi
    ? alarmNotifCount
    : (dashboard?.alarm_count ?? 0)
  const bellCount = notifCount + alarmBellCount
  const notifRef = useRef<HTMLDivElement>(null)
  const notifButtonRef = useRef<HTMLButtonElement>(null)
  const notifPanelRef = useRef<HTMLDivElement>(null)

  const onAlarmCount = useCallback((count: number, limited: boolean) => {
    dispatchAlarmNotif({ type: 'SET_COUNT', count, limited })
  }, [])
  const showAlarmPreview = useMemo(
    () => (anon ? anonymizeAlarms(anon, alarmPreview, cidrs) : alarmPreview),
    [anon, alarmPreview, cidrs],
  )

  const openAudit = (section: AuditSectionId, mac?: string) => {
    setNotifOpen(false)
    const focusMac = mac && anon ? anon.fakeMAC(mac) : mac
    setAuditFocus((prev) => ({
      section,
      mac: focusMac,
      nonce: (prev?.nonce ?? 0) + 1,
    }))
    selectTab('audit')
  }

  const firstUnsnoozedOfflineMac = () => {
    const rows = audit?.offline.rows ?? []
    const hit = rows.find((r) => !isOfflineSnoozed(r.mac))
    return hit?.mac
  }

  useEffect(() => {
    if (!notifOpen) return
    const controller = new AbortController()
    dispatchAlarmNotif({ type: 'LOAD_START' })
    void (async () => {
      try {
        const r = await api('/v1/alarms', { signal: controller.signal })
        if (controller.signal.aborted) return
        if (!r.ok) throw new Error('Alarm read unavailable')
        const data = (await r.json()) as AlarmsView
        if (controller.signal.aborted) return
        if (!Number.isSafeInteger(data.active_alarm_count) || data.active_alarm_count < 0 || !Array.isArray(data.new_alarms)) throw new Error('Invalid alarm response')
        dispatchAlarmNotif({
          type: 'LOAD_SUCCESS',
          count: data.active_alarm_count,
          limited: alarmCountLimited(data.source, data.active_alarm_count ?? 0),
          preview: (data.new_alarms ?? []).slice(0, 5),
        })
      } catch {
        if (!controller.signal.aborted) {
          dispatchAlarmNotif({ type: 'LOAD_ERROR' })
        }
      }
    })()
    return () => {
      controller.abort()
    }
  }, [notifOpen])

  useEffect(() => {
    if (!notifOpen) return
    notifPanelRef.current?.focus()
    const onDoc = (e: MouseEvent) => {
      if (notifRef.current && !notifRef.current.contains(e.target as Node)) {
        setNotifOpen(false)
      }
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      setNotifOpen(false)
      notifButtonRef.current?.focus()
    }
    const onFocus = (e: FocusEvent) => {
      if (notifRef.current && !notifRef.current.contains(e.target as Node)) {
        setNotifOpen(false)
      }
    }
    document.addEventListener('mousedown', onDoc)
    document.addEventListener('keydown', onKey)
    document.addEventListener('focusin', onFocus)
    return () => {
      document.removeEventListener('mousedown', onDoc)
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('focusin', onFocus)
    }
  }, [notifOpen])

  const goDevicesLan = (uuid: string) => {
    const lan = uuidToNet.get(uuid)
    setStack([
      { kind: 'tab', tab: 'network' },
      { kind: 'lan', uuid, label: lan ? netLabel(lan) : uuid },
    ])
  }

  const goDevicesGroup = (
    id: string,
    tagType: 'group' | 'user' | 'device' = 'group',
  ) => {
    setStack([
      { kind: 'tab', tab: 'groups' },
      { kind: 'group', id, label: labelTag(id, tagType), tagType },
    ])
  }

  async function reloadHostTags(mac: string) {
    const res = await api(`/v1/fw-app/hosts/policy?mac=${encodeURIComponent(mac)}&refresh=1`, { cache: 'no-store' })
    const body = await res.json().catch(() => ({})) as { policy?: unknown }
    if (!res.ok || !isHostPolicy(body.policy, mac) || body.policy.known?.tags !== true) {
      throw new Error('Group membership is not reported. No change submitted; reload policy before editing.')
    }
    return body.policy
  }

  function updateHostTags(mac: string, tags: string[]) {
    setDevices((prev) => prev.map((d) => d.mac.toUpperCase() === mac.toUpperCase() ? { ...d, tag_ids: tags } : d))
  }

  async function reloadGroupMembership(mac: string) {
    const policy = await reloadHostTags(mac)
    updateHostTags(mac, policy.tags ?? [])
  }

  async function setHostTags(mac: string, groupId: string, member: boolean) {
    const before = await reloadHostTags(mac)
    const tags = member ? hostTagsAdd(before.tags ?? [], groupId) : hostTagsRemove(before.tags ?? [], groupId)
    const res = await api('/v1/fw-app/hosts/policy', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mac, baseline: before, tags }), cache: 'no-store',
    })
    const body = await res.json().catch(() => ({})) as { policy?: unknown }
    if (res.status === 409) throw new Error('Group policy changed; no change submitted. Reload policy before another edit.')
    if (!res.ok || !confirmsHostPolicy(body.policy, mac, { tags })) {
      throw new Error('Group update could not be confirmed. Reload policy before another edit.')
    }
    updateHostTags(mac, body.policy.tags ?? [])
  }

  const goDevicesSwitch = (info: { macs: string[]; switchMac: string; switchName: string }) => {
    const macs = info.macs.map((m) => m.toUpperCase())
    const label = info.switchName.trim() || info.switchMac
    setStack([
      { kind: 'tab', tab: 'topology' },
      { kind: 'topo-switch', mac: info.switchMac.toUpperCase(), label },
      { kind: 'ports', macs, label: 'Clients' },
    ])
  }

  const openDevice = (mac: string, label: string) => {
    setStack((s) => {
      const next = s.filter((f) => f.kind !== 'device')
      return pushFrame(next, { kind: 'device', mac: mac.toUpperCase(), label })
    })
  }

  const patchDeviceName = (mac: string, name: string) => {
    const key = mac.toUpperCase()
    setDevices((prev) =>
      prev.map((d) => (d.mac.toUpperCase() === key ? { ...d, name } : d)),
    )
    setStack((prev) => {
      const idx = prev.findIndex(
        (f) => f.kind === 'device' && f.mac.toUpperCase() === key,
      )
      if (idx < 0) return prev
      const frame = prev[idx]
      if (frame.kind !== 'device') return prev
      const next = [...prev]
      next[idx] = { ...frame, label: name }
      return next
    })
  }

  const patchDeviceTags = (mac: string, tagIds: string[]) => {
    const key = mac.toUpperCase()
    setDevices((prev) =>
      prev.map((d) => (d.mac.toUpperCase() === key ? { ...d, tag_ids: tagIds } : d)),
    )
  }

  const openRegion = (cc: string, label: string) => {
    setStack((s) => {
      const base = s.filter((f) => f.kind !== 'region' && f.kind !== 'device')
      const root = base[0]?.kind === 'tab' ? base : resetTab('metrics')
      return pushFrame(root, { kind: 'region', cc: cc.toUpperCase(), label })
    })
  }

  const tabLabel = (t: Tab) => NAV.find((n) => n.id === t)?.label ?? t

  const crumbs = stack.map((f, i) => ({
    label: crumbLabel(f, tabLabel),
    onClick: i < stack.length - 1 ? () => setStack(popTo(stack, i)) : undefined,
  }))

  const showDevicesTable =
    (tab === 'devices' && !selectedDeviceMac) ||
    !!findLast(stack, 'lan') ||
    !!findLast(stack, 'group') ||
    !!findLast(stack, 'ports')

  const deviceByMac = useMemo(() => {
    const m = new Map<string, Device>()
    for (const d of showDevices) m.set(d.mac.toUpperCase(), d)
    return m
  }, [showDevices])

  const wifiByMac = useMemo(() => {
    const m = new Map<string, (typeof showWireless extends null ? never : NonNullable<typeof showWireless>['clients'][number])>()
    for (const c of showWireless?.clients ?? []) m.set(c.mac.toUpperCase(), c)
    return m
  }, [showWireless?.clients])

  const selectedAp = selectedApMac
    ? showWireless?.aps.find((a) => a.mac.toUpperCase() === selectedApMac.toUpperCase())
    : undefined
  const selectedNet = selectedNetKey
    ? showWireless?.networks.find((n) => netKey(n) === selectedNetKey)
    : undefined
  const selectedDevice = selectedDeviceMac
    ? deviceFromCatalog(deviceByMac.get(selectedDeviceMac.toUpperCase()), wifiByMac.get(selectedDeviceMac.toUpperCase()))
    : null

  const topRegions = showDash?.top_regions
  const selectedRegion = useMemo(() => {
    if (!selectedRegionCc || !topRegions) return null
    const cc = selectedRegionCc.toUpperCase()
    return (
      topRegions.find(
        (r) => (r.country || r.id || '').toUpperCase() === cc,
      ) ?? null
    )
  }, [selectedRegionCc, topRegions])

  const topoViewWithSims = useMemo(() => {
    if (!debugOn) return topoView
    void simTick
    const demo = isTopoDemoOn() ? loadTopoDemo() ?? null : null
    const base = demo ?? topoView
    if (!base) {
      const sims = loadVRackSims().map((s) => s.sw)
      if (!sims.length) return null
      return mergeExtraSims({ host: 'debug', switches: sims, tree: [] })
    }
    return mergeExtraSims(base)
  }, [topoView, debugOn, simTick])

  const showTopo = useMemo(
    () => (anon && topoViewWithSims ? anonymizeTopo(anon, topoViewWithSims, cidrs) : topoViewWithSims),
    [anon, topoViewWithSims, cidrs],
  )

  const wanType = showBox?.wan_type ?? showTopo?.wan_type

  const portIndex = useMemo(
    () => indexDevicePorts(showTopo?.switches ?? []),
    [showTopo],
  )

  if (auth === 'checking') {
    return <div className="min-h-svh bg-background" />
  }
  if (auth === 'needed') {
    return (
      <LoginPage
        oidcEnabled={oidcEnabled}
        oidcName={oidcName}
        onAuthed={() => setAuth('ok')}
      />
    )
  }

  return (
    <div className="flex min-h-svh">
      <UpdateBanner />
      <DesktopNavigation tab={tab} debugOn={debugOn} anonOn={anonOn} settingsHealthy={settingsHealthy} selectTab={selectTab} onSettings={() => setSettingsOpen(null)} />

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex min-h-14 shrink-0 flex-wrap items-center justify-end gap-1 border-b bg-background/80 px-2 py-1 backdrop-blur-md sm:gap-3 sm:px-5">
          <MobileNavigation tab={tab} debugOn={debugOn} anonOn={anonOn} settingsHealthy={settingsHealthy} selectTab={selectTab} onSettings={() => setSettingsOpen(null)} />
          {tab === 'legacy' && legacyPage === 'devices' ? (
            <ViewToggle
              value={modes.devices}
              onChange={(m) => {
                setModes((prev) => ({ ...prev, devices: m }))
                saveViewMode('devices', m)
              }}
            />
          ) : MODE_TABS.includes(tab) ? (
            <ViewToggle value={modes[tab]} onChange={setMode} />
          ) : null}
          <button
            type="button"
            className="relative rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40"
            aria-label="Refresh from Firewalla"
            title={
              controlLanOk
                ? 'Pull live data from Firewalla control'
                : 'Pair Firewalla control (LAN OK) to refresh'
            }
            disabled={!controlLanOk || initRefreshing}
            onClick={() => void refreshFromControl()}
          >
            <RefreshCw className={cn('size-5', initRefreshing && 'animate-spin')} />
          </button>
          <div className="relative" ref={notifRef}>
            <button
              type="button"
              className="relative rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground"
              aria-label="Notifications"
              ref={notifButtonRef}
              aria-expanded={notifOpen}
              aria-controls={notifOpen ? 'notification-panel' : undefined}
              aria-haspopup="dialog"
              onClick={() => setNotifOpen((o) => !o)}
            >
              <Bell className="size-5" />
              {bellCount > 0 ? (
                <span className="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-600 px-1 text-[10px] font-medium text-white">
                  {bellCount > 99 ? '99+' : bellCount}
                </span>
              ) : null}
            </button>
            {notifOpen ? (
              <div
                id="notification-panel"
                ref={notifPanelRef}
                role="dialog"
                aria-labelledby="notification-heading"
                tabIndex={-1}
                className="absolute right-0 top-full z-30 mt-1 max-h-[calc(100dvh-5rem)] w-96 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-md border bg-background shadow-md focus-visible:outline-2 focus-visible:outline-ring"
              >
                <div className="flex items-center justify-between border-b px-3 py-2">
                  <span id="notification-heading" className="text-sm font-medium">Notifications</span>
                  {bellCount > 0 ? (
                    <span className="font-mono text-xs tabular-nums text-muted-foreground">{formatAlarmCount(bellCount, alarmNotifFromApi && alarmNotifLimited)}</span>
                  ) : null}
                </div>
                {alarmNotifFailed ? <p role="status" className="border-b px-3 py-2 text-sm text-muted-foreground">Alarm reads are unavailable. {alarmNotifFromApi ? 'Showing the previous alarm count and any loaded preview.' : dashboard?.alarm_count != null ? 'Showing the dashboard alarm count; preview unavailable.' : 'The active alarm count is unknown.'}</p> : null}
                {bellCount > 0 ? (
                  <div>
                    {alarmBellCount > 0 ? (
                      <div className="border-b py-1">
                        <div className="flex items-center justify-between px-3 py-1.5">
                          <span className="text-xs font-medium text-muted-foreground">Alarms</span>
                          <span className="font-mono text-xs tabular-nums text-muted-foreground">
                            {formatAlarmCount(alarmBellCount, alarmNotifFromApi && alarmNotifLimited)}
                          </span>
                        </div>
                        <div className="px-1">
                          {(alarmNotifLoading || alarmNotifFailed) && alarmPreview.length === 0 ? (
                            <p className="px-1 py-2 text-sm text-muted-foreground">{alarmNotifLoading ? 'Loading…' : 'Alarm preview unavailable.'}</p>
                          ) : (
                            <AlarmInboxList
                              alarms={showAlarmPreview}
                              activeCount={alarmBellCount}
                              nowMs={nowMs + (anon?.offsetSec ?? 0) * 1000}
                              controlLanOk={controlLanOk}
                              compact
                            />
                          )}
                        </div>
                        <button
                          type="button"
                          className="flex w-full px-3 py-2.5 text-left text-sm hover:bg-muted"
                          onClick={() => {
                            setNotifOpen(false)
                            selectTab('alarms')
                          }}
                        >
                          Open Alarms
                        </button>
                      </div>
                    ) : null}
                    {notifCount > 0 ? (
                      <div className="py-1">
                        <div className="px-3 py-1.5 text-xs font-medium text-muted-foreground">Audit</div>
                        {names > 0 ? (
                          <button
                            type="button"
                            className="flex w-full px-3 py-2.5 text-left text-sm hover:bg-muted"
                            onClick={() => openAudit('names')}
                          >
                            {names} {names === 1 ? 'name' : 'names'} to review
                          </button>
                        ) : null}
                        {vlan > 0 ? (
                          <button
                            type="button"
                            className="flex w-full px-3 py-2.5 text-left text-sm hover:bg-muted"
                            onClick={() => openAudit('vlan')}
                          >
                            {vlan} VLAN {vlan === 1 ? 'mismatch' : 'mismatches'}
                          </button>
                        ) : null}
                        {stp > 0 ? (
                          <button
                            type="button"
                            className="flex w-full px-3 py-2.5 text-left text-sm hover:bg-muted"
                            onClick={() => openAudit('stp')}
                          >
                            {stp} STP
                          </button>
                        ) : null}
                        {offline > 0 ? (
                          <button
                            type="button"
                            className="flex w-full px-3 py-2.5 text-left text-sm hover:bg-muted"
                            onClick={() => openAudit('offline', firstUnsnoozedOfflineMac())}
                          >
                            {offline} offline
                          </button>
                        ) : null}
                        {pending > 0 ? (
                          <button
                            type="button"
                            className="flex w-full px-3 py-2.5 text-left text-sm hover:bg-muted"
                            onClick={() => openAudit('pending')}
                          >
                            {pending} pending
                          </button>
                        ) : null}
                      </div>
                    ) : null}
                  </div>
                ) : alarmNotifLoading ? (
                  <div className="px-3 py-2.5 text-sm text-muted-foreground">Loading…</div>
                ) : (
                  <div className="px-3 py-2.5 text-sm text-muted-foreground">{alarmNotifLoading ? 'Loading alarms…' : alarmNotifFailed ? 'No audit notifications. Alarm status unavailable.' : 'No notifications'}</div>
                )}
                <div className="border-t">
                  <button
                    type="button"
                    className="flex w-full px-3 py-2.5 text-left text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
                    onClick={() => {
                      setNotifOpen(false)
                      selectTab('audit')
                    }}
                  >
                    Open Audit
                  </button>
                </div>
              </div>
            ) : null}
          </div>
        </header>

        <div ref={contentRef} className="relative min-h-0 min-w-0 flex-1 overflow-x-auto">
        {initRefreshing ? (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-background/70 backdrop-blur-[2px]">
            <div className="flex items-center gap-2 rounded-md border bg-background px-4 py-3 text-sm text-muted-foreground shadow-sm">
              <RefreshCw className="size-4 animate-spin" />
              Refreshing from Firewalla…
            </div>
          </div>
        ) : null}
        <main
          className={cn(
            'mx-auto w-full px-5 py-5',
            tab === 'topology' ? 'min-w-full' : 'max-w-[1480px]',
          )}
        >
          <HostPolicySafetyContext.Provider value={[hostPolicyLocks, setHostPolicyLocks]}>
          <NavigationViewStateContext.Provider key={navigationViewKey} value={navigationViewState}>
          {error && <p className="mb-4 text-sm text-destructive">{error}</p>}

          {stack.length > 1 ? (
            <div className="mb-4">
              <Breadcrumb items={crumbs} />
            </div>
          ) : null}

          <RouteBoundary key={navigationViewKey}>
          <Suspense fallback={<ContentSkeleton label="Loading…" variant={['metrics', 'inventory', 'topology'].includes(tab) ? 'cards' : 'rows'} />}>
          {bootstrapLoading && (stack.length > 1 || ['metrics', 'inventory', 'devices', 'groups', 'wireless', 'audit', 'topology'].includes(tab)) ? (
            <ContentSkeleton label="Loading…" variant={['metrics', 'inventory', 'topology'].includes(tab) ? 'cards' : 'rows'} />
          ) : findLast(stack, 'settings-module') ? (
            <SettingsTab openModule="unifi-sync" onOpenModule={(id) => { if (id == null) setStack((frames) => frames.slice(0, -1)) }} />
          ) : stack[stack.length - 1]!.kind === 'scan-result' ? (
            <PassiveScanResultDetail id={findLast(stack, 'scan-result')!.id} devices={devices} anon={anon} timeZone={showBox?.timezone} onDevice={openDevice} />
          ) : stack[stack.length - 1]!.kind === 'dns-create' ? (
            <DNSRecordCreate anon={anon} onCreated={id => setStack(frames => [...frames.slice(0, -1), { kind: 'dns-record', id, label: 'Created DNS rule' }])} />
          ) : stack[stack.length - 1]!.kind === 'queue-create' ? (
            <QueueRuleCreate anon={anon} onCreated={id => setStack(frames => [...frames.slice(0, -1), { kind: 'queue-rule', id, label: 'Created queue rule' }])} />
          ) : stack[stack.length - 1]!.kind === 'category-config' ? (
            <CategoryRuleEditor id={findLast(stack, 'category-config')!.id} anon={anon} timeZone={showBox?.timezone} />
          ) : stack[stack.length - 1]!.kind === 'category-controls' ? (
            <CategoryControls anon={anon} returnRuleID={categoryReturnRuleID} onReturnFocused={() => setCategoryReturnRuleID('')} onCreate={() => setStack(frames => pushFrame(frames, { kind: 'app-block-create', label: 'Add app block' }))} onEdit={id => setStack(frames => pushFrame(frames, { kind: 'category-config', id, label: 'Category metadata' }))} onRule={id => setStack(frames => pushFrame(frames, { kind: 'category-rule', id, label: 'Category rule' }))} />
          ) : stack[stack.length - 1]!.kind === 'app-block-create' ? (
            <AppBlockCreate anon={anon} onCancel={() => setStack(frames => frames.slice(0, -1))} onRule={id => setStack(frames => pushFrame(frames, { kind: 'category-rule', id, label: 'Category rule' }))} />
          ) : stack[stack.length - 1]!.kind === 'category-rule' ? (
            <RulesTab mode={modes.rules} devices={showDevices} tags={showTags} labelTag={labelTag} focusedRuleId={findLast(stack, 'category-rule')!.id} onCloseFocusedRule={() => { const id = findLast(stack, 'category-rule')!.id; if (stack[stack.length - 2]?.kind === 'category-controls') setCategoryReturnRuleID(id); setStack(frames => frames.slice(0, -1)); requestAnimationFrame(() => document.querySelector<HTMLButtonElement>('[data-app-created-rule-trigger]')?.focus()) }} onOpenControl={() => { setSettingsOpen('fw-app'); selectTab('settings') }} />
          ) : stack[stack.length - 1]!.kind === 'region-controls' ? (
            <RegionControls anon={anon} onRules={() => selectTab('rules')} />
          ) : stack[stack.length - 1]!.kind === 'protection-scopes' || stack[stack.length - 1]!.kind === 'protection-scope' ? (
            <ProtectionScopesEditor anon={anon} service={stack[stack.length - 1]!.kind === 'protection-scopes' ? findLast(stack, 'protection-scopes')!.service : findLast(stack, 'protection-scope')!.service}
              selected={stack[stack.length - 1]!.kind === 'protection-scope' ? findLast(stack, 'protection-scope') : undefined}
              onSelect={selection => setStack(frames => pushFrame(frames, { kind: 'protection-scope', ...selection, label: 'Scope override' }))}
              onBack={() => setStack(frames => frames.slice(0, -1))} />
          ) : findLast(stack, 'device-flows') && ['device-flows', 'flow'].includes(stack[stack.length - 1]!.kind) ? (
            <FlowsTab anon={anon} timeZone={showBox?.timezone} devices={devices}
              initialDevice={findLast(stack, 'device-flows')!.mac}
              selected={stack[stack.length - 1]!.kind === 'flow' ? findLast(stack, 'flow') : undefined}
              onOpen={selection => setStack(frames => pushFrame(frames, { kind: 'flow', ...selection, label: 'Flow observation' }))} />
          ) : selectedDevice ? (
            <DeviceDetail
              timeZone={showBox?.timezone}
              trafficSource={devicesProv.source}
              writesAllowed={!anonOn}
              device={selectedDevice}
              policyInputs={<DevicePolicyInputs device={devices.find(entry => entry.mac.toUpperCase() === selectedDeviceMac!.toUpperCase()) ?? { mac: '' }} anon={anon} timeZone={showBox?.timezone} catalogStale={devicesProv.stale} onOpenScope={selection => setStack(frames => pushFrame(frames, { kind: 'protection-scope', ...selection, label: 'Policy input scope' }))} />}
              onOpenFlows={() => setStack(frames => pushFrame(frames, { kind: 'device-flows', mac: selectedDeviceMac!, label: 'Device flows' }))}
              onOpenProtectionScope={service => setStack(frames => pushFrame(frames, { kind: 'protection-scope', service, scopeKind: 'device', id: selectedDeviceMac!.toUpperCase(), label: service === 'adblock' ? 'Ad Block override' : 'Safe Search override' }))}
              nowMs={showNowMs}
              lan={
                selectedDevice.intf_uuid
                  ? uuidToNet.get(selectedDevice.intf_uuid)
                  : undefined
              }
              port={portIndex.get(selectedDevice.mac.toUpperCase())}
              groupLabel={groupNameFor(selectedDevice, labelTag)}
              tags={showTags}
              labelTag={labelTag}
              unifi={unifiMod}
              domainSuffix={showBox?.local_domain_suffix}
              onRenamed={patchDeviceName}
              onDNSUpdated={(mac, hostname) => {
                const key = mac.toUpperCase()
                setDevices((prev) =>
                  prev.map((d) =>
                    d.mac.toUpperCase() === key ? { ...d, local_domain: hostname || undefined } : d,
                  ),
                )
              }}
              onGroupUpdated={patchDeviceTags}
            />
          ) : selectedDeviceMac ? (
            <p role="status" className="text-sm text-muted-foreground">Device details unavailable.</p>
          ) : selectedRegion && tab === 'metrics' ? (
            <RegionDetail
              region={selectedRegion}
              onSelectDevice={(mac, label) => openDevice(mac, label)}
            />
          ) : tab === 'wireless' && selectedAp ? (
            <WirelessAPDetail ap={selectedAp} />
          ) : tab === 'wireless' && selectedNet ? (
            <WirelessNetworkDetail
              network={selectedNet}
              clients={showWireless?.clients ?? []}
              onSelectClient={(c) => openDevice(c.mac, clientLabel(c))}
            />
          ) : showDevicesTable ? (
            <DevicesTab
              writesAllowed={!anonOn}
              devices={showDevices}
              source={devicesProv.source}
              stale={devicesProv.stale}
              reason={devicesProv.reason}
              groupFilter={groupFilter}
              lanFilter={lanFilter}
              switchMacs={switchMacs}
              switches={showTopo?.switches ?? []}
              query={query}
              nowMs={showNowMs}
              uuidToNet={uuidToNet}
              tags={showTags}
              groupByHint={
                switchMacs.length > 0 &&
                isWholeSwitchFilter(switchMacs, showTopo?.switches ?? [])
                  ? 'port'
                  : undefined
              }
              onGroup={(id, tagType = 'group') => {
                if (!id) {
                  setStack(resetTab(tab === 'groups' ? 'groups' : 'devices'))
                  return
                }
                setStack([
                  { kind: 'tab', tab: tab === 'groups' ? 'groups' : 'devices' },
                  { kind: 'group', id, label: labelTag(id, tagType), tagType },
                ])
              }}
              onLan={(uuid) => {
                if (!uuid) {
                  setStack(resetTab(tab === 'network' ? 'network' : 'devices'))
                  return
                }
                goDevicesLan(uuid)
              }}
              onSwitchMacs={(macs) => {
                if (!macs.length) {
                  setStack(resetTab(tab === 'topology' ? 'topology' : 'devices'))
                  return
                }
                const sw = findLast(stack, 'topo-switch')
                if (sw) {
                  setStack([
                    { kind: 'tab', tab: 'topology' },
                    sw,
                    { kind: 'ports', macs: macs.map((m) => m.toUpperCase()), label: 'Clients' },
                  ])
                  return
                }
                setStack([
                  { kind: 'tab', tab: tab === 'topology' ? 'topology' : 'devices' },
                  { kind: 'ports', macs: macs.map((m) => m.toUpperCase()), label: 'Clients' },
                ])
              }}
              onQuery={setQuery}
              labelTag={labelTag}
              onSelectDevice={(d) => openDevice(d.mac, preferredName(d))}
              groupTagType={groupTagType}
              onRenamed={patchDeviceName}
              onGroupUpdated={patchDeviceTags}
            />
          ) : (
            <>
          {tab === 'metrics' && findLast(stack, 'usage-plan') && <UsagePlanEditor anon={anon} />}
          {tab === 'metrics' && findLast(stack, 'usage') && !findLast(stack, 'usage-plan') && <UsageDetail anon={anon} timeZone={showBox?.timezone} onPlan={() => setStack(frames => pushFrame(frames, { kind: 'usage-plan', label: 'Billing plan' }))} />}
          {tab === 'metrics' && !findLast(stack, 'usage') && (
            <MetricsTab
              nowMs={showNowMs}
              liveInitial={view}
              liveNetwork={showNetwork}
              latest={showView}
              persist={persist}
              dashboard={showDash}
              agentOnline={agentOnline}
              deviceCount={showDevices.length}
              ruleCount={policies.length}
              onOpenDevices={() => selectTab('devices')}
              onOpenRules={() => selectTab('rules')}
              onOpenAlarms={() => selectTab('alarms')}
              onOpenUsage={() => setStack(frames => pushFrame(frames, { kind: 'usage', label: 'WAN data usage' }))}
              onSelectDevice={(mac, label) => openDevice(mac, label)}
              onSelectRegion={(cc, label) => openRegion(cc, label)}
              onDashboard={setDashboard}
            />
          )}

          {tab === 'alarms' && !findLast(stack, 'alarm-archive') && (
            <AlarmsTab
              retainedCapture={alarmCaptures.active}
              onCaptured={rememberAlarmCapture}
              timeZone={showBox?.timezone}
              nowMs={showNowMs}
              selectedAid={findLast(stack, 'alarm')?.aid}
              selectedRetained={findLast(stack, 'alarm')?.source === 'retained'}
              onSelectAlarm={(alarm, source) => setStack((frames) => pushFrame(frames, { kind: 'alarm', aid: alarm.aid, label: alarmTypeLabel(alarm.type), ...(source ? { source } : {}) }))}
              onSelectDevice={openDevice}
              controlLanOk={controlLanOk}
              onAlarmCount={onAlarmCount}
              onArchive={() => setStack(frames => pushFrame(frames, { kind: 'alarm-archive', label: 'Archived alarms' }))}
              anon={anon}
              cidrs={cidrs}
            />
          )}
          {tab === 'alarms' && findLast(stack, 'alarm-archive') && <AlarmArchive retainedCapture={alarmCaptures.archived} onCaptured={rememberAlarmCapture} anon={anon} cidrs={cidrs} timeZone={showBox?.timezone} nowMs={showNowMs} selectedAid={findLast(stack, 'archived-alarm')?.aid} selectedRetained={findLast(stack, 'archived-alarm')?.source === 'retained'} onAlarm={(alarm, source) => setStack(frames => pushFrame(frames, { kind: 'archived-alarm', aid: alarm.aid, label: 'Archived alarm', ...(source ? { source } : {}) }))} onDevice={openDevice} />}

          {tab === 'inventory' && (
            <InventoryTab
              box={showBox}
              source={boxProv.source}
              stale={boxProv.stale}
              reason={boxProv.reason}
              unifi={unifiMod}
              console={showUnifi}
              devices={showDevices}
              network={showNetwork}
              switches={showTopo?.switches ?? []}
              policies={showPolicies}
            />
          )}

          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'services' && <NetworkServicesDetail timeZone={showBox?.timezone} anon={anon} onFeatures={() => { selectTab('settings'); setSettingsOpen('features-dns') }} onResolvers={() => setStack(frames => pushFrame(frames, { kind: 'network-detail', section: 'doh-resolvers', label: 'DoH resolvers' }))} onRecords={() => setStack(frames => pushFrame(frames, { kind: 'network-detail', section: 'dns-records', label: 'Custom DNS records' }))} />}
          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'dns-records' && <DNSRecordsEditor anon={anon} selectedID={findLast(stack, 'dns-record')?.id} onCreate={() => setStack(frames => pushFrame(frames, { kind: 'dns-create', label: 'Create DNS rule' }))} onSelect={id => setStack(frames => pushFrame(frames, { kind: 'dns-record', id, label: 'DNS record' }))} onBack={() => setStack(frames => frames.slice(0, -1))} />}
          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'doh-resolvers' && <DoHResolverEditor anon={anon} />}
          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'ddns' && <DDNSDetail timeZone={showBox?.timezone} anon={anon} onEdit={() => setStack(frames => pushFrame(frames, { kind: 'network-detail', section: 'ddns-editor', label: 'DDNS configuration' }))} />}
          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'ddns-editor' && <DDNSConfigEditor anon={anon} />}
          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'queue' && !findLast(stack, 'queue-rule') && <ProtectionWorkspace section="queue" anon={anon} timeZone={showBox?.timezone} onRules={() => selectTab('rules')} onEditQueue={() => setStack(frames => pushFrame(frames, { kind: 'network-detail', section: 'queue-editor', label: 'Queue configuration' }))} onEditQueueRule={id => setStack(frames => pushFrame(frames, { kind: 'queue-rule', id, label: 'Queue rule' }))} onCreateQueue={() => setStack(frames => pushFrame(frames, { kind: 'queue-create', label: 'Create queue rule' }))} />}
          {findLast(stack, 'queue-rule') && <QueueRuleEditor id={findLast(stack, 'queue-rule')!.id} anon={anon} timeZone={showBox?.timezone} />}
          {tab === 'network' && findLast(stack, 'network-detail')?.section === 'queue-editor' && <QueueConfigEditor anon={anon} />}
          {tab === 'network' && !findLast(stack, 'network-detail') && (
            <NetworkTab
              network={showNetwork}
              networkState={networkState}
              routerPorts={reportedRouterPorts(showView?.snapshot.ifaces, showBox?.model ?? showTopo?.box?.model)}
              wanType={wanType}
              anon={anon}
              refreshKey={nowMs}
              features={networkExtras.features}
              extrasProvenance={networkExtras.extras_provenance}
              wanTest={networkExtras.wan_test}
              virtWans={showVirtWans}
              nowMs={nowMs}
              onSelectLan={goDevicesLan}
              onOpenSettings={section => setStack(frames => pushFrame(frames, { kind: 'network-detail', section, label: section === 'services' ? 'Services' : section === 'queue' ? 'Smart Queue' : 'DDNS' }))}
            />
          )}

          {tab === 'legacy' && debugOn && (
            <LegacyTab
              latest={showView}
              history={showHistory}
              network={showNetwork}
              persist={persist}
              chartRange={chartRange}
              onChartRange={setChartRange}
              page={legacyPage}
              onPage={setLegacyPage}
              deviceMode={modes.devices}
              devices={showDevices}
              filteredDevices={filteredDevices}
              groupTags={groupTags}
              uuidToNet={uuidToNet}
              seenId={seenId}
              groupFilter={groupFilter}
              lanFilter={lanFilter}
              query={query}
              nowMs={showNowMs}
              onSeen={setSeenId}
              onGroup={(id) =>
                setStack(
                  id
                    ? [
                        { kind: 'tab', tab: 'legacy' },
                        { kind: 'group', id, label: labelTag(id, 'group'), tagType: 'group' },
                      ]
                    : resetTab('legacy'),
                )
              }
              onLan={(uuid) =>
                setStack(
                  uuid
                    ? [
                        { kind: 'tab', tab: 'legacy' },
                        {
                          kind: 'lan',
                          uuid,
                          label: uuidToNet.get(uuid) ? netLabel(uuidToNet.get(uuid)!) : uuid,
                        },
                      ]
                    : resetTab('legacy'),
                )
              }
              onQuery={setQuery}
              labelTag={labelTag}
              onSelectLan={goDevicesLan}
              host={showInvMeta.host}
              ts={showInvMeta.ts}
            />
          )}

          {tab === 'topology' && (
            <TopologyTab
              timeZone={showBox?.timezone}
              view={showTopo}
              network={showNetwork}
              ifaces={showView?.snapshot.ifaces}
              devices={showDevices}
              focusMac={findLast(stack, 'topo-switch')?.mac}
              onOpenSwitchClients={goDevicesSwitch}
              onSelectLan={goDevicesLan}
              onSelectDevice={(mac, label) => openDevice(mac, label)}
            />
          )}

          {tab === 'wireless' && (
            <WirelessTab
              wireless={showWireless}
              unifi={unifiMod}
              mode={wirelessMode}
              onMode={(m) => {
                setWirelessMode(m)
                setStack(resetTab('wireless'))
              }}
              onSelectAp={(ap) =>
                setStack([
                  { kind: 'tab', tab: 'wireless' },
                  { kind: 'ap', mac: ap.mac, label: apLabel(ap) },
                ])
              }
              onSelectNet={(n) =>
                setStack([
                  { kind: 'tab', tab: 'wireless' },
                  { kind: 'ssid', key: netKey(n), label: n.name },
                ])
              }
              onSelectClient={(c) => {
                setWirelessMode('clients')
                setStack([
                  { kind: 'tab', tab: 'wireless' },
                  { kind: 'device', mac: c.mac.toUpperCase(), label: clientLabel(c) },
                ])
              }}
            />
          )}

          {tab === 'audit' && (
            <AuditTab
              data={showAudit}
              focus={auditFocus}
              onSnoozeChange={() => setSnoozeRev((n) => n + 1)}
              onName={() => setStack((frames) => pushFrame(frames, { kind: 'settings-module', module: 'unifi-sync', label: 'UniFi' }))}
              onVlan={(row) => openDevice(row.mac, row.name || row.mac)}
              onStp={(row) => setStack([
                { kind: 'tab', tab: 'topology' },
                { kind: 'topo-switch', mac: row.mac.toUpperCase(), label: row.name || row.mac },
              ])}
              onUnknown={(row) => openDevice(row.mac, row.name || row.mac)}
              onOffline={(row) => setStack([
                { kind: 'tab', tab: 'topology' },
                { kind: 'topo-switch', mac: row.mac.toUpperCase(), label: row.name || row.mac },
              ])}
              onPending={() => setStack((frames) => pushFrame(frames, { kind: 'settings-module', module: 'unifi-sync', label: 'UniFi' }))}
            />
          )}

          {tab === 'history' && <HistoryTab timeZone={showBox?.timezone} />}
          {tab === 'protection' && (findLast(stack, 'network-detail')?.section === 'safe-search-editor' ? <SafeSearchConfigEditor anon={anon} /> : findLast(stack, 'network-detail')?.section === 'adblock-editor' ? <AdBlockConfigEditor anon={anon} /> : <ProtectionWorkspace onScanResult={id => setStack(frames => pushFrame(frames, { kind: 'scan-result', id, label: 'Scan result' }))} anon={anon} timeZone={showBox?.timezone} devices={showDevices} scanDevices={devices} deviceCatalogAvailable={!!devicesProv.source && devicesProv.source !== 'empty'} deviceCatalogStale={devicesProv.stale} onDevice={openDevice} onRules={() => selectTab('rules')} onEditSafeSearch={() => setStack(frames => pushFrame(frames, { kind: 'network-detail', section: 'safe-search-editor', label: 'Safe Search preferences' }))} onEditAdBlock={() => setStack(frames => pushFrame(frames, { kind: 'network-detail', section: 'adblock-editor', label: 'Ad Block filter mode' }))} onScopes={service => setStack(frames => pushFrame(frames, { kind: 'protection-scopes', service, label: service === 'adblock' ? 'Ad Block scopes' : 'Safe Search scopes' }))} onRegions={() => setStack(frames => pushFrame(frames, { kind: 'region-controls', label: 'Region rules' }))} onCategories={() => setStack(frames => pushFrame(frames, { kind: 'category-controls', label: 'Category rules' }))} />)}
          {tab === 'flows' && <FlowsTab anon={anon} timeZone={showBox?.timezone} devices={devices} selected={findLast(stack, 'flow')}
            onOpen={selection => setStack(frames => pushFrame(frames, { kind: 'flow', ...selection, label: 'Flow observation' }))}
            onDevice={openDevice} />}
          {tab === 'events' && <EventsTab anon={anon} timeZone={showBox?.timezone} selected={findLast(stack, 'upstream-event')}
            onOpen={(id, source, begin, end) => setStack((frames) => pushFrame(frames, { kind: 'upstream-event', id, source, begin, end, label: 'Event' }))}
            onHistory={() => selectTab('history')} onAgent={() => { selectTab('settings'); setSettingsOpen('firewalla') }} />}

          {tab === 'logs' && <LogsTab />}

          {tab === 'devices' && (
            <DevicesTab
              writesAllowed={!anonOn}
              devices={showDevices}
              source={devicesProv.source}
              stale={devicesProv.stale}
              reason={devicesProv.reason}
              groupFilter={groupFilter}
              lanFilter={lanFilter}
              switchMacs={switchMacs}
              switches={showTopo?.switches ?? []}
              query={query}
              nowMs={showNowMs}
              uuidToNet={uuidToNet}
              tags={showTags}
              groupByHint={
                switchMacs.length > 0 &&
                isWholeSwitchFilter(switchMacs, showTopo?.switches ?? [])
                  ? 'port'
                  : undefined
              }
              onGroup={(id, tagType = 'group') =>
                setStack(
                  id
                    ? [
                        { kind: 'tab', tab: 'devices' },
                        { kind: 'group', id, label: labelTag(id, tagType), tagType },
                      ]
                    : resetTab('devices'),
                )
              }
              groupTagType={groupTagType}
              onLan={(uuid) =>
                setStack(
                  uuid
                    ? [
                        { kind: 'tab', tab: 'devices' },
                        {
                          kind: 'lan',
                          uuid,
                          label: uuidToNet.get(uuid) ? netLabel(uuidToNet.get(uuid)!) : uuid,
                        },
                      ]
                    : resetTab('devices'),
                )
              }
              onSwitchMacs={(macs) =>
                setStack(
                  macs.length
                    ? [
                        { kind: 'tab', tab: 'devices' },
                        { kind: 'ports', macs, label: 'Clients' },
                      ]
                    : resetTab('devices'),
                )
              }
              onQuery={setQuery}
              labelTag={labelTag}
              onSelectDevice={(d) => openDevice(d.mac, preferredName(d))}
              onRenamed={patchDeviceName}
              onGroupUpdated={patchDeviceTags}
            />
          )}

          {tab === 'rules' && !findLast(stack, 'queue-rule') && (
            <RulesTab
              mode={modes.rules}
              devices={showDevices}
              tags={showTags}
              labelTag={labelTag}
              onEditQueueRule={id => setStack(frames => pushFrame(frames, { kind: 'queue-rule', id, label: 'Queue rule' }))}
              onOpenControl={() => {
                setSettingsOpen('fw-app')
                selectTab('settings')
              }}
            />
          )}

          {tab === 'settings' && (
            <SettingsTab
              timeZone={showBox?.timezone}
              openModule={settingsOpen}
              onOpenModule={setSettingsOpen}
              onModulesChange={(modules) => {
                setUnifiMod(modules.find((m) => m.id === 'unifi-sync') ?? null)
                setTPLinkMod(modules.find((m) => m.id === 'tplink-sync') ?? null)
              }}
            />
          )}

          {tab === 'debug' && debugOn ? (
            <DebugTab
              switches={showTopo?.switches ?? topoViewWithSims?.switches ?? []}
              onSimsChange={() => setSimTick((n) => n + 1)}
              onOpenTopology={() => selectTab('topology')}
            />
          ) : null}

          {tab === 'groups' && (
            <GroupsTab
              groups={groups}
              devices={showDevices}
              canEditGroupMembers={!anonOn && controlLanOk && !!tagCaps['host.group']}
              canCreateTag={!!tagCaps['tag.create']}
              canRenameTag={!!tagCaps['tag.rename']}
              canDeleteTag={!!tagCaps['tag.delete']}
              {...(!anonOn && controlLanOk && tagCaps['host.group']
                ? { onSetHostTags: setHostTags, onReloadHostPolicy: reloadGroupMembership }
                : {})}
              onViewInDevices={goDevicesGroup}
            />
          )}
            </>
          )}
          </Suspense>
          </RouteBoundary>
          </NavigationViewStateContext.Provider>
          </HostPolicySafetyContext.Provider>
        </main>
        </div>
      </div>
    </div>
  )
}

export default App
