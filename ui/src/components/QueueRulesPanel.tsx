import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { qosRuleFacts, ruleScheduleLabel } from '@/lib/rule-metadata'
import type { FwAppRulesView } from '@/lib/types'

export function QueueRulesPanel({ anon, onEdit, onReadyChange }: { anon: Anon | null; onEdit?: (id: string) => void; onReadyChange?: (ready: boolean) => void }) {
  const [data, setData] = useState<FwAppRulesView | null>(null)
  const [failed, setFailed] = useState(false)
  const [revision, setRevision] = useState(0)
  const [privateQuery, setPrivateQuery] = useNavigationViewState('queueRules.query', '')
  const [anonymousQuery, setAnonymousQuery] = useNavigationViewState('queueRules.anonymousQuery', '')
  const [page, setPage] = useNavigationViewState('queueRules.page', 0)
  const query = anon ? anonymousQuery : privateQuery
  const setQuery = anon ? setAnonymousQuery : setPrivateQuery
  useEffect(() => { onReadyChange?.(!!data || failed) }, [data, failed, onReadyChange])
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      setFailed(false)
      try {
        const response = await api('/v1/fw-app/rules', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next = await response.json() as FwAppRulesView
        if (!controller.signal.aborted) setData(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
    })()
    return () => controller.abort()
  }, [revision])
  const rows = (data?.rules ?? []).filter(rule => rule.action === 'qos')
  const filtered = rows.filter(rule => !query.trim() || (anon ? 'QoS rule' : [rule.name, rule.target, rule.scopeLabel, rule.id].join(' ')).toLowerCase().includes(query.trim().toLowerCase()))
  const pages = Math.max(1, Math.ceil(filtered.length / 25))
  const activePage = Math.max(0, Math.min(page, pages - 1))
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
    <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3"><h2 className="text-sm font-medium">Queue rules{data ? ` · ${rows.length} reported` : ''}</h2><Button size="sm" variant="ghost" onClick={() => setRevision(value => value + 1)}>Reload rules</Button></div>
    <div className="px-4 py-2"><Input aria-label="Search queue rules" placeholder="Search queue rules" value={query} onChange={event => { setQuery(event.target.value); setPage(0) }} /></div>
    {failed ? <p role="status" className="px-4 py-2 text-xs text-destructive">Queue rules could not be refreshed{data ? '; showing the previous response.' : '.'}</p> : null}
    {!data ? failed ? <p className="px-4 py-3 text-sm text-muted-foreground">Queue rules unavailable.</p> : <ContentSkeleton label="Loading queue rules" rows={3} /> : <ul className="divide-y">{filtered.slice(activePage * 25, (activePage + 1) * 25).map(rule => <li key={rule.id} className="space-y-2 px-4 py-3 text-sm">
      <div className="flex flex-wrap justify-between gap-2"><div className="min-w-0 flex-1 [overflow-wrap:anywhere]"><p className="font-medium">{anon ? 'QoS rule' : rule.name || rule.target || `Rule ${rule.id}`}</p><p className="text-xs text-muted-foreground">{anon ? 'Scope hidden' : rule.scopeLabel || 'Scope not reported'} · {rule.disabled ? 'Paused' : 'Not paused'}</p></div>{onEdit ? <Button size="sm" variant="secondary" disabled={!!anon || rule.readOnly} data-record-focus={`rule:${rule.id}`} onClick={() => onEdit(rule.id)}>Edit rule</Button> : null}</div>
      <dl className="flex flex-wrap gap-x-5 gap-y-1 text-xs">{qosRuleFacts(rule).slice(0, 3).map(([label, value]) => <div key={label}><dt className="text-muted-foreground">{label}</dt><dd>{value}</dd></div>)}</dl><p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{ruleScheduleLabel(rule)}</p>
    </li>)}{!filtered.length ? <li className="px-4 py-3 text-sm text-muted-foreground">No matching reported queue rules.</li> : null}</ul>}
    {pages > 1 ? <div className="flex flex-wrap justify-between gap-2 border-t px-4 py-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => setPage(activePage - 1)}>Previous rules</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next rules</Button></div> : null}
  </CardContent></Card>
}
