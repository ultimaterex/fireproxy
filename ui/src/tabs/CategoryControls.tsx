import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { CategoryCustomDefinitions } from '@/components/CategoryCustomDefinitions'
import { CategoryAppCapabilities } from '@/components/CategoryAppCapabilities'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { isCategoryControlsView, categoryLabel, configuredCategoryLabel, categoryRules, type CategoryControlsView } from '@/lib/category-controls'
import { regionDirectionLabel, regionScopeKey } from '@/lib/regions'
import { ruleScheduleLabel } from '@/lib/rule-metadata'

export function CategoryControls({ anon, onRule, onEdit, onCreate, returnRuleID, onReturnFocused }: { anon: Anon | null; onRule: (id: string) => void; onEdit: (id: string) => void; onCreate: () => void; returnRuleID?: string; onReturnFocused?: () => void }) {
  const [view, setView] = useState<CategoryControlsView | null>(null)
  const [busy, setBusy] = useState(true), [failed, setFailed] = useState(false), [revision, setRevision] = useState(0)
  const { container, remember, record } = useRecordReturnFocus<HTMLDivElement>('categories.editReturnFocus', !anon, !busy)
  const heading = useRecordHeadingFocus(returnRuleID || record ? undefined : 'category-controls')
  const [query, setQuery] = useNavigationViewState('categories.query', '')
  const [target, setTarget] = useNavigationViewState('categories.target', '')
  const [state, setState] = useNavigationViewState('categories.state', '')
  const [scope, setScope] = useNavigationViewState('categories.scope', '')
  const [page, setPage] = useNavigationViewState('categories.page', 0)
  const anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      setBusy(true); setFailed(false)
      try {
        const response = await api('/v1/fw-app/protection/categories', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isCategoryControlsView(next)) throw new Error('invalid observations')
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  useEffect(() => {
    if (busy || !returnRuleID || anonymous) return
    const frame = requestAnimationFrame(() => {
      const button = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-category-rule-trigger]')).find(button => button.dataset.categoryRuleTrigger === returnRuleID)
      const target = button ?? document.querySelector<HTMLElement>('[data-category-heading]')
      if (document.activeElement === document.body || document.activeElement === document.documentElement) target?.focus()
      onReturnFocused?.()
    })
    return () => cancelAnimationFrame(frame)
  }, [view, busy, returnRuleID, anonymous, onReturnFocused])
  const targets = [...new Set(view?.rules.map(row => row.rule.target) ?? [])].sort()
  const scopes = [...new Map(view?.rules.filter(row => row.scope_known).flatMap(row => row.scopes.map(item => [regionScopeKey(item), item] as const)) ?? []).values()].sort((a, b) => a.label.localeCompare(b.label))
  const rows = view ? categoryRules(view, query, target, state, scope) : []
  const pages = Math.max(1, Math.ceil(rows.length / 25)), activePage = Math.max(0, Math.min(page, pages - 1))
  if (anonymous) return <p className="text-sm text-muted-foreground">Category rule controls are unavailable in anonymity mode.</p>
  return <div ref={container} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} data-category-heading tabIndex={-1} className="text-lg font-semibold">Category rules</h1><Button size="sm" variant="secondary" disabled={busy} onClick={() => setRevision(value => value + 1)}>Reload category rules</Button></div>
    <p className="text-xs text-muted-foreground">Configured category rules, including native content and any reported security or custom categories. Paused rules, allow rules, schedules and scope are shown separately. A configured block does not establish effective filtering.</p>
    <p className="text-xs text-muted-foreground">Only categories already present in this response are listed. An absent category is not evidence that filtering is off or unsupported. VPN or DNS category rules alone do not establish bypass prevention.</p>
    <Button data-app-block-trigger data-record-focus="create" size="sm" variant="secondary" onClick={() => { remember('create'); onCreate() }}>Add app block</Button>
    {failed ? <p role="status" className="text-sm text-destructive">Category rules could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading category rules" /> : view ? <>
      <CategoryAppCapabilities view={view.app_capabilities} anonymous={anonymous} />
      <CategoryCustomDefinitions view={view.custom_definitions} anonymous={anonymous} onSelect={id => { setTarget(id); setQuery(''); setState(''); setScope(''); setPage(0) }} />
      {view.inventory_rules!=null?<p className="text-xs text-muted-foreground">Active policy index · {view.inventory_rules} source rules checked, including paused rules and inactive scopes. Scope identities can remain unresolved.</p>:null}
      <Input aria-label="Search category rules" placeholder="Search category, scope or rule ID" value={query} maxLength={256} onChange={event => { setQuery(event.target.value); setPage(0) }} />
      <div className="grid min-w-0 gap-2 sm:grid-cols-3">
        <select aria-label="Category filter" className="min-w-0 max-w-full rounded-md border bg-background px-2 py-1.5 text-sm" value={target} onChange={event => { setTarget(event.target.value); setPage(0) }}><option value="">All reported categories</option>{target && !targets.includes(target) ? <option value={target}>{categoryLabel(target)} · no longer reported</option> : null}{targets.map(value => <option key={value} value={value}>{configuredCategoryLabel(view, value)} ({value})</option>)}</select>
        <select aria-label="Category rule state" className="min-w-0 rounded-md border bg-background px-2 py-1.5 text-sm" value={state} onChange={event => { setState(event.target.value); setPage(0) }}><option value="">Any pause state</option><option value="paused">Paused</option><option value="enabled">Not paused</option></select>
        <select aria-label="Category scope filter" className="min-w-0 max-w-full rounded-md border bg-background px-2 py-1.5 text-sm" value={scope} onChange={event => { setScope(event.target.value); setPage(0) }}><option value="">All reported scopes</option><option value="unknown">Scope not fully identified</option>{scope && scope !== 'unknown' && !scopes.some(item => regionScopeKey(item) === scope) ? <option value={scope}>Selected scope no longer reported</option> : null}{scopes.map(item => <option key={regionScopeKey(item)} value={regionScopeKey(item)}>{item.label} · {item.kind}{item.tag_type ? `/${item.tag_type}` : ''}</option>)}</select>
      </div>
      <p className="text-xs text-muted-foreground">{rows.length} matching · {view.rules.length} reported category rules{view.rules_omitted ? ` · ${view.rules_omitted} additional rules omitted` : ''}</p>
      <Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0">{rows.slice(activePage * 25, (activePage + 1) * 25).map(row => <div key={row.rule.id} className="space-y-1 px-4 py-3 text-sm">
        <p className="font-medium [overflow-wrap:anywhere]">{configuredCategoryLabel(view, row.rule.target)}</p><p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{row.rule.target} · {row.rule.action || 'Action unknown'} · {row.rule.disabled ? 'Paused' : 'Not paused'} · {regionDirectionLabel(row.rule.direction)}{row.rule.readOnly ? ' · Read-only owner' : ''}</p>
        <p className="[overflow-wrap:anywhere]">{row.scope_known ? row.rule.scopeLabel : 'Scope not fully identified'}</p>{!row.scope_known&&(row.rule.scope?.length||row.rule.tags?.length)?<p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">Reported selectors: {[...(row.rule.scope??[]).map(id=>`device ${id}`),...(row.rule.tags??[])].join(' · ')}</p>:null}<p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{ruleScheduleLabel(row.rule)}</p><Button data-category-rule-trigger={row.rule.id} size="sm" variant="ghost" onClick={() => onRule(row.rule.id)}>Open rule {row.rule.id}</Button>{row.rule.action === 'block' && !row.rule.readOnly ? <Button size="sm" variant="ghost" data-record-focus={`edit:${row.rule.id}`} onClick={() => { remember(`edit:${row.rule.id}`); onEdit(row.rule.id) }}>Edit notes / schedule</Button> : null}
      </div>)}{!rows.length ? <p className="px-4 py-3 text-sm text-muted-foreground">No matching reported category rules.</p> : null}</CardContent></Card>
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={!activePage} onClick={() => setPage(activePage - 1)}>Previous category rules</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next category rules</Button></div> : null}
      {view.scopes_omitted || view.missing_inventories?.length ? <p className="text-xs text-muted-foreground">Some scope inventories are unavailable or truncated. Unresolved selectors remain unidentified.</p> : null}
    </> : !failed ? <p className="text-sm text-muted-foreground">Category configuration is unavailable.</p> : null}
  </div>
}
