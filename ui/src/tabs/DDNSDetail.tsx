import { SnapshotTime } from '@/components/SnapshotTime'
import { CopyButton } from '@/components/CopyText'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { DNSAnswerObservation } from '@/components/DNSAnswerObservation'
import { DNSAuthorityObservation } from '@/components/DNSAuthorityObservation'
import type { Anon } from '@/lib/anonymity'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { isDDNSResponse, ddnsFamily, serviceState, useNetworkServiceRead, type DDNSResponse, type DDNSView } from '@/lib/network-service-read'

export function DDNSDetail({ anon, timeZone, onEdit }: { anon: Anon | null; timeZone?: string; onEdit?: () => void }) {
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('ddns.editReturnFocus', true, true)
  const heading = useRecordHeadingFocus('ddns')
  const { view, loading, failed, unsupported, reload } = useNetworkServiceRead<DDNSResponse>('/v1/fw-app/ddns', isDDNSResponse)
  return <div ref={container} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">DDNS</h1><Button size="sm" variant="secondary" disabled={loading} onClick={reload}>Reload status</Button></div>
    {onEdit ? <Button size="sm" variant="secondary" disabled={!!anon} data-record-focus="edit" onClick={() => { remember('edit'); onEdit() }}>Edit DDNS configuration</Button> : null}
    {loading && view ? <p role="status" className="text-sm text-muted-foreground">Refreshing ddns; showing the previous response.</p> : null}
    {unsupported && view ? <p role="status" className="text-sm text-muted-foreground">DDNS reads are unavailable on this server; showing the previous response.</p> : null}
    {failed ? <p role="status" className="text-sm text-destructive">DDNS could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {loading && !view ? <ContentSkeleton label="Loading DDNS" rows={3} /> : view?.ddns ? <DDNSSnapshot view={view.ddns} anon={anon} /> : !failed ? <p className="text-sm text-muted-foreground">{unsupported ? 'DDNS reads are unavailable on this server.' : 'DDNS settings are unavailable in this snapshot.'}</p> : null}
    <p className="text-xs text-muted-foreground">Reload reads the existing snapshot. It does not request a DDNS update.</p>
    {view?.refreshed_at ? <SnapshotTime at={view.refreshed_at} timeZone={timeZone} anonymous={!!anon} /> : null}
    {anon ? <p className="text-xs text-muted-foreground">DNS answer observations are hidden in anonymity mode.</p> : <DNSAnswerObservation timeZone={timeZone} />}
    {!anon ? <DNSAuthorityObservation timeZone={timeZone} /> : null}
  </div>
}

export function DDNSSnapshot({ view, anon }: { view: DDNSView; anon: Anon | null }) {
  const hostname = view.hostname ? anon ? anon.fakeDest(view.hostname).domain : view.hostname : ''
  const binding = view.wan_binding
  const selection = binding?.mode === 'automatic' ? 'Automatic' : binding?.mode === 'wan' && binding.wan ? anon ? 'Selected WAN (identity hidden)' : binding.wan.name || binding.wan.id : binding?.mode === 'unreported' ? 'Selected WAN unresolved in this snapshot' : 'Unavailable'
  const rows = [['Reported hostname', hostname || 'Unavailable'], ['Configured state', serviceState(view.enabled)], ['Configured IP families', ddnsFamily(view)], ['Configured WAN selection', selection], ['Address override', binding ? binding.address_override ? 'Configured (address withheld)' : 'Not configured' : 'Unavailable'], ['Published addresses', 'Not included in this settings snapshot']]
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
    <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3"><h2 className="text-sm font-medium">Reported DDNS settings</h2>{hostname ? <CopyButton value={hostname} label="Copy hostname" /> : null}</div>
    <dl className="divide-y">{rows.map(([label, value]) => <div key={label} className="grid gap-1 px-4 py-3 text-sm sm:grid-cols-[11rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{value}</dd></div>)}</dl>
    <div className="space-y-2 border-t px-4 py-3 text-xs text-muted-foreground"><p>Configured selection does not verify the active outgoing WAN. DNS records are observed separately; this settings snapshot has no publication or update receipt.</p><details><summary className="cursor-pointer">Selection and publication limits</summary><p className="pt-2">An address override takes precedence over the WAN selector; unmatched selectors can fall back to default WAN discovery. The reported hostname and router public IP do not establish DNS propagation.</p></details></div>
  </CardContent></Card>
}
