import { creationConfirmed } from '@/lib/creation-confirmation'
import { isDNSCreationView } from '@/lib/creation-inventory'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useId, useRef } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { regionScopeKey } from '@/lib/regions'
import { dnsCreationChanges, type DNSCreationView } from '@/lib/dns-create'
import { useReviewedMutation, type ReviewedMutationAction } from '@/lib/reviewed-mutation'

export async function submitDNSRecordCreation(
  patch: Record<string, unknown>,
  existingRuleIds: string[],
): Promise<{ action: ReviewedMutationAction<DNSCreationView>; createdId?: string }> {
  try {
    const response = await api('/v1/fw-app/services/dns/create', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(patch),
    })
    if (!response.ok) {
      if (response.status === 400) {
        return {
          action: {
            type: 'SUBMIT_VALIDATION_ERROR',
            message: 'Check the domain, literal IP answer, notes and exact scope; draft retained.',
          },
        }
      }
      return {
        action: {
          type: 'SUBMIT_LOCKED',
          message:
            response.status === 409
              ? 'Inventory changed or a matching rule exists. Reload and inspect rules; draft retained.'
              : 'Creation outcome could not be confirmed. Reload and inspect rules before any further action.',
        },
      }
    }
    const result = (await response.json()) as { record?: { id: string } }
    if (!creationConfirmed('dns', result, patch, existingRuleIds) || !result.record?.id) {
      return {
        action: {
          type: 'SUBMIT_LOCKED',
          message: 'Creation outcome could not be confirmed. Reload and inspect rules.',
        },
      }
    }
    return {
      action: { type: 'SUBMIT_SUCCESS', lockReload: true },
      createdId: result.record.id,
    }
  } catch {
    return {
      action: {
        type: 'SUBMIT_LOCKED',
        message: 'Creation outcome could not be confirmed. Reload and inspect rules before any further action.',
      },
    }
  }
}

