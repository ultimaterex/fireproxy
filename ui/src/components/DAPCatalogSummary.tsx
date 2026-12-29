import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { dapCatalogSummary, reportedDAPCounts } from '@/lib/device-dap'
import { dapLabel, fmtCount, preferredName } from '@/lib/format'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { eventDate } from '@/lib/upstream-events'
import type { Anon } from '@/lib/anonymity'
import type { Device } from '@/lib/types'

export function DAPCatalogSummary({ devices, available, stale = false, anon, timeZone, onDevice }: { devices: Device[]; available: boolean; stale?: boolean; anon: Anon | null; timeZone?: string; onDevice?: (mac: string, label: string) => void }) {
  const [state, setState] = useNavigationViewState('dap.state', 'all')
  const [page, setPage] = useNavigationViewState('dap.page', 0)
  const [privateQuery, setPrivateQuery] = useNavigationViewState('dap.query', '')
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('dap.anonymousQuery', '')
  const query = anon ? anonymousQuery : privateQuery
  const setQuery = anon ? setAnonymousQuery : setPrivateQuery
  const all = dapCatalogSummary(devices)
  const rows = devices.filter(device => (state === 'all' || state === (device.dap?.status ? `state:${device.dap.status}` : 'missing')) && (!query.trim() || [preferredName(device), device.mac, device.ip].join(' ').toLowerCase().includes(query.trim().toLowerCase()))).sort((a, b) => preferredName(a).localeCompare(preferredName(b)) || a.mac.localeCompare(b.mac))
  const summary = dapCatalogSummary(rows)
  const pages = Math.max(1, Math.ceil(rows.length / 25)), activePage = Math.max(0, Math.min(page, pages - 1))
  if (!available) return <p className="text-sm text-muted-foreground">Device Active Protect catalog unavailable.</p>
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
    <div className="space-y-1 border-b px-4 py-3"><h2 className="text-sm font-medium">Device Active Protect · reported catalog</h2><p className="text-xs text-muted-foreground">{devices.length} catalog devices{stale ? ' · previous snapshot' : ''}. States and entry counts are separate from the router engine and MSP services.</p></div>
    <div className="space-y-3 px-4 py-3"><dl className="flex flex-wrap gap-x-5 gap-y-1 text-xs">{all.states.map(entry => <div key={entry.state ?? 'missing'}><dt className="text-muted-foreground">{entry.state ? dapLabel(entry.state) : 'No DAP report'}</dt><dd>{entry.count}</dd></div>)}</dl>
      <div className="flex flex-wrap gap-2"><Input aria-label="Search DAP devices" placeholder="Search reported devices" className="max-w-sm" value={query} maxLength={256} onChange={event => { setQuery(event.target.value); setPage(0) }} /><select aria-label="Reported DAP state" className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={state} onChange={event => { setState(event.target.value); setPage(0) }}><option value="all">All reported states</option>{all.states.map(entry => <option key={entry.state ?? 'missing'} value={entry.state ? `state:${entry.state}` : 'missing'}>{entry.state ? dapLabel(entry.state) : 'No DAP report'}</option>)}</select></div>
      <p className="text-xs text-muted-foreground">Sum of reported counts across {rows.length} matching devices; entries may repeat between devices.</p><dl className="flex flex-wrap gap-x-6 gap-y-2 text-sm">{summary.totals.map(total => <div key={total.key}><dt className="text-xs capitalize text-muted-foreground">{total.key}</dt><dd>{fmtCount(total.value)} <span className="text-xs text-muted-foreground">· {total.contributing} contributing devices</span></dd></div>)}</dl>
    </div>
    <ul className="divide-y border-t">{rows.slice(activePage * 25, (activePage + 1) * 25).map(device => <li key={device.mac} className="px-4 py-3 text-sm"><div className="flex flex-wrap items-center justify-between gap-2"><div className="min-w-0 flex-1"><p className="[overflow-wrap:anywhere]">{preferredName(device)}</p><p className="text-xs text-muted-foreground">{device.dap?.status ? dapLabel(device.dap.status) : 'No DAP report'}</p></div>{onDevice ? <Button size="sm" variant="ghost" data-record-focus={`dap:${device.mac}`} onClick={() => onDevice(device.mac, preferredName(device))}>Open device</Button> : null}</div>{device.dap ? <><p className="mt-1 text-xs text-muted-foreground">{reportedDAPCounts(device.dap).map(count => `${count.key}: ${fmtCount(count.value)}`).join(' · ')}</p>{device.dap.updated_at != null ? <p className="text-xs text-muted-foreground">Policy updated {eventDate(device.dap.updated_at, timeZone)} · {timeZone || 'UTC'}</p> : null}</> : null}</li>)}</ul>
    {!rows.length ? <p className="px-4 py-3 text-sm text-muted-foreground">No matching reported devices.</p> : null}
    {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => setPage(activePage - 1)}>Previous DAP devices</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next DAP devices</Button></div> : null}
    <p className="border-t px-4 py-3 text-xs text-muted-foreground">Coverage follows the returned device catalog. Missing count coverage stays unavailable, including older payloads. A state or count does not establish effective protection; policy update time is not a last-enforcement action.</p>
  </CardContent></Card>
}
