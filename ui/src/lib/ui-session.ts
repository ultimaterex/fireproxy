import { NAV } from './navigation-items'
import { CHART_RANGES, SEEN_OPTIONS, type ChartRange, type SeenId } from './types'
import type { NavFrame, WirelessMode } from './nav'
import type { NavigationViewState } from './navigation-view-state'

const KEY = 'fp-ui-session-v1'
type UiSession = {
  hostPolicyLocks: Record<string, boolean>
  stack: NavFrame[]
  query: string
  wirelessMode: WirelessMode
  settingsOpen: string | null
  seenId: SeenId
  chartRange: ChartRange
  viewStates: Map<string, NavigationViewState>
}

export function encodeUiSession(value: unknown): string {
  return JSON.stringify(value, (_key, item) => item instanceof Map ? { __fp: 'map', entries: [...item] }
    : item instanceof Set ? { __fp: 'set', entries: [...item] } : item)
}

export function decodeUiSession(raw: string): unknown {
  if (raw.length > 512_000) throw new Error('UI session too large')
  return JSON.parse(raw, (_key, item) => {
    if (item?.__fp === 'map') {
      if (!Array.isArray(item.entries) || item.entries.length > 1000
        || !item.entries.every((entry: unknown) => Array.isArray(entry) && entry.length === 2 && typeof entry[0] === 'string')) throw new Error('Invalid UI cache')
      return new Map(item.entries)
    }
    if (item?.__fp === 'set') {
      if (!Array.isArray(item.entries) || item.entries.length > 1000 || !item.entries.every((entry: unknown) => typeof entry === 'string')) throw new Error('Invalid UI selection')
      return new Set(item.entries)
    }
    return item
  })
}

function validFrame(value: unknown): value is NavFrame {
  if (!value || typeof value !== 'object') return false
  const frame = value as Record<string, unknown>
  const text = (field: string) => typeof frame[field] === 'string' && (frame[field] as string).length <= 2048
  if (frame.kind === 'tab') return typeof frame.tab === 'string' && [...NAV.map((item) => item.id), 'settings', 'debug', 'legacy'].includes(frame.tab)
  if (!text('label')) return false
  switch (frame.kind) {
    case 'alarm': return Number.isInteger(frame.aid) && Number(frame.aid) > 0 && (frame.source == null || frame.source === 'retained')
    case 'archived-alarm': return Number.isSafeInteger(frame.aid) && Number(frame.aid) > 0 && (frame.source == null || frame.source === 'retained')
    case 'alarm-archive': return true
    case 'scan-result': return text('id') && /^[a-f0-9]{64}$/.test(String(frame.id))
    case 'usage': return true
    case 'usage-plan': return true
    case 'dns-create': return true
    case 'queue-create': return true
    case 'region-controls': return true
    case 'category-controls': return true
    case 'app-block-create': return true
    case 'category-rule': return text('id') && /^[0-9]{1,20}$/.test(String(frame.id))
    case 'category-config':
    case 'queue-rule': return text('id') && /^[0-9]{1,20}$/.test(String(frame.id))
    case 'dns-record': return text('id') && /^[0-9]{1,20}$/.test(String(frame.id))
    case 'protection-scopes': return ['adblock', 'safe_search'].includes(String(frame.service))
    case 'protection-scope': return ['adblock', 'safe_search'].includes(String(frame.service)) && text('id')
      && (frame.scopeKind === 'system' ? frame.id === '0.0.0.0' : frame.scopeKind === 'device' ? /^(?:[A-F0-9]{2}:){5}[A-F0-9]{2}$/.test(String(frame.id)) : ['tag', 'network'].includes(String(frame.scopeKind)) && /^[A-Za-z0-9._:-]{1,128}$/.test(String(frame.id)))
    case 'device-flows': return text('mac') && /^(?:[a-f0-9]{2}:){5}[a-f0-9]{2}$/i.test(String(frame.mac))
    case 'flow': return (frame.provider == null && frame.snapshotID == null || frame.provider === 'agent-snapshot' && text('snapshotID') && /^[a-f0-9]{32}$/.test(String(frame.snapshotID)))
      && text('id') && /^[a-f0-9]{64}$/.test(String(frame.id))
      && ['network', 'local'].includes(String(frame.scope)) && ['all', 'observed', 'blocked'].includes(String(frame.outcome))
      && text('device') && (!frame.device || /^(?:[a-f0-9]{2}:){5}[a-f0-9]{2}$/i.test(String(frame.device)))
      && Number.isSafeInteger(frame.begin) && Number.isSafeInteger(frame.end) && Number(frame.begin) > 0
      && Number(frame.end) > Number(frame.begin) && Number(frame.end) - Number(frame.begin) <= 31 * 86400000
    case 'network-detail': return ['services', 'ddns', 'queue', 'doh-resolvers', 'queue-editor', 'safe-search-editor', 'adblock-editor', 'ddns-editor', 'dns-records'].includes(String(frame.section))
    case 'upstream-event': return text('id') && /^[a-f0-9]{64}$/.test(String(frame.id))
      && ['system', 'activity'].includes(String(frame.source)) && Number.isSafeInteger(frame.begin) && Number.isSafeInteger(frame.end)
      && Number(frame.begin) > 0 && Number(frame.end) > Number(frame.begin) && Number(frame.end) - Number(frame.begin) <= 31 * 86400000
    case 'settings-module': return frame.module === 'unifi-sync'
    case 'lan': return text('uuid')
    case 'group': return text('id') && (frame.tagType == null || ['group', 'user', 'device'].includes(String(frame.tagType)))
    case 'ports': return Array.isArray(frame.macs) && frame.macs.length <= 1000 && frame.macs.every((mac) => typeof mac === 'string')
    case 'ap': case 'device': case 'topo-switch': return text('mac')
    case 'ssid': return text('key')
    case 'region': return text('cc')
    case 'topo-port': return text('mac') && text('port')
    case 'topo-box': return true
    case 'topo-gold': return Number.isInteger(frame.n) && Number(frame.n) > 0 && Number(frame.n) <= 64
    default: return false
  }
}

