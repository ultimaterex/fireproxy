import { creationConfirmed } from '@/lib/creation-confirmation'
import { isAppBlockCreationView } from '@/lib/creation-inventory'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useEffect, useRef } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { appBlockDraftChanges, appBlockScopeKey, type AppBlockCreationView, type AppBlockCreateResult } from '@/lib/app-block-create'
import { regionDirectionLabel } from '@/lib/regions'
import { useReviewedMutation } from '@/lib/reviewed-mutation'

export function AppBlockCreate({ anon, onCancel, onRule }: { anon: Anon | null; onCancel: () => void; onRule: (id: string) => void }) {
  const [savedNeedsReload, setSavedNeedsReload] = useNavigationViewState('app-block.needsReload', false)
  const [mutation, dispatch] = useReviewedMutation<AppBlockCreationView>({
    initialNeedsReload: savedNeedsReload,
    onNeedsReloadChange: setSavedNeedsReload,
  })
  const [app, setApp] = useNavigationViewState('app-block.app', '')
  const [scope, setScope] = useNavigationViewState('app-block.scope', '')
  const [direction, setDirection] = useNavigationViewState('app-block.direction', 'outbound')
  const [query, setQuery] = useNavigationViewState('app-block.query', '')
  const [scopeQuery, setScopeQuery] = useNavigationViewState('app-block.scopeQuery', '')
  const [createdID, setCreatedID] = useNavigationViewState('app-block.createdID', '')
  const { view, message, needsReload, revision, phase, loadFailed: failed } = mutation
  const busy = phase === 'loading'
  const saving = phase === 'submitting'
  const review = phase === 'reviewing' || phase === 'submitting'
  const reviewFocus = useInlineReviewFocus(review)
  const heading = useRecordHeadingFocus('app-block-create')
  const applying = useRef(false)
  const anonymous = !!anon

  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      dispatch({ type: 'LOAD_START' })
      try {
        const response = await api('/v1/fw-app/protection/app-blocks', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isAppBlockCreationView(next)) throw new Error('invalid inventory')
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_SUCCESS', view: next, clearMessageOnExplicit: true })
        }
      } catch {
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_ERROR', lockReload: false })
        }
      }
    })()
    return () => controller.abort()
  }, [anonymous, revision, dispatch])

  const change = view ? appBlockDraftChanges(view, { app, scope, direction }) : null
  const apps = (view?.apps ?? []).filter((id) => id === app || id.toLowerCase().includes(query.trim().toLowerCase()))
  const scopes = (view?.scopes ?? []).filter(
    (entry) =>
      appBlockScopeKey(entry) === scope ||
      `${entry.label} ${entry.kind} ${entry.id}`.toLowerCase().includes(scopeQuery.trim().toLowerCase()),
  )
  const cancel = () => {
    setApp('')
    setScope('')
    setDirection('outbound')
    setQuery('')
    setScopeQuery('')
    dispatch({ type: 'RESET_DRAFT' })
    onCancel()
  }
  const apply = async () => {
    if (anonymous || phase !== 'reviewing' || !change?.valid || failed || needsReload || applying.current) return
    applying.current = true
    dispatch({ type: 'SUBMIT_START' })
    try {
      const response = await api('/v1/fw-app/protection/app-blocks', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(change.patch),
      })
      if (!response.ok) {
        dispatch({
          type: 'SUBMIT_LOCKED',
          message:
            response.status === 409
              ? 'App capabilities, scopes or rules changed, or a matching block already exists. Reload and inspect category rules before trying again. Draft retained.'
              : response.status === 400
                ? 'This app, scope or direction was rejected. Reload before reviewing the retained draft.'
                : 'Creation outcome could not be confirmed. Reload and inspect category rules before any further action. Draft retained.',
        })
        return
      }
      const result = (await response.json()) as AppBlockCreateResult
      if (!creationConfirmed('app', result, change.patch) || !result.rule?.rule.id || !/^[0-9]{1,20}$/.test(result.rule.rule.id)) {
        throw new Error('unconfirmed')
      }
      dispatch({
        type: 'SUBMIT_SUCCESS',
        view: result.view,
        lockReload: true,
        message: 'Stored app block verified by readback. Effective blocking and cloud bundle readiness are not verified.',
      })
      setCreatedID(result.rule.rule.id)
      setApp('')
    } catch {
      dispatch({
        type: 'SUBMIT_LOCKED',
        message: 'Creation outcome could not be confirmed. Reload and inspect category rules before any further action. Draft retained.',
      })
    } finally {
      applying.current = false
    }
  }

  if (anonymous) return <p className="text-sm text-muted-foreground">App block creation is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Add app block</h1><Button size="sm" variant="secondary" disabled={busy || saving} onClick={() => dispatch({ type: 'RELOAD', explicit: true })}>Reload app capabilities</Button></div>
    <p className="text-xs text-muted-foreground">Choose an app explicitly reported as supporting access control. Cached app capabilities do not establish native category support, entitlement or effective blocking. App target data may need preparation by the box.</p>
    {failed ? <p role="status" className="text-sm text-destructive">App block inventory could not be refreshed{view ? '; previous inventory retained. Creation is unavailable until reload succeeds.' : '.'}</p> : null}
    {message ? <p role="status" className="text-sm [overflow-wrap:anywhere]">{message}</p> : null}
    {needsReload ? <p className="text-xs text-muted-foreground">A creation was attempted. Reload explicitly and inspect category rules before another attempt; returning to this page does not retry it.</p> : null}
    {createdID ? <Button data-app-created-rule-trigger size="sm" variant="ghost" disabled={saving} onClick={() => onRule(createdID)}>Open created rule {createdID}</Button> : null}
    {busy && !view ? <ContentSkeleton label="Loading reported app capabilities" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3">
      {review ? <div className="space-y-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review new app block</h2><dl className="space-y-2">{[['App', app], ['Scope', `${change?.scope?.label ?? 'Unavailable'} · ${change?.scope?.kind ?? ''} ${change?.scope?.id ?? ''}${change?.scope?.tag_type ? ` / ${change.scope.tag_type}` : ''}`], ['Direction', regionDirectionLabel(direction)], ['Action', 'Create one enabled app block']].map(([label, value]) => <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{value}</dd></div>)}</dl><p className="text-xs text-muted-foreground">Existing paused or managed matching blocks prevent creation. The box is checked again before a single creation attempt. Stored readback confirms configuration; cloud target preparation and effective enforcement remain unverified.</p></div> : <fieldset disabled={busy || saving} className="min-w-0 space-y-3">
        <label className="block space-y-1 text-sm"><span>Search reported apps</span><Input aria-label="Search reported apps" maxLength={256} value={query} onChange={(event) => setQuery(event.target.value)} /></label>
        <label className="block space-y-1 text-sm"><span>App</span><select aria-label="App to block" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5" value={app} onChange={(event) => setApp(event.target.value)}><option value="" disabled>Choose a reported ACL app</option>{app && !view.apps.includes(app) ? <option value={app}>Selected app no longer reported</option> : null}{apps.map((id) => <option key={id} value={id}>{id}</option>)}</select></label>
        <label className="block space-y-1 text-sm"><span>Search target scopes</span><Input aria-label="Search app target scopes" maxLength={256} value={scopeQuery} onChange={(event) => setScopeQuery(event.target.value)} /></label>
        <label className="block space-y-1 text-sm"><span>Scope</span><select aria-label="App target scope" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5" value={scope} onChange={(event) => setScope(event.target.value)}><option value="" disabled>Choose an explicit target scope</option>{scope && !view.scopes.some((entry) => appBlockScopeKey(entry) === scope) ? <option value={scope}>Selected scope no longer reported</option> : null}{scopes.map((entry) => <option key={appBlockScopeKey(entry)} value={appBlockScopeKey(entry)}>{entry.label} · {entry.kind}{entry.tag_type ? `/${entry.tag_type}` : ''} · {entry.id}</option>)}</select></label>
        <label className="block space-y-1 text-sm"><span>Direction</span><select aria-label="App rule direction" className="block w-full rounded-md border bg-background px-2 py-1.5" value={direction} onChange={(event) => setDirection(event.target.value)}>{['outbound', 'bidirection'].map((value) => <option key={value} value={value}>{regionDirectionLabel(value)}</option>)}</select></label>
      </fieldset>}
      {!view.capability_available ? <p className="text-xs text-muted-foreground">Complete app capability metadata is unavailable.</p> : !view.apps.length ? <p className="text-xs text-muted-foreground">No app explicitly reports ACL support in this response.</p> : null}
      {!view.writable ? <p className="text-xs text-muted-foreground">Creation requires complete app capability, policy and selectable scope inventories without unresolved target matching.</p> : null}
      {view.missing_inventories?.length ? <p className="text-xs text-muted-foreground">Some scope inventories were not returned. Only exact reported identities can be selected.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t pt-3"><Button size="sm" variant="ghost" disabled={saving} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => dispatch({ type: 'EXIT_REVIEW' })}>Edit draft</Button><Button size="sm" disabled={busy || saving || failed || needsReload || !change?.valid} onClick={() => void apply()}>{saving ? 'Creating…' : 'Create app block'}</Button></> : <Button size="sm" disabled={busy || saving || failed || needsReload || !change?.valid} onClick={() => dispatch({ type: 'ENTER_REVIEW' })}>Review app block</Button>}</div>
    </CardContent></Card> : null}
  </div>
}