export function DNSRecordCreate({ anon, onCreated }: { anon: Anon | null; onCreated: (id: string) => void }) {
  const heading = useRecordHeadingFocus('dns-create')
  const [savedNeedsReload, setSavedNeedsReload] = useNavigationViewState('dnsCreate.needsReload', false)
  const [mutation, dispatch] = useReviewedMutation<DNSCreationView>({
    initialNeedsReload: savedNeedsReload,
    onNeedsReloadChange: setSavedNeedsReload,
  })
  const [domain, setDomain] = useNavigationViewState('dnsCreate.domain', '')
  const [answer, setAnswer] = useNavigationViewState('dnsCreate.answer', '')
  const [notes, setNotes] = useNavigationViewState('dnsCreate.notes', '')
  const [scope, setScope] = useNavigationViewState('dnsCreate.scope', '')
  const [query, setQuery] = useNavigationViewState('dnsCreate.scopeQuery', '')
  const [savedAction, setAction] = useNavigationViewState('dnsCreate.action', 'address')
  const action = savedAction === 'resolve' ? 'resolve' : 'address'
  const resolver = action === 'resolve'
  const errorsID = useId()
  const { view, message, needsReload, revision, phase } = mutation
  const busy = phase === 'loading'
  const saving = phase === 'submitting'
  const review = phase === 'reviewing' || phase === 'submitting'
  const reviewFocus = useInlineReviewFocus(review)
  const applying = useRef(false)
  const anonymous = !!anon

  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      dispatch({ type: 'LOAD_START', clearMessage: true })
      try {
        const response = await api('/v1/fw-app/services/dns/create', { signal: controller.signal })
        if (!response.ok) throw Error()
        const next: unknown = await response.json()
        if (!isDNSCreationView(next)) throw new Error('invalid inventory')
        if (!controller.signal.aborted) {
          dispatch({ type: 'LOAD_SUCCESS', view: next })
        }
      } catch {
        if (!controller.signal.aborted) {
          dispatch({
            type: 'LOAD_ERROR',
            message: 'DNS creation inventory could not be refreshed. Previous response, if present, is retained.',
          })
        }
      }
    })()
    return () => controller.abort()
  }, [anonymous, revision, dispatch])

  const change = view ? dnsCreationChanges(view, { domain, answer, notes, scope, action }) : null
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
      const outcome = await submitDNSRecordCreation(
        change.patch,
        view.rules.map((row) => row.rule.id),
      )
      dispatch(outcome.action)
      if (outcome.createdId) {
        setDomain('')
        setAnswer('')
        setNotes('')
        onCreated(outcome.createdId)
      }
    } finally {
      applying.current = false
    }
  }

  if (anonymous) return <p className="text-sm text-muted-foreground">DNS creation is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">{resolver ? 'Create DNS resolver rule' : 'Create DNS mapping'}</h1><Button size="sm" variant="secondary" disabled={busy || saving} onClick={() => dispatch({ type: 'RELOAD', explicit: true })}>Reload creation inventory</Button></div>
    <p className="text-xs text-muted-foreground">{resolver ? 'Create an enabled DNS domain rule forwarding matching queries to one literal IPv4 or IPv6 upstream resolver in an explicit scope.' : 'Create one enabled DNS domain mapping to one literal IPv4 or IPv6 address in an explicit scope.'} This source does not establish exact-host-only matching. Other record types, wildcard syntax and multiple answers are unavailable in this form.</p>
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading DNS rule inventory" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && change ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">{resolver ? 'Review new DNS resolver rule' : 'Review new DNS mapping'}</h2><dl className="space-y-2">{[['Domain', change.domain || 'Invalid'], [resolver ? 'Upstream resolver IP' : 'Literal answer', change.answer || 'Invalid'], ['Scope', `${change.scope?.label} · ${change.scope?.kind} ${change.scope?.id}`], ['Notes', notes || 'None'], ['DNS query behavior', resolver ? 'Matching DNS queries may be sent to this upstream resolver. This does not return the resolver IP as an address answer.' : 'A/AAAA address mapping; other query types receive NODATA instead of forwarding upstream.']].map(([label, value]) => <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{value}</dd></div>)}</dl><p className="text-xs text-muted-foreground">Matching paused or managed address/resolver rules prevent creation. A different answer, resolver or creation kind does not bypass this guard. Creation is attempted once. An uncertain outcome requires reloading and inspecting existing rules. Other writers can race with preflight.</p></div> : <fieldset disabled={busy || saving} className="grid min-w-0 gap-3 px-4 py-3 sm:grid-cols-2">
        <label className="min-w-0 space-y-1 text-sm sm:col-span-2"><span>DNS rule kind</span><select aria-label="New DNS rule kind" className="block w-full rounded-md border bg-background px-2 py-1.5" value={action} onChange={(event) => { setAction(event.target.value); setAnswer('') }}><option value="address">Literal address mapping</option><option value="resolve">Forward to upstream resolver</option></select></label>
        <label className="min-w-0 space-y-1 text-sm"><span>DNS domain</span><Input aria-label="New DNS domain" aria-invalid={!!domain && !!change?.errors.domain} aria-describedby={`${errorsID}-domain`} aria-required="true" maxLength={253} value={domain} onChange={(event) => setDomain(event.target.value)} placeholder="example.test" /><span id={`${errorsID}-domain`} className="block text-xs text-destructive">{!!domain && !!change?.errors.domain ? change?.errors.domain : null}</span></label>
        <label className="min-w-0 space-y-1 text-sm"><span>{resolver ? 'Upstream resolver IP' : 'Literal IP answer'}</span><Input aria-label={resolver ? 'New DNS resolver IP' : 'New DNS answer'} aria-invalid={!!answer && !!change?.errors.answer} aria-describedby={`${errorsID}-answer`} aria-required="true" maxLength={64} value={answer} onChange={(event) => setAnswer(event.target.value)} placeholder="192.0.2.10" /><span id={`${errorsID}-answer`} className="block text-xs text-destructive">{!!answer && !!change?.errors.answer ? change?.errors.answer : null}</span></label>
        <p className="text-xs text-muted-foreground sm:col-span-2">The domain and address are normalized in review. The router requests DNS reconfiguration; caches can retain earlier replies. {resolver ? 'Matching queries can be forwarded to the selected resolver, including query types beyond A/AAAA. Resolver reachability, fallback, encryption and query outcomes are not verified here.' : 'Non-A/AAAA queries receive NODATA instead of forwarding upstream.'} Stored readback does not verify DNS behavior or effective scope.</p>
        <label className="min-w-0 space-y-1 text-sm"><span>Search scopes</span><Input aria-label="Search new DNS scopes" maxLength={256} value={query} onChange={(event) => setQuery(event.target.value)} /></label>
        <label className="min-w-0 space-y-1 text-sm"><span>Target scope</span><select aria-label="New DNS target scope" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5" value={scope} onChange={(event) => setScope(event.target.value)}><option value="" disabled>Choose an explicit scope</option>{scope && !view.scopes.some((item) => regionScopeKey(item) === scope) ? <option value={scope} disabled>Selected scope no longer reported</option> : null}{scopes.map((item) => <option key={regionScopeKey(item)} value={regionScopeKey(item)}>{item.label} · {item.kind}{item.tag_type ? `/${item.tag_type}` : ''}</option>)}</select></label>
        <label className="min-w-0 space-y-1 text-sm sm:col-span-2"><span>Notes</span><Input aria-label="New DNS notes" aria-invalid={!!notes && !!change?.errors.notes} aria-describedby={`${errorsID}-notes`} value={notes} onChange={(event) => setNotes(event.target.value)} /><span id={`${errorsID}-notes`} className="block text-xs text-destructive">{!!notes && !!change?.errors.notes ? change?.errors.notes : null}</span></label><p className="text-xs text-muted-foreground sm:col-span-2">Notes up to 200 UTF-8 bytes. Creation has no recurrence or expiry; effective DNS inheritance and overlap are unverified.</p>
      </fieldset>}
      {change?.duplicate ? <p className="px-4 py-2 text-xs text-muted-foreground">A matching DNS address or resolver rule already exists, including paused or managed rules. Manage that rule separately.</p> : null}
      {!view.writable ? <p className="px-4 py-2 text-xs text-muted-foreground">Creation requires untruncated inventories, room for one more reported rule and a reported target identity.</p> : null}
      {view.missing_inventories?.length ? <p className="px-4 py-2 text-xs text-muted-foreground">Some scope inventories were not reported. Only reported identities can be selected.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving} onClick={() => { setDomain(''); setAnswer(''); setNotes(''); dispatch({ type: 'RESET_DRAFT' }) }}>Cancel creation draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => dispatch({ type: 'EXIT_REVIEW' })}>Edit creation draft</Button><Button size="sm" disabled={saving || busy || needsReload || !change?.valid} onClick={() => void apply()}>{saving ? 'Creating…' : resolver ? 'Create DNS resolver rule' : 'Create DNS mapping'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !change?.valid} onClick={() => dispatch({ type: 'ENTER_REVIEW' })}>Review DNS creation</Button>}</div>
    </CardContent></Card> : null}
  </div>
}
