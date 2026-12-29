import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { categoryAppFlag, matchingCategoryApps, type CategoryAppCapabilities as Capabilities } from '@/lib/category-app-capabilities'
import { useNavigationViewState } from '@/lib/navigation-view-state'

export function CategoryAppCapabilities({ view, anonymous = false }: { view?: Capabilities; anonymous?: boolean }) {
  const [query, setQuery] = useNavigationViewState('categories.apps.query', '')
  const [page, setPage] = useNavigationViewState('categories.apps.page', 0)
  if (anonymous) return <p className="text-xs text-muted-foreground">App capability identities are hidden in anonymity mode.</p>
  if (!view) return <p className="text-xs text-muted-foreground">App capability metadata is unavailable in this response.</p>
  const rows = matchingCategoryApps(view, query)
  const pages = Math.max(1, Math.ceil(rows.length / 25)), activePage = Math.max(0, Math.min(page, pages - 1))
  return <details className="min-w-0 rounded-xl border bg-card px-4 py-3 text-sm">
    <summary className="min-h-6 cursor-pointer font-medium">Reported app capability flags · {view.apps.length}</summary>
    <div className="space-y-3 pt-3">
      <p className="text-xs text-muted-foreground">Explicit flags from cached cloud app metadata. ACL and time usage are separate flags, not configured protection or effective enforcement. This is not a native-category catalog or proof that an app rule can be created.</p>
      <Input aria-label="Search reported app capabilities" placeholder="Search reported app ID" value={query} maxLength={128} onChange={event => { setQuery(event.target.value); setPage(0) }} />
      <p className="text-xs text-muted-foreground">{rows.length} matching · {view.apps.length} reported app entries{view.omitted ? ` · ${view.omitted} entries omitted by display limit` : ''}{view.invalid ? ` · ${view.invalid} invalid entries excluded` : ''}</p>
      {rows.length ? <ul className="divide-y">{rows.slice(activePage * 25, (activePage + 1) * 25).map(app => <li key={app.id} className="space-y-1 py-2">
        <p className="font-medium [overflow-wrap:anywhere]">{app.id}</p><dl className="flex flex-wrap gap-x-6 gap-y-1 text-xs"><div><dt className="text-muted-foreground">ACL capability flag</dt><dd>{categoryAppFlag(app.acl)}</dd></div><div><dt className="text-muted-foreground">Time-usage flag</dt><dd>{categoryAppFlag(app.time_usage)}</dd></div></dl>
      </li>)}</ul> : <p className="text-sm text-muted-foreground">{query ? 'No matching reported app IDs.' : 'No app capability entries in this response. This does not establish unsupported apps or unavailable filtering.'}</p>}
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={!activePage} onClick={() => setPage(activePage - 1)}>Previous app capabilities</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next app capabilities</Button></div> : null}
    </div>
  </details>
}
