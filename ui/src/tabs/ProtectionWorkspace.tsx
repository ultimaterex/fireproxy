import { BlockCapture } from '@/components/BlockCapture'
import { ScanScopeEditor } from '@/components/ScanScopeEditor'
import { ScanPolicyControls } from '@/components/ScanPolicyControls'
import { isProtectionEnvelope } from '@/lib/protection-read'
import { useEffect, useState, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { PassiveScanResults } from '@/components/PassiveScanResults'
import { ScanManagement } from '@/components/ScanManagement'
import { ScanScheduleEditor } from '@/components/ScanScheduleEditor'
import { StoredScanTaskInventory } from '@/components/StoredScanTaskInventory'
import type { PassiveScanTask } from '@/lib/passive-scan'
import { PassiveExternalScan, type ExternalScanView } from '@/components/PassiveExternalScan'
import { QueueRulesPanel } from '@/components/QueueRulesPanel'
import { DAPCatalogSummary } from '@/components/DAPCatalogSummary'
import { AdBlockStats, type AdBlockStatsView } from '@/components/AdBlockStats'
import type { Device } from '@/lib/types'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { eventDate } from '@/lib/upstream-events'
import type { ProtectionService } from '@/lib/protection-scopes'

export type ProtectionSection = 'queue' | 'controls' | 'adblock' | 'protect' | 'scan'
export type ProtectionView = {
  boot_complete?: boolean
  dap_state_events?: { reported: number; optimizing: number; learning: number; disabled: number; not_applicable: number; unknown: number; omitted: number }
  router_bridge_stp?: { ports: { interface: string; role?: string; state?: string }[]; omitted: number }
  recent_block_stats?: { omitted: number; buckets: { timestamp: number; duration: number; entries: { kind: string; devices?: number; destinations?: number; targets?: number; sample_records: number; samples?: { device: string; destination: string; target?: string; direction?: string; count?: number }[]; samples_omitted?: number }[] }[] }
  msp_reported?: { create?: number; ignore?: number; review?: number; fire_ai?: boolean; alarm_apply: { id: string; state: string }[] }
  protect_inputs?: { dns_runtime_enabled?: boolean; dns_strict_policy?: boolean; msp_association_reported?: boolean }
  adblock_stats?: AdBlockStatsView
  dap_runtime_enabled?: boolean
  external_scan?: ExternalScanView
  queue?: { enabled?: boolean; mode?: string; discipline?: string; default_rules?: boolean; dscp_override?: boolean; upload_mbps?: number; download_mbps?: number; reported_rules?: number; wans?: QueueWAN[]; wans_omitted?: number }
  controls: { id: string; label: string; runtime_enabled?: boolean; system_policy?: boolean }[]
  safe_search?: { id: string; mode?: string }[]
  adblock_mode?: string; family_mode?: string; active_protect_rules?: number
  country_rules?: { country: string; rule_id?: string }[]
  scan?: { last_completed?: number; latest?: PassiveScanTask }
}
type QueueWAN = { id: string; upload_enabled?: boolean; download_enabled?: boolean; upload_mbps?: number; download_mbps?: number }
export type ProtectionEnvelope = { status: { paired: boolean }; snapshot?: ProtectionView; refreshed_at?: string }

const SECTIONS: { id: ProtectionSection; label: string }[] = [{ id: 'controls', label: 'Controls' }, { id: 'adblock', label: 'Ad block' }, { id: 'protect', label: 'Protect' }, { id: 'scan', label: 'Scan results' }]
const TITLE: Record<ProtectionSection, string> = { queue: 'Smart Queue', controls: 'Controls', adblock: 'Ad block', protect: 'Protect', scan: 'Scan results' }
const status = (value?: boolean) => value == null ? 'Unknown' : value ? 'On' : 'Off'
const count = (value?: number) => value == null ? '—' : value.toLocaleString()
const rate = (value?: number) => value == null ? '—' : `${value.toLocaleString()} Mbps`
const mode = (value?: string) => value ? ({ adaptive: 'Adaptive', static: 'Static', fq_codel: 'FQ-CoDel', cake: 'CAKE', native: 'Native', cloud: 'Cloud', on: 'On', off: 'Off', strict: 'Strict', default: 'Default', moderate: 'Moderate', queued: 'Queued', scanning: 'Scanning', complete: 'Complete', stopped: 'Stopped' }[value] ?? 'Unknown') : 'Unknown'

export function ProtectionWorkspace({ section: fixedSection, anon = null, timeZone, onRules, onEditQueue, onCreateQueue, onEditSafeSearch, onEditAdBlock, onEditQueueRule, onScopes, onRegions, onCategories, onScanResult, devices = [], scanDevices, deviceCatalogAvailable = false, deviceCatalogStale = false, onDevice }: { section?: ProtectionSection; anon?: Anon | null; timeZone?: string; onRules?: () => void; onEditQueue?: () => void; onCreateQueue?: () => void; onEditSafeSearch?: () => void; onEditAdBlock?: () => void; onEditQueueRule?: (id: string) => void; onScopes?: (service: ProtectionService) => void; onRegions?: () => void; onCategories?: () => void; onScanResult?: (id: string) => void; devices?: Device[]; scanDevices?: Device[]; deviceCatalogAvailable?: boolean; deviceCatalogStale?: boolean; onDevice?: (mac: string, label: string) => void }) {
  const [queueRulesReady, setQueueRulesReady] = useState(false)
  const { container, remember, record } = useRecordReturnFocus<HTMLDivElement>('queue.returnFocus', fixedSection === 'queue', queueRulesReady)
  const heading = useRecordHeadingFocus(fixedSection === 'queue' && !record ? 'queue' : undefined)
  const [storedSection, setSection] = useNavigationViewState<ProtectionSection>('protection.section', 'controls')
  const section = fixedSection ?? (SECTIONS.some(item => item.id === storedSection) ? storedSection : 'controls')
  const [view, setView] = useState<ProtectionEnvelope | null>(null)
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [revision, setRevision] = useState(0)
  const { container: protectionContainer, remember: rememberProtection } = useRecordReturnFocus<HTMLDivElement>('protection.returnFocus', !fixedSection, !busy)
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      setBusy(true); setFailed(false); setUnsupported(false)
      try {
        const response = await api('/v1/fw-app/protection', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isProtectionEnvelope(next)) throw new Error('invalid protection response')
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [revision])
  const shownTime = view?.refreshed_at ? Date.parse(view.refreshed_at) / 1000 : undefined
  return <div ref={container}><div ref={protectionContainer} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={fixedSection === 'queue' ? -1 : undefined} className="text-lg font-semibold">{TITLE[section]}</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => setRevision(value => value + 1)}>Refresh</Button></div>
    {!fixedSection ? <div className="flex flex-wrap gap-1" role="group" aria-label="Protection sections">{SECTIONS.map(item => <Button key={item.id} size="sm" variant={section === item.id ? 'secondary' : 'ghost'} aria-pressed={section === item.id} onClick={() => setSection(item.id)}>{item.label}</Button>)}</div> : null}
    {fixedSection === 'queue' && onEditQueue ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="config" onClick={() => { remember('config'); onEditQueue() }}>Edit configuration</Button> : null}
    {fixedSection === 'queue' && onCreateQueue ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="create" onClick={() => { remember('create'); onCreateQueue() }}>Add queue rule</Button> : null}
    {section === 'controls' && onEditSafeSearch ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="safe-search" onClick={() => { rememberProtection('safe-search'); onEditSafeSearch() }}>Edit Safe Search preferences</Button> : null}
    {section === 'adblock' && onEditAdBlock ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="adblock" onClick={() => { rememberProtection('adblock'); onEditAdBlock() }}>Edit filter mode</Button> : null}
    {onScopes && (section === 'adblock' || section === 'controls') ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus={section === 'adblock' ? 'adblock-scopes' : 'safe-search-scopes'} onClick={() => { rememberProtection(section === 'adblock' ? 'adblock-scopes' : 'safe-search-scopes'); onScopes(section === 'adblock' ? 'adblock' : 'safe_search') }}>{section === 'adblock' ? 'Ad Block policy scopes' : 'Safe Search policy scopes'}</Button> : null}
    {section === 'controls' && onCategories ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="categories" onClick={() => { rememberProtection('categories'); onCategories() }}>Category rules</Button> : null}
    {section === 'controls' && onRegions ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="regions" onClick={() => { rememberProtection('regions'); onRegions() }}>Region rules</Button> : null}
    {busy && view ? <p role="status" className="text-sm text-muted-foreground">Refreshing settings; showing the previous response.</p> : null}
    {unsupported && view ? <p role="status" className="text-sm text-muted-foreground">These read-only settings are unavailable on this server; showing the previous response.</p> : null}
    {failed ? <p role="status" className="text-sm text-destructive">Settings could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {view?.refreshed_at ? <p className="text-xs text-muted-foreground">Control snapshot · {eventDate(shownTime && anon ? anon.shiftTS(shownTime) : shownTime, timeZone)}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading reported settings" /> : view?.snapshot ? <ProtectionContent view={view.snapshot} section={section} anon={anon} timeZone={timeZone} onRules={onRules} devices={scanDevices ?? devices} onScanResult={onScanResult ? id => { rememberProtection(`scan:${id}`); onScanResult(id) } : undefined} /> : <p className="text-sm text-muted-foreground">{unsupported ? 'These read-only settings are unavailable on this server.' : view && !view.status.paired ? 'Pairing is unavailable for this connector.' : 'Reported settings are unavailable from the current source.'}</p>}
    {section === 'protect' ? <DAPCatalogSummary devices={devices} available={deviceCatalogAvailable} stale={deviceCatalogStale} anon={anon} timeZone={timeZone} onDevice={onDevice ? (mac, label) => { rememberProtection(`dap:${mac}`); onDevice(mac, label) } : undefined} /> : null}
    {section === 'scan' ? <><StoredScanTaskInventory anon={anon} devices={scanDevices ?? devices} timeZone={timeZone} /><ScanManagement anon={anon} timeZone={timeZone} /><ScanScheduleEditor anon={anon} />
          <ScanScopeEditor anon={anon} /><ScanPolicyControls anon={anon} /></> : null}
    {section === 'queue' ? <QueueRulesPanel anon={anon} onReadyChange={setQueueRulesReady} onEdit={onEditQueueRule ? id => { remember(`rule:${id}`); onEditQueueRule(id) } : undefined} /> : null}
  </div></div>
}

export function ProtectionContent({ view, section, anon = null, timeZone, onRules, devices = [], onScanResult }: { view: ProtectionView; section: ProtectionSection; anon?: Anon | null; timeZone?: string; onRules?: () => void; devices?: Device[]; onScanResult?: (id: string) => void }) {
  const at = (value?: number) => value ? eventDate(anon ? anon.shiftTS(value) : value, timeZone) : 'Unknown'
  const adblock = view.controls.find(item => item.id === 'adblock')
  if (section === 'queue') return <div className="space-y-3">
    <p className="text-xs text-muted-foreground">Configured queue settings and bandwidth. These are not measured throughput or speed-test results.</p>
    <Facts title="Global configuration" rows={[
      ['State', status(view.queue?.enabled)], ['Mode', mode(view.queue?.mode)], ['Queue discipline', mode(view.queue?.discipline)],
      ['Configured upload', rate(view.queue?.upload_mbps)], ['Configured download', rate(view.queue?.download_mbps)], ['Default QoS rules', status(view.queue?.default_rules)], ['DSCP override', status(view.queue?.dscp_override)], ['Reported QoS rules', count(view.queue?.reported_rules)],
    ]} />
    {view.queue?.wans?.length ? <Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0"><h2 className="px-4 py-3 text-sm font-medium">Explicit WAN overrides</h2>{view.queue.wans.map((wan, index) => <div key={wan.id} className="space-y-2 px-4 py-3 text-sm"><p className="min-w-0 font-medium [overflow-wrap:anywhere]">{anon ? `WAN ${index + 1}` : wan.id}</p><dl className="flex flex-wrap gap-x-6 gap-y-2">{[['Upload policy', status(wan.upload_enabled)], ['Download policy', status(wan.download_enabled)], ['Configured upload', rate(wan.upload_mbps)], ['Configured download', rate(wan.download_mbps)]].map(([label, value]) => <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd>{value}</dd></div>)}</dl></div>)}</CardContent></Card> : null}
    <p className="text-xs text-muted-foreground">Effective WAN fallback, live shaping, rule priority, schedules and caps are not supplied by this view.{view.queue?.wans_omitted ? ` ${view.queue.wans_omitted} additional WAN overrides omitted.` : ''}</p>
    {onRules ? <Button size="sm" variant="ghost" onClick={onRules}>Open Rules</Button> : null}
  </div>
  if (section === 'adblock') return <div className="space-y-3">{view.adblock_stats ? <AdBlockStats view={view.adblock_stats} anon={anon} timeZone={timeZone} /> : null}<Facts title="Reported Ad Block settings" rows={[
    ['Global service', status(adblock?.runtime_enabled)], ['System policy override', status(adblock?.system_policy)], ['Filter mode', mode(view.adblock_mode)],
  ]} /><p className="text-xs text-muted-foreground">Global service and system policy are separate. Effective device, group and network scope is unavailable here; a global On state does not establish protection for a device.</p>{onRules ? <Button size="sm" variant="ghost" onClick={onRules}>Open Rules</Button> : null}</div>
  if (section === 'protect') return <div className="space-y-3"><Facts title="Router engine" rows={[
    ['Reported Active Protect rules', count(view.active_protect_rules)], ['Effective enforcement', 'Unavailable'], ['Engine mode', 'Unavailable'],
    ['Router boot completion marker', view.boot_complete == null ? 'Unknown' : view.boot_complete ? 'Reported complete' : 'Not reported complete'],
  ]} /><Facts title="Device Active Protect runtime" rows={[["Global DAP feature", status(view.dap_runtime_enabled)]]} /><p className="text-xs text-muted-foreground">Reported rule count includes configured rules and does not establish active enforcement. The boot marker is a cached initialization observation, not a current health check. The global DAP runtime feature is separate from device state and does not establish enforcement. Global DAP mode, MSP engine, optimizer and Firewalla AI state are unavailable from this source.</p>{view.protect_inputs ? <><Facts title="Reported router inputs" rows={[
    ['DNS protection runtime', status(view.protect_inputs.dns_runtime_enabled)], ['DNS strict policy flag', status(view.protect_inputs.dns_strict_policy)], ['Cached MSP association', view.protect_inputs.msp_association_reported === true ? 'Reported' : 'Unknown'],
  ]} /><p className="text-xs text-muted-foreground">The DNS runtime and stored strict flag are independent inputs; filter data and application can fail. They do not determine the router engine mode. A cached MSP association does not verify current ownership, session access or feature entitlement.</p></> : null}{view.msp_reported ? <><Facts title="Cached MSP-reported fields" rows={[
    ['Reported create count', count(view.msp_reported.create)], ['Reported ignore count', count(view.msp_reported.ignore)], ['Reported review count', count(view.msp_reported.review)], ['Reported fireAI flag', status(view.msp_reported.fire_ai)],
    ...view.msp_reported.alarm_apply.map(({ id, state }): [string, string] => [`Alarm apply: ${id}`, state]),
  ]} /><p className="text-xs text-muted-foreground">These are cached fields reported by the router. Their reporting period, freshness and count definitions are unknown. The fireAI flag does not establish entitlement or active processing; ready and pending do not establish an applied configuration or review outcome.</p></> : null}{view.dap_state_events ? <><Facts title="Latest reported DAP state labels" rows={view.dap_state_events.reported ? [
    ['Optimizing', count(view.dap_state_events.optimizing)], ['Learning', count(view.dap_state_events.learning)], ['Disabled', count(view.dap_state_events.disabled)], ['Not applicable', count(view.dap_state_events.not_applicable)], ['Other or unrecognized', count(view.dap_state_events.unknown)],
  ] : [['Events', 'No state labels returned']]} /><p className="text-xs text-muted-foreground">Counts reflect latest cached router event labels, separately from device policy inputs. They are not a complete device population or proof of current processing, successful optimization or effective protection.{view.dap_state_events.omitted ? ` ${view.dap_state_events.omitted} invalid or excess events omitted.` : ''}</p></> : null}{view.router_bridge_stp ? <><Facts title="Router-reported bridge STP" rows={view.router_bridge_stp.ports.length ? view.router_bridge_stp.ports.map((port, index) => [anon ? `Port ${index + 1}` : port.interface, `${port.role || 'Unknown role'} · ${port.state || 'Unknown state'}`]) : [['Ports', 'No status reported']]} /><p className="text-xs text-muted-foreground">This is an init-time observation of the router bridge ports only. Some bridge types are omitted upstream and a read failure can return an empty result; absence does not establish healthy or disabled STP.{view.router_bridge_stp.omitted ? ` ${view.router_bridge_stp.omitted} invalid or excess entries omitted.` : ''}</p></> : null}<BlockCapture anon={anon} timeZone={timeZone} />{view.recent_block_stats ? <section className="space-y-2 rounded border p-3"><h2 className="text-sm font-medium">Reported retained block buckets</h2><p className="text-xs text-muted-foreground">Router init summaries filter devices and include up to five example records per category. Counts are distinct values within each bucket, not block totals and not additive across buckets. The source may discard distinct records before summarizing; missing or expired data and collection failures can also produce incomplete results.</p>{view.recent_block_stats.omitted ? <p className="text-xs text-muted-foreground">{view.recent_block_stats.omitted} malformed, unsupported or excess buckets or entries omitted.</p> : null}{view.recent_block_stats.buckets.length ? view.recent_block_stats.buckets.map((bucket, i) => <details key={`${bucket.timestamp}-${i}`} className="text-sm"><summary className="cursor-pointer py-1">{at(bucket.timestamp)} · {bucket.duration.toLocaleString()} seconds · {bucket.entries.length} reported categories</summary>{bucket.entries.map(entry => <div key={entry.kind} className="space-y-1 py-2 text-xs"><p className="font-medium">{entry.kind}</p><p>Distinct devices {count(entry.devices)} · destinations {count(entry.destinations)} · targets {count(entry.targets)} · example records {entry.sample_records}</p>{entry.samples_omitted ? <p>{entry.samples_omitted} malformed examples withheld.</p> : null}{anon ? <p>Example identifiers are hidden in anonymity mode.</p> : entry.samples?.length ? <details><summary className="cursor-pointer py-1">Show reported examples</summary><div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th>Device</th><th>Destination</th><th>Target</th><th>Direction</th><th>Reported count</th></tr></thead><tbody>{entry.samples.map((sample, index) => <tr key={index}><td className="py-1 pr-2">{sample.device}</td><td className="pr-2 [overflow-wrap:anywhere]">{sample.destination}</td><td className="pr-2">{sample.target || 'Unknown'}</td><td className="pr-2">{sample.direction || 'Unknown'}</td><td>{count(sample.count)}</td></tr>)}</tbody></table></div></details> : null}</div>)}</details>) : <p className="text-xs text-muted-foreground">No retained buckets returned; coverage is unknown.</p>}</section> : null}</div>
  if (section === 'scan') return <div className="space-y-3"><Facts title="Latest reported weak-password scan" rows={[
    ['Last completed scan', at(view.scan?.last_completed)], ['Task state', mode(view.scan?.latest?.state)], ['Started', at(view.scan?.latest?.started)], ['Ended', at(view.scan?.latest?.ended)], ['Reported device results', count(view.scan?.latest?.reported_hosts)], ['Pending device results', count(view.scan?.latest?.pending_hosts)], ['Reported finding records', count(view.scan?.latest?.findings)], ['Source truncated', status(view.scan?.latest?.truncated)],
  ]} /><p className="text-xs text-muted-foreground">Passive init metadata only; latest task and findings can be limited. Complete or zero finding records does not establish a clean vulnerability scan. Finding credentials are excluded. Device-port results are unavailable here.</p><PassiveScanResults task={view.scan?.latest} devices={devices} anon={anon} timeZone={timeZone} onOpen={onScanResult} /><PassiveExternalScan view={view.external_scan} anon={anon} timeZone={timeZone} /></div>
  return <div className="space-y-3">
    {view.controls.map(control => <Facts key={control.id} title={control.label} rows={[["Global service", status(control.runtime_enabled)], ["System policy override", status(control.system_policy)]]} />)}
    <Facts title="Content filtering" rows={[["Configured backend", mode(view.family_mode)], ["Effective scope", 'Unavailable']]} />
    <Facts title="Safe Search platforms" rows={view.safe_search?.length ? view.safe_search.map(platform => [({ google: 'Google', bing: 'Bing', duckduckgo: 'DuckDuckGo', youtube: 'YouTube', brave: 'Brave', startpage: 'Startpage' }[platform.id] ?? 'Platform'), mode(platform.mode)]) : [['Configuration', 'Unavailable']]} />
    {view.country_rules?.length ? <Facts title="Reported country block rules" rows={view.country_rules.map((rule, index) => [anon ? `Rule ${index + 1}` : rule.rule_id ? `Rule ${rule.rule_id}` : `Rule ${index + 1}`, anon ? 'Region hidden' : rule.country])} /> : null}
    <p className="text-xs text-muted-foreground">Reported global settings and policy overrides are separate. Effective inheritance, category scope, bypass prevention and lookalike/new-domain controls are unavailable here. Country rules may be disabled or scoped; this view does not claim global blocking.</p>
    {onRules ? <Button size="sm" variant="ghost" onClick={onRules}>Open Rules</Button> : null}
  </div>
}

function Facts({ title, rows }: { title: string; rows: [string, ReactNode][] }) {
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><h2 className="border-b px-4 py-3 text-sm font-medium">{title}</h2><dl className="divide-y">{rows.map(([label, value], index) => <div key={`${label}-${index}`} className="flex flex-wrap justify-between gap-x-5 gap-y-1 px-4 py-2 text-sm"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{value}</dd></div>)}</dl></CardContent></Card>
}
