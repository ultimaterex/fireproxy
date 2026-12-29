import { creationConfirmed } from '@/lib/creation-confirmation'
import { isQueueCreationView } from '@/lib/creation-inventory'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { regionScopeKey } from '@/lib/regions'
import { queueCreationChanges, type QueueCreationView } from '@/lib/queue-create'
import { useReviewedMutation } from '@/lib/reviewed-mutation'

export function QueueRuleCreate({ anon, onCreated }: { anon: Anon | null; onCreated: (id: string) => void }) {
  const heading = useRecordHeadingFocus('queue-create')
  const [savedNeedsReload, setSavedNeedsReload] = useNavigationViewState('queueCreate.needsReload', false)
  const [mutation, dispatch] = useReviewedMutation<QueueCreationView>({
    initialNeedsReload: savedNeedsReload,
    onNeedsReloadChange: setSavedNeedsReload,
  })
  const [type, setType] = useNavigationViewState('queueCreate.type', 'dns')
  const [target, setTarget] = useNavigationViewState('queueCreate.target', '')
  const [scope, setScope] = useNavigationViewState('queueCreate.scope', '')
  const [traffic, setTraffic] = useNavigationViewState('queueCreate.traffic', 'upload')
  const [priority, setPriority] = useNavigationViewState('queueCreate.priority', '4')
  const [rate, setRate] = useNavigationViewState('queueCreate.rate', '')
  const [discipline, setDiscipline] = useNavigationViewState('queueCreate.discipline', 'fq_codel')
  const [query, setQuery] = useNavigationViewState('queueCreate.scopeQuery', '')
  const { view, message, needsReload, revision, phase } = mutation
  const busy = phase === 'loading'
  const saving = phase === 'submitting'
  const review = phase === 'reviewing' || phase === 'submitting'
  const reviewFocus = useInlineReviewFocus(review)
  const applying = useRef(false)
  const anonymous = !!anon
  const countryMode = type === 'country'

  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      dispatch({ type: 'LOAD_START', clearMessage: true })
      try {
        const response = await api(`/v1/fw-app/queue/create${countryMode ? '?match=country' : ''}`, { signal: controller.signal })
        if (!response.ok) throw Error()
        const next: unknown = await response.json()
        if (!isQueueCreationView(next, countryMode)) throw new Error('invalid inventory')
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_SUCCESS', view: next })
        }
      } catch {
        if (!controller.signal.aborted) {
          dispatch({
            type: 'LOAD_ERROR',
            message: 'Queue creation inventory could not be refreshed. Previous response, if present, is retained.',
          })
        }
      }
    })()
    return () => controller.abort()
  }, [anonymous, revision, countryMode, dispatch])

  const change = view && countryMode === (view.match_type === 'country')
    ? queueCreationChanges(view, { type, target, scope, traffic, priority, rate, discipline })
    : null
  const scopes = (view?.scopes ?? []).filter(
    (item) =>
      regionScopeKey(item) === scope ||
      `${item.label} ${item.kind} ${item.id}`.toLowerCase().includes(query.trim().toLowerCase()),
  )

  const apply = async () => {
    if (!view || phase !== 'reviewing' || !change?.valid || needsReload || applying.current || anonymous) return
    applying.current = true
    dispatch({ type: 'SUBMIT_START' })
    try {
      const response = await api('/v1/fw-app/queue/create', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(change.patch),
      })
      if (!response.ok) {
        if (response.status === 400) {
          dispatch({
            type: 'SUBMIT_VALIDATION_ERROR',
            message: 'Check the match, exact scope and shaping values; draft retained.',
          })
          return
        }
        dispatch({
          type: 'SUBMIT_LOCKED',
          message:
            response.status === 409
              ? 'Inventory changed or a matching rule exists. Reload and inspect rules; draft retained.'
              : 'Creation outcome could not be confirmed. Reload and inspect rules before any further action.',
        })
        return
      }
      const result = (await response.json()) as { rule?: { rule: { id: string } } }
      if (
        !creationConfirmed('queue', result, change.patch, view.rules.map((row) => row.rule.id)) ||
        !result.rule?.rule?.id ||
        !/^[0-9]{1,20}$/.test(result.rule.rule.id)
      ) {
        dispatch({
          type: 'SUBMIT_LOCKED',
          message: 'Creation outcome could not be confirmed. Reload and inspect rules.',
        })
        return
      }
      dispatch({ type: 'SUBMIT_SUCCESS', lockReload: true })
      setTarget('')
      onCreated(result.rule.rule.id)
    } catch {
      dispatch({
        type: 'SUBMIT_LOCKED',
        message: 'Creation outcome could not be confirmed. Reload and inspect rules before any further action.',
      })
    } finally {
      applying.current = false
    }
  }

  if (anonymous) return <p className="text-sm text-muted-foreground">Queue creation is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Create queue rule</h1><Button size="sm" variant="secondary" disabled={busy || saving} onClick={() => dispatch({ type: 'RELOAD', explicit: true })}>Reload creation inventory</Button></div>
    <p className="text-xs text-muted-foreground">Create one enabled QoS rule with a positive rate cap. Both connection directions are matched; upload/download selects the shaping direction. Smart Queue global settings are unchanged. Platform support, allocation limits and effective shaping are not verified by stored readback.</p>
    {needsReload ? <p className="text-xs text-muted-foreground">Reload creation inventory explicitly and inspect existing rules before another creation. Returning here or changing match type does not clear this requirement.</p> : null}
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading queue rule inventory" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && change ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review new queue rule</h2><dl className="space-y-2">{[['Match', `${type.toUpperCase()} ${change.target}`], ['Scope', `${change.scope?.label} · ${change.scope?.kind} ${change.scope?.id}`], ['Shaping', `${traffic} · priority ${priority} · ${rate} Mbps · ${discipline}`], ['Connection direction', 'Both directions'], ['Schedule', 'No recurrence or expiry is requested; edit the stored rule afterward if needed.']].map(([label, value]) => <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{value}</dd></div>)}</dl><p className="text-xs text-muted-foreground">{countryMode ? "The router may activate or prepare country IP location sets. Stored readback does not verify that preparation or actual shaping; IP location is not physical device location. " : ""}Matching paused or managed QoS rules found during preflight prevent creation; a different cap or priority does not make a new match. Creation is attempted once. An uncertain outcome requires reloading and inspecting existing rules. Other writers can race with preflight.</p></div> : <fieldset disabled={busy || saving} className="grid min-w-0 gap-3 px-4 py-3 sm:grid-cols-2">
        <label className="min-w-0 space-y-1 text-sm"><span>Match type</span><select aria-label="New queue match type" className="block w-full rounded-md border bg-background px-2 py-1.5" value={type} onChange={(event) => setType(event.target.value)}><option value="dns">DNS domain</option><option value="ip">IP address / CIDR</option><option value="country">Country / region</option></select></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Target</span>{countryMode ? <select aria-label="New queue country" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5" value={target} onChange={(event) => setTarget(event.target.value)}><option value="">Choose a reported country code</option>{target && !view.countries?.includes(target) ? <option value={target} disabled>Selection not reported</option> : null}{view.countries?.map((code) => <option key={code} value={code}>{code}</option>)}</select> : <Input aria-label="New queue target" maxLength={253} value={target} onChange={(event) => setTarget(event.target.value)} placeholder={type === 'dns' ? 'example.test' : '192.0.2.0/24'} />}</label>
        <p className="text-xs text-muted-foreground sm:col-span-2">{countryMode ? "Country matching uses the router's reported IP location sets. This is not a device's physical location; VPNs, shared hosting and source-data gaps can change coverage. Creating the rule may activate country-set preparation; stored readback does not confirm its completion." : "DNS uses the router's domain matching, without an exact-host-only guarantee. Wildcard syntax is unavailable here. IP networks are normalized to their network address; the concrete value is shown in review."}</p>
        <label className="min-w-0 space-y-1 text-sm"><span>Search scopes</span><Input aria-label="Search new queue scopes" maxLength={256} value={query} onChange={(event) => setQuery(event.target.value)} /></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Target scope</span><select aria-label="New queue target scope" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5" value={scope} onChange={(event) => setScope(event.target.value)}><option value="" disabled>Choose an explicit scope</option>{scope && !view.scopes.some((item) => regionScopeKey(item) === scope) ? <option value={scope}>Selected scope no longer reported · {scope}</option> : null}{scopes.map((item) => <option key={regionScopeKey(item)} value={regionScopeKey(item)}>{item.label} · {item.kind}{item.tag_type ? `/${item.tag_type}` : ''}</option>)}</select></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Shaping direction</span><select aria-label="New queue shaping direction" className="block w-full rounded-md border bg-background px-2 py-1.5" value={traffic} onChange={(event) => setTraffic(event.target.value)}><option value="upload">Upload</option><option value="download">Download</option></select></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Priority</span><select aria-label="New queue priority" className="block w-full rounded-md border bg-background px-2 py-1.5" value={priority} onChange={(event) => setPriority(event.target.value)}><option value="2">High (2)</option><option value="4">Regular (4)</option><option value="6">Low (6)</option></select></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Rate cap (Mbps)</span><Input aria-label="New queue cap Mbps" type="number" min="0" max="10240" step="any" value={rate} onChange={(event) => setRate(event.target.value)} /></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Discipline</span><select aria-label="New queue discipline" className="block w-full rounded-md border bg-background px-2 py-1.5" value={discipline} onChange={(event) => setDiscipline(event.target.value)}><option value="fq_codel">FQ-CoDel</option><option value="cake">CAKE</option></select></label>
      </fieldset>}
      {countryMode && !view.country_vocabulary ? <p className="px-4 py-2 text-xs text-muted-foreground">The supported country list is unavailable. Country creation is disabled; DNS and IP rules remain separate choices.</p> : null}
      {countryMode && view.country_match_unknown ? <p className="px-4 py-2 text-xs text-muted-foreground">Existing multi-target or negated country QoS rules prevent safe duplicate checks. Country creation is disabled.</p> : null}
      {change?.duplicate ? <p className="px-4 py-2 text-xs text-muted-foreground">A matching QoS rule already exists, including paused or managed rules. Manage that rule separately.</p> : null}
      {!view.writable ? <p className="px-4 py-2 text-xs text-muted-foreground">Creation requires untruncated inventories, room for one more reported rule and a reported target identity.</p> : null}
      {view.missing_inventories?.length ? <p className="px-4 py-2 text-xs text-muted-foreground">Some scope inventories were not reported. Only reported identities can be selected.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving} onClick={() => { setTarget(''); dispatch({ type: 'RESET_DRAFT' }) }}>Cancel creation draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => dispatch({ type: 'EXIT_REVIEW' })}>Edit creation draft</Button><Button size="sm" disabled={saving || busy || needsReload || !change?.valid} onClick={() => void apply()}>{saving ? 'Creating…' : 'Create queue rule'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !change?.valid} onClick={() => dispatch({ type: 'ENTER_REVIEW' })}>Review queue creation</Button>}</div>
    </CardContent></Card> : null}
  </div>
}
