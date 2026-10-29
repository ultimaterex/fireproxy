import { useRef } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Anon } from '@/lib/anonymity'
import type { Device } from '@/lib/types'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { scanResultMatches, scanTarget, type PassiveScanTask } from '@/lib/passive-scan'
import { eventDate } from '@/lib/upstream-events'

export function PassiveScanResults({ task, anon, devices = [], timeZone, onOpen }: { task?: PassiveScanTask; anon: Anon | null; devices?: Device[]; timeZone?: string; onOpen?: (id: string) => void }) {
  const [privateQuery, setPrivateQuery] = useNavigationViewState('scan.results.query', '')
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('scan.results.anonymousQuery', '')
  const [page, setPage] = useNavigationViewState('scan.results.page', 0)
  const list = useRef<HTMLDivElement>(null)
  const query = anon ? anonymousQuery : privateQuery
  const filtered = (task?.result_rows ?? []).filter(row => scanResultMatches(row, devices, anon, query))
  const pages = Math.max(1, Math.ceil(filtered.length / 25)), activePage = Math.max(0, Math.min(page, pages - 1))
  const changePage = (next: number) => { setPage(next); list.current?.scrollIntoView({ block: 'start' }) }
  if (!task?.result_rows) return <p className="text-xs text-muted-foreground">Target result details are unavailable from this response.</p>
  return <div className="space-y-3">
    <h2 className="text-sm font-medium">Reported target results</h2>
    <p className="text-xs text-muted-foreground">Credential-free metadata from the latest retained task. Finding records may represent multiple credential matches for one service. No credentials, service banners or tested IP addresses are exposed. Current device names are labels, not historical scan evidence.{task.results_omitted ? ` ${task.results_omitted} target results omitted from this detail view.` : ''}</p>
    <Input aria-label="Search scan target results" placeholder="Search target or reported service" maxLength={256} value={query} className="h-8 min-w-0 max-w-sm text-sm" onChange={e => { (anon ? setAnonymousQuery : setPrivateQuery)(e.target.value); setPage(0) }} />
    <p className="text-xs text-muted-foreground">{filtered.length} matching · {task.result_rows.length} target results shown{task.truncated ? ' · source findings limited' : ''}</p>
    <Card ref={list} className="min-w-0 gap-0 py-0"><CardContent className="px-0">{filtered.length ? <ul className="divide-y">{filtered.slice(activePage * 25, (activePage + 1) * 25).map(row => {
      const target = scanTarget(row, devices, anon)
      return <li key={row.id}><button type="button" disabled={!onOpen} data-record-focus={`scan:${row.id}`} onClick={() => onOpen?.(row.id)} className="grid w-full min-w-0 gap-1 px-4 py-3 text-left text-sm hover:bg-muted/40 sm:grid-cols-[minmax(0,1fr)_auto]"><span className="min-w-0 [overflow-wrap:anywhere]">{target.label}</span><span className="text-xs text-muted-foreground">{row.finding_records == null ? 'Finding count unknown' : `${row.finding_records} finding records`}</span><span className="text-xs text-muted-foreground">Observed {eventDate(row.observed_at && anon ? anon.shiftTS(row.observed_at) : row.observed_at, timeZone)}{row.findings_omitted ? ` · ${row.findings_omitted} finding details omitted` : ''}</span></button></li>
    })}</ul> : <p className="px-4 py-4 text-sm text-muted-foreground">{query ? 'No matching reported targets.' : 'No target results in this retained task. This does not establish a clean scan.'}</p>}{pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => changePage(activePage - 1)}>Previous scan targets</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => changePage(activePage + 1)}>Next scan targets</Button></div> : null}</CardContent></Card>
  </div>
}
