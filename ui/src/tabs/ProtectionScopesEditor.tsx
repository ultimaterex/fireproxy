import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { isProtectionScope, isProtectionScopesView, protectionOverrideLabel, protectionScopeChanges, protectionScopeLabel, protectionServiceLabel, type ProtectionScope, type ProtectionScopeSelection, type ProtectionScopesView, type ProtectionService } from '@/lib/protection-scopes'
import { useReviewedMutation } from '@/lib/reviewed-mutation'

export function ProtectionScopesEditor({ service, selected, anon, onSelect, onBack }: { service: ProtectionService; selected?: ProtectionScopeSelection; anon: Anon | null; onSelect: (selection: ProtectionScopeSelection) => void; onBack: () => void }) {
  const [mutation, dispatch] = useReviewedMutation<ProtectionScopesView>()
  const [loadedFor, setLoadedFor] = useState('')
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useNavigationViewState('protectionScopes.query', '')
  const [kind, setKind] = useNavigationViewState('protectionScopes.kind', 'all')
  const [state, setState] = useNavigationViewState('protectionScopes.state', 'all')
  const [page, setPage] = useNavigationViewState('protectionScopes.page', 0)
  const applying = useRef(false)
  const { view, message, needsReload, revision, phase, loadFailed: failed } = mutation
  const busy = phase === 'loading'
  const saving = phase === 'submitting'
  const review = phase === 'reviewing' || phase === 'submitting'
  const reviewFocus = useInlineReviewFocus(review)
  const anonymous = !!anon
  const selectedKind = selected?.scopeKind
  const selectedID = selected?.id
  const observationKey = JSON.stringify([service, selectedKind, selectedID])

  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      dispatch({ type: 'LOAD_START', clearMessage: true })
      try {
        const response = await api(`/v1/fw-app/protection/scopes?service=${service}`, { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isProtectionScopesView(next, service)) throw new Error('invalid observations')
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_SUCCESS', view: next, clearNeedsReload: true })
          setLoadedFor(observationKey)
          const found = next.scopes.find((s) => s.kind === selectedKind && s.id === selectedID)
          const choices = selectedKind === 'system' ? ['on', 'off'] : ['on', 'inherit', 'exclude']
          setDraft(found && choices.includes(found.state) ? found.state : '')
        }
      } catch {
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_ERROR' })
        }
      }
    })()
    return () => controller.abort()
  }, [service, selectedKind, selectedID, anonymous, revision, observationKey, dispatch])

  const current = loadedFor === observationKey && view?.service === service ? view : null
  const { container, remember, record } = useRecordReturnFocus<HTMLDivElement>('protectionScopes.returnFocus', !selected, !busy && (!!current || failed))
  const heading = useRecordHeadingFocus(selected ? JSON.stringify([service, selected.scopeKind, selected.id]) : !record ? service : undefined)
  const scope = current?.scopes.find((s) => s.kind === selectedKind && s.id === selectedID)
  const changes = scope ? protectionScopeChanges(service, scope, draft) : null
  const rows = (current?.scopes ?? []).filter(
    (s) =>
      (kind === 'all' || s.kind === kind) &&
      (state === 'all' || s.state === state) &&
      (!query.trim() || [s.label, s.id, protectionScopeLabel(s)].join(' ').toLowerCase().includes(query.trim().toLowerCase())),
  )
  const pages = Math.max(1, Math.ceil(rows.length / 25))
  const activePage = Math.max(0, Math.min(page, pages - 1))
  const duplicate = (s: ProtectionScope) => current?.scopes.filter((other) => s.kind === other.kind && s.label === other.label).length !== 1
  const cancel = () => {
    if (scope) setDraft(['on', 'off', 'inherit', 'exclude'].includes(scope.state) ? scope.state : '')
    dispatch({ type: 'RESET_DRAFT' })
  }
  const apply = async () => {
    if (!scope || !changes?.valid || !changes.changed || phase !== 'reviewing' || anonymous || applying.current || needsReload) return
    applying.current = true
    dispatch({ type: 'SUBMIT_START' })
    try {
      const response = await api('/v1/fw-app/protection/scopes', {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(changes.patch),
      })
      if (!response.ok) {
        if (response.status === 400) {
          dispatch({
            type: 'SUBMIT_VALIDATION_ERROR',
            message: 'Choose a supported override for this scope; draft retained.',
          })
          return
        }
        dispatch({
          type: 'SUBMIT_LOCKED',
          message:
            response.status === 409
              ? 'Scope policy changed or is no longer available. Reload before applying; draft retained.'
              : 'Update outcome could not be confirmed. Reload before retrying; draft retained.',
        })
        return
      }
      const result = (await response.json()) as { scope: ProtectionScope }
      if (!isProtectionScope(result.scope) || result.scope.kind !== scope.kind || result.scope.id !== scope.id || result.scope.state !== changes.patch.state) {
        throw new Error('unconfirmed scope')
      }
      dispatch({
        type: 'UPDATE_VIEW',
        updater: (prev) =>
          prev
            ? {
                ...prev,
                scopes: prev.scopes.map((s) =>
                  s.kind === result.scope.kind && s.id === result.scope.id ? result.scope : s,
                ),
              }
            : prev,
      })
      dispatch({
        type: 'SUBMIT_SUCCESS',
        lockReload: false,
        message: 'Stored scope override verified by readback.',
      })
      setDraft(result.scope.state)
    } catch {
      dispatch({
        type: 'SUBMIT_LOCKED',
        message: 'Update outcome could not be confirmed. Reload before retrying; draft retained.',
      })
    } finally {
      applying.current = false
    }
  }

  if (anonymous) return <p className="text-sm text-muted-foreground">Protection scope editing is unavailable in anonymity mode.</p>
  return <div ref={container}><div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">{protectionServiceLabel(service)} · {selected ? 'scope override' : 'policy scopes'}</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload discards the current draft" onClick={() => dispatch({ type: 'RELOAD', explicit: true })}>Reload scope policies</Button></div>
    <p className="text-xs text-muted-foreground">Stored overrides only. Inherit removes this scope's override; Excluded explicitly opts this scope out. Missing settings remain Not configured. Global service activation and overlapping device, group or network policies can change effective behavior; enforcement is not verified.</p>
    <p className="text-xs text-muted-foreground">Reported global service: {current?.runtime_enabled == null ? 'Unknown' : current.runtime_enabled ? 'On' : 'Off'} · unchanged by scope edits</p>
    {failed ? <p role="status" className="text-sm text-destructive">Scope policies could not be loaded{current ? '; showing the previous response.' : '.'}</p> : null}
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {selected ? <Button size="sm" variant="ghost" disabled={saving} onClick={onBack}>Back</Button> : null}
    {busy && !current ? <ContentSkeleton label="Loading scope policies" rows={3} /> : selected ? scope ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      <div className="space-y-1 border-b px-4 py-3 text-sm"><h2 className="font-medium [overflow-wrap:anywhere]">{scope.label}</h2><p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{protectionScopeLabel(scope)} · {scope.id}</p><p>Stored setting: {protectionOverrideLabel(scope.state)}</p></div>
      {review && changes ? <div className="space-y-2 px-4 py-3 text-sm"><h3 data-review-heading tabIndex={-1} className="font-medium">Review scope override</h3><p className="[overflow-wrap:anywhere]">{protectionServiceLabel(service)} · {scope.label}: {protectionOverrideLabel(scope.state)} → {protectionOverrideLabel(draft)}</p><p className="text-xs text-muted-foreground">Only this scope's {protectionServiceLabel(service)} policy changes. Other settings and scope memberships are retained. Stored readback does not establish effective protection.</p></div> : <fieldset className="px-4 py-3" disabled={busy || saving || !scope.writable}><label className="space-y-1 text-sm"><span>Scope setting</span><select aria-label="Protection scope setting" className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft} onChange={(event) => setDraft(event.target.value)}><option value="" disabled>Choose explicit setting</option><option value="on">On override</option>{scope.kind === 'system' ? <option value="off">Off default</option> : <><option value="inherit">Inherit</option><option value="exclude">Excluded</option></>}</select></label></fieldset>}
      {!scope.writable ? <p className="px-4 py-2 text-xs text-muted-foreground">This policy is missing or has an unsupported shape; editing cannot preserve it.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || (!changes?.changed && !review)} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => dispatch({ type: 'EXIT_REVIEW' })}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply scope override'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !changes?.valid || !changes.changed} onClick={() => dispatch({ type: 'ENTER_REVIEW' })}>Review changes</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">Selected scope is unavailable in the returned inventory.</p> : current ? <>
      <div className="flex flex-wrap gap-2"><Input aria-label="Search protection scopes" placeholder="Search policy scopes" className="min-w-0 max-w-sm" value={query} maxLength={256} onChange={(event) => { setQuery(event.target.value); setPage(0) }} /><select aria-label="Policy scope kind" className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={kind} onChange={(event) => { setKind(event.target.value); setPage(0) }}>{[['all', 'All scope kinds'], ['system', 'System default'], ['device', 'Devices'], ['tag', 'Groups and tags'], ['network', 'Networks']].map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select><select aria-label="Policy override state" className="max-w-full rounded-md border bg-background px-2 py-1 text-xs" value={state} onChange={(event) => { setState(event.target.value); setPage(0) }}>{[['all', 'All settings'], ['on', 'On override'], ['off', 'Off default'], ['inherit', 'Inherit'], ['exclude', 'Excluded'], ['unset', 'Not configured'], ['unknown', 'Unknown']].map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select></div>
      <p className="text-xs text-muted-foreground">{rows.length} matching · {current.scopes.length} scopes returned{current.omitted ? ` · ${current.omitted} additional scopes omitted` : ''}. Counts describe stored settings, not protected devices.</p>
      <Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0">{rows.slice(activePage * 25, (activePage + 1) * 25).map((s) => <button key={`${s.kind}/${s.id}`} type="button" title={`${s.kind}: ${s.id}`} data-record-focus={JSON.stringify([service, s.kind, s.id])} onClick={() => { remember(JSON.stringify([service, s.kind, s.id])); onSelect({ service, scopeKind: s.kind, id: s.id }) }} className="block w-full space-y-1 px-4 py-3 text-left text-sm hover:bg-muted/30"><span className="block [overflow-wrap:anywhere]">{s.label}</span><span className="block text-xs text-muted-foreground [overflow-wrap:anywhere]">{protectionScopeLabel(s)} · {protectionOverrideLabel(s.state)}{duplicate(s) ? ` · ${s.id}` : ''}{s.writable ? '' : ' · Read-only'}</span></button>)}{!rows.length ? <p className="px-4 py-3 text-sm text-muted-foreground">No matching returned scopes.</p> : null}</CardContent></Card>
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => setPage(activePage - 1)}>Previous scopes</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next scopes</Button></div> : null}
      {current.missing_inventories?.length ? <details className="text-xs text-muted-foreground"><summary className="min-h-6 cursor-pointer">Some scope inventories were not supplied</summary><p className="pt-1">{current.missing_inventories.map((id) => ({ devices: 'Devices', tags: 'Groups', userTags: 'User tags', deviceTags: 'Device tags', ssidTags: 'SSID tags', networkProfiles: 'Networks' }[id] || 'Other scopes')).join(' · ')}. Their absence does not mean no overrides exist.</p></details> : null}
    </> : <p className="text-sm text-muted-foreground">Scoped policy reads are unavailable from this source.</p>}
  </div></div>
}