export function readUiSession(): UiSession {
  const defaults: UiSession = { stack: [{ kind: 'tab', tab: 'metrics' }], query: '', wirelessMode: 'radios', settingsOpen: null, seenId: '1w', chartRange: '6h', viewStates: new Map(), hostPolicyLocks: {} }
  try {
    const value = decodeUiSession(sessionStorage.getItem(KEY) ?? '{}') as Partial<UiSession> | null
    if (!value || typeof value !== 'object') return defaults
    if (Array.isArray(value.stack) && value.stack.length > 0 && value.stack.length <= 20
      && value.stack.every(validFrame) && value.stack[0].kind === 'tab' && value.stack.slice(1).every((frame) => frame.kind !== 'tab')) defaults.stack = value.stack
    if (typeof value.query === 'string' && value.query.length < 4096) defaults.query = value.query
    if (['radios', 'networks', 'clients'].includes(value.wirelessMode ?? '')) defaults.wirelessMode = value.wirelessMode!
    if (typeof value.settingsOpen === 'string' && value.settingsOpen.length < 128) defaults.settingsOpen = value.settingsOpen
    if (SEEN_OPTIONS.some((option) => option.id === value.seenId)) defaults.seenId = value.seenId!
    if (CHART_RANGES.some((option) => option.id === value.chartRange)) defaults.chartRange = value.chartRange!
    if (value.viewStates instanceof Map && value.viewStates.size <= 64) {
      defaults.viewStates = new Map([...value.viewStates].filter(([key, state]) => typeof key === 'string' && state instanceof Map))
    }

    const validMac = (mac: string) => /^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$/i.test(mac)
    const takeLocks = (locks: unknown) => {
      if (!locks || typeof locks !== 'object' || Array.isArray(locks)) return
      for (const [mac, locked] of Object.entries(locks)) {
        if (locked === true && validMac(mac)) defaults.hostPolicyLocks[mac] = true
      }
    }
    if (value.hostPolicyLocks != null) takeLocks(value.hostPolicyLocks)
    else {
      // Upgrade existing view-local safety state once. Navigation preferences
      // may be cleared on tab changes; uncertainty must survive that operation.
      for (const [key, state] of defaults.viewStates) {
        takeLocks(state.get('devices.policyLocks'))
        takeLocks(state.get('groups.policyLocks'))
        if (state.get('device.policyUncertain') === true) {
          try {
            const frames: unknown = JSON.parse(key)
            if (Array.isArray(frames)) for (const frame of frames) {
              if (frame?.kind === 'device' && typeof frame.mac === 'string' && validMac(frame.mac)) defaults.hostPolicyLocks[frame.mac] = true
            }
          } catch { /* Invalid origin cannot identify a device. */ }
        }
      }
    }
  } catch { /* Corrupt or unavailable storage must not block the UI. */ }
  return defaults
}

export function writeUiSession(value: UiSession): void {
  try { sessionStorage.setItem(KEY, encodeUiSession(value)) } catch { /* Storage may be unavailable. */ }
}
