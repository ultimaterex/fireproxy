import { SnapshotTime } from '@/components/SnapshotTime'
import type { ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { ContentSkeleton } from '@/components/Skeleton'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import type { Anon } from '@/lib/anonymity'
import { isServicesResponse, globalServicePolicy, serviceState, useNetworkServiceRead, type NetworkServicesView, type ServiceObservation, type ServicesResponse } from '@/lib/network-service-read'

export function NetworkServicesDetail({ anon, timeZone, onFeatures, onResolvers, onRecords }: { anon: Anon | null; timeZone?: string; onFeatures?: () => void; onResolvers?: () => void; onRecords?: () => void }) {
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('services.returnFocus', true, true)
  const heading = useRecordHeadingFocus('services')
  const { view, loading, failed, unsupported, reload } = useNetworkServiceRead<ServicesResponse>('/v1/fw-app/services', isServicesResponse)
  return <div ref={container} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Services</h1><div className="flex flex-wrap gap-2">{onFeatures ? <Button size="sm" variant="ghost" onClick={onFeatures}>Features &amp; DNS</Button> : null}<Button size="sm" variant="secondary" disabled={loading} onClick={reload}>Reload status</Button></div></div>
    {loading && view ? <p role="status" className="text-sm text-muted-foreground">Refreshing services; showing the previous response.</p> : null}
    {unsupported && view ? <p role="status" className="text-sm text-muted-foreground">Services reads are unavailable on this server; showing the previous response.</p> : null}
    {failed ? <p role="status" className="text-sm text-destructive">Services could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {onResolvers ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="resolvers" onClick={() => { remember('resolvers'); onResolvers() }}>Select DoH resolvers</Button> : null}
    {onRecords ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="records" onClick={() => { remember('records'); onRecords() }}>Custom DNS records</Button> : null}
    {loading && !view ? <ContentSkeleton label="Loading services" variant="cards" rows={2} /> : view?.services ? <NetworkServicesSnapshot services={view.services} anon={anon} /> : !failed ? <p className="text-sm text-muted-foreground">{unsupported ? 'Service reads are unavailable on this server.' : 'Service settings are unavailable in this snapshot.'}</p> : null}
    <p className="text-xs text-muted-foreground">Reported settings and NTP network overrides. Effective scope is unavailable.</p>
    {view?.refreshed_at ? <SnapshotTime at={view.refreshed_at} timeZone={timeZone} anonymous={!!anon} /> : null}
  </div>
}

export function NetworkServicesSnapshot({ services: s, anon }: { services: NetworkServicesView; anon: Anon | null }) {
  const selected = s.selected_resolvers == null ? 'Unavailable' : s.selected_resolvers.length ? s.selected_resolvers.map((label, i) => anon ? `Resolver ${i + 1}` : label).join(' · ') : s.withheld_resolver_labels ? 'Labels withheld' : 'None reported'
  return <div className="grid min-w-0 gap-3 lg:grid-cols-2">
    <ServiceCard title="DNS over HTTPS" observation={s.doh} rows={[
      ['Selected resolvers', selected], ['Available resolver labels', s.available_resolvers?.length ?? '—'],
      ['Custom resolver entries', s.custom_resolver_count ?? '—'], ['Kill switch setting', serviceState(s.doh_kill_switch)],
    ]} note={s.withheld_resolver_labels ? `${s.withheld_resolver_labels} URL-like or invalid labels withheld. Custom URLs and stamps are not exposed.` : 'Custom resolver URLs and stamps are not exposed.'} />
    <ServiceCard title="Unbound" observation={s.unbound} rows={[
      ['VPN client setting', serviceState(s.unbound_vpn_client)], ['Kill switch override', serviceState(s.unbound_kill_switch)],
    ]} note="Only explicit user settings are shown; missing overrides stay unavailable." />
    <ServiceCard title="NTP intercept" observation={s.ntp} rows={[
      ['Last local NTP check', s.ntp_server_available == null ? 'Unknown' : s.ntp_server_available ? 'Available' : 'Not responding'],
    ]} note="The local server check does not establish interception coverage or time accuracy."><NTPNetworkScopes services={s} anon={anon} /></ServiceCard>
    <ServiceCard title="RADIUS" observation={s.radius} rows={[
      ['Global client entries', s.radius_client_entries ?? '—'], ['Global user entries', s.radius_user_entries ?? '—'], ['Runtime health', 'Unavailable'],
    ]} note="Configured global entries only; scoped users can differ. User credentials, client secrets and certificates are not exposed." />
  </div>
}

function ServiceCard({ title, observation, rows, note, children }: { title: string; observation: ServiceObservation; rows: [string, ReactNode][]; note: string; children?: ReactNode }) {
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
    <h2 className="border-b px-4 py-3 text-sm font-medium">{title}</h2>
    <dl className="divide-y">{[['Global feature', serviceState(observation.feature_enabled)], ['Global policy', globalServicePolicy(observation.global_policy)], ...rows].map(([label, value]) => <div key={String(label)} className="flex flex-wrap justify-between gap-x-5 gap-y-1 px-4 py-2 text-sm"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{value}</dd></div>)}</dl>
    <p className="border-t px-4 py-3 text-xs text-muted-foreground">{note}</p>
    {children}
  </CardContent></Card>
}

function NTPNetworkScopes({ services, anon }: { services: NetworkServicesView; anon: Anon | null }) {
  const [query, setQuery] = useNavigationViewState('services.ntp.query', '')
  const [page, setPage] = useNavigationViewState('services.ntp.page', 0)
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('services.ntp.anonymousQuery', '')
  const [anonymousPage, setAnonymousPage] = useNavigationViewState('services.ntp.anonymousPage', 0)
  const search = anon ? anonymousQuery : query, currentPage = anon ? anonymousPage : page
  const updateQuery = anon ? setAnonymousQuery : setQuery, updatePage = anon ? setAnonymousPage : setPage
  const rows = (services.ntp_networks ?? []).map((row, index) => ({ ...row, label: anon ? `Network ${index + 1}` : row.label, id: anon ? '' : row.id }))
    .filter(row => `${row.label} ${row.id}`.toLowerCase().includes(search.trim().toLowerCase()))
  const pages = Math.max(1, Math.ceil(rows.length / 10)), activePage = Math.max(0, Math.min(currentPage, pages - 1))
  const stateLabel = (state: string) => ({ on: 'Enabled override', inherit: 'Inherit / reset', exclude: 'Excluded override', unset: 'Not configured' }[state] || 'Unknown override')
  return <section className="space-y-2 border-t px-4 py-3" aria-label="NTP network overrides">
    <h3 className="text-sm font-medium">Network overrides</h3>
    <p className="text-xs text-muted-foreground">Configured network settings only. Inherit uses the system policy; exclusions and runtime health can affect interception. Device and group overrides are unsupported by this source.</p>
    {services.ntp_networks == null ? <p className="text-sm text-muted-foreground">Network scope unavailable.</p> : <>
      <Input aria-label="Search NTP networks" placeholder="Search networks" maxLength={256} value={search} onChange={event => { updateQuery(event.target.value); updatePage(0) }} />
      <p className="text-xs text-muted-foreground">{rows.length} matching · {services.ntp_networks.length} reported networks{services.ntp_networks_omitted ? ` · ${services.ntp_networks_omitted} omitted` : ''}</p>
      <dl className="divide-y">{rows.slice(activePage * 10, (activePage + 1) * 10).map((row, index) => <div key={row.id || index} className="flex flex-wrap justify-between gap-x-4 gap-y-1 py-2 text-sm"><dt className="min-w-0 [overflow-wrap:anywhere]" title={row.id || undefined}>{row.label}</dt><dd className="text-muted-foreground">{stateLabel(row.state)}</dd></div>)}</dl>
      {!rows.length ? <p className="text-sm text-muted-foreground">No matching reported networks.</p> : null}
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={!activePage} onClick={() => updatePage(activePage - 1)}>Previous NTP networks</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => updatePage(activePage + 1)}>Next NTP networks</Button></div> : null}
    </>}
  </section>
}
