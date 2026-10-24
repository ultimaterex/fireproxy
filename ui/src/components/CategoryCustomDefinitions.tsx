import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { CategoryCustomDefinitions as Definitions } from '@/lib/category-controls'
import { useNavigationViewState } from '@/lib/navigation-view-state'

export function CategoryCustomDefinitions({ view, anonymous = false, onSelect }: { view?: Definitions; anonymous?: boolean; onSelect: (id: string) => void }) {
  const [query, setQuery] = useNavigationViewState('categories.custom.query', '')
  const [page, setPage] = useNavigationViewState('categories.custom.page', 0)
  if (anonymous) return <p className="text-xs text-muted-foreground">Custom category definitions are hidden in anonymity mode.</p>
  if (!view) return <p className="text-xs text-muted-foreground">Custom category definitions are unavailable in this response.</p>
  const rows = view.categories.filter(entry => `${entry.id} ${entry.name ?? ''}`.toLowerCase().includes(query.trim().toLowerCase()))
  const pages = Math.max(1, Math.ceil(rows.length / 25)), activePage = Math.max(0, Math.min(page, pages - 1))
  return <details className="min-w-0 rounded-xl border bg-card px-4 py-3 text-sm">
    <summary className="min-h-6 cursor-pointer font-medium">Reported custom category definitions · {view.categories.length}</summary>
    <div className="space-y-3 pt-3">
      <p className="text-xs text-muted-foreground">Locally configured definitions, separate from native categories and app capability flags. Element counts describe stored list entries, not active rules or blocked traffic. List contents remain private. Filtering rules matches their reported primary category target.</p>
      <Input aria-label="Search custom category definitions" placeholder="Search definition name or ID" value={query} maxLength={256} onChange={event => { setQuery(event.target.value); setPage(0) }} />
      <p className="text-xs text-muted-foreground">{rows.length} matching · {view.categories.length} reported definitions{view.omitted ? ` · ${view.omitted} definitions omitted by display limit` : ''}{view.invalid ? ` · ${view.invalid} invalid definitions excluded` : ''}</p>
      {rows.length ? <ul className="divide-y">{rows.slice(activePage * 25, (activePage + 1) * 25).map(entry => <li key={entry.id} className="space-y-1 py-2"><p className="font-medium [overflow-wrap:anywhere]">{entry.name || entry.id}</p>{entry.name ? <p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{entry.id}</p> : null}<p className="text-xs text-muted-foreground">{entry.element_count == null ? 'Element count not reported' : `${entry.element_count} stored elements`}</p><Button size="sm" variant="ghost" className="h-auto max-w-full whitespace-normal text-left [overflow-wrap:anywhere]" onClick={() => onSelect(entry.id)}>Filter rules for {entry.id}</Button></li>)}</ul> : <p className="text-sm text-muted-foreground">{query ? 'No matching custom definitions.' : 'No custom category definitions in this response. This does not establish native category support or filtering state.'}</p>}
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={!activePage} onClick={() => setPage(activePage - 1)}>Previous custom definitions</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next custom definitions</Button></div> : null}
    </div>
  </details>
}
