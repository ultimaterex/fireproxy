import { creationConfirmed } from '@/lib/creation-confirmation'
import { isRegionsView } from '@/lib/creation-inventory'
import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Flag } from '@/components/Flag'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { countryLabel } from '@/lib/countries'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ruleScheduleLabel } from '@/lib/rule-metadata'
import { regionDirectionLabel, regionDraftChanges, regionScopeKey, type RegionsView } from '@/lib/regions'

export function RegionControls({ anon, onRules }: { anon: Anon | null; onRules: () => void }) {
  const [view, setView] = useState<RegionsView | null>(null)
  const [busy, setBusy] = useState(true), [saving, setSaving] = useState(false), [failed, setFailed] = useState(false)
  const [message, setMessage] = useState(''), [review, setReview] = useState(false), [revision, setRevision] = useState(0)
  const [needsReload, setNeedsReload] = useNavigationViewState('regions.needsReload', false)
  const acknowledgeReload = useRef(false)
  const [mode, setMode] = useNavigationViewState('regions.mode', 'rules')
  const [country, setCountry] = useNavigationViewState('regions.country', '')
  const [scope, setScope] = useNavigationViewState('regions.scope', '')
  const [direction, setDirection] = useNavigationViewState('regions.direction', 'bidirection')
  const [countryQuery, setCountryQuery] = useNavigationViewState('regions.countryQuery', '')
  const [scopeQuery, setScopeQuery] = useNavigationViewState('regions.scopeQuery', '')
  const [ruleQuery, setRuleQuery] = useNavigationViewState('regions.ruleQuery', '')
  const [page, setPage] = useNavigationViewState('regions.page', 0)
  const reviewFocus = useInlineReviewFocus(review)
  const heading = useRecordHeadingFocus('region-controls')
  const applying = useRef(false), anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    const explicitReload = acknowledgeReload.current; acknowledgeReload.current = false
    if (anonymous) return () => controller.abort()
    void (async () => {
      setBusy(true); setFailed(false); setMessage('')
      try {
        const response = await api('/v1/fw-app/protection/regions', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json(); if (!isRegionsView(next)) throw new Error('invalid inventory')
        if (!controller.signal.aborted) { setView(next); setReview(false); if (explicitReload) setNeedsReload(false) }
      } catch { if (!controller.signal.aborted) { setFailed(true); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setBusy(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision, setNeedsReload])
  const draft = { country, scope, direction }, change = view ? regionDraftChanges(view, draft) : null
  const countries = (view?.countries ?? []).filter(code => !countryQuery.trim() || `${countryLabel(code)} ${code}`.toLowerCase().includes(countryQuery.trim().toLowerCase())).sort((a, b) => countryLabel(a).localeCompare(countryLabel(b)))
  const scopes = (view?.scopes ?? []).filter(entry => regionScopeKey(entry) === scope || !scopeQuery.trim() || `${entry.label} ${entry.kind} ${entry.id}`.toLowerCase().includes(scopeQuery.trim().toLowerCase()))
  const rows = (view?.rules ?? []).filter(row => !ruleQuery.trim() || [row.rule.target, countryLabel(row.rule.target), row.rule.scopeLabel, row.rule.id, row.rule.action].join(' ').toLowerCase().includes(ruleQuery.trim().toLowerCase()))
  const pages = Math.max(1, Math.ceil(rows.length / 25)), activePage = Math.max(0, Math.min(page, pages - 1))
  const cancel = () => { setReview(false); setCountry(''); setMode('rules'); setMessage('') }
  const apply = async () => {
    if (!view || !change?.valid || !review || applying.current || busy || needsReload || anonymous) return
    applying.current = true; setSaving(true); setNeedsReload(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/protection/regions', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(change.patch) })
      if (!response.ok) {
        setMessage(response.status === 409 ? 'Region rules changed or a matching rule already exists. Reload before applying; selections retained.' : response.status === 400 ? 'Choose a supported region, exact scope and direction.' : 'Creation outcome could not be confirmed. Reload and inspect existing rules before any further action.')
        return
      }
      const result = await response.json() as { view: RegionsView; rule?: { rule?: { id?: string } } }
      if (!creationConfirmed('region',result,change.patch,view.rules.map(row=>row.rule.id)) || !result.rule?.rule?.id || !/^[0-9]{1,20}$/.test(result.rule.rule.id) || !result.view || !/^[a-f0-9]{64}$/.test(result.view.revision) || !Array.isArray(result.view.rules) || !Array.isArray(result.view.scopes)) throw new Error('unconfirmed')
      setView(result.view); setReview(false); setMode('rules'); setPage(0); setMessage('Stored region block verified by readback. Effective blocking is not verified.')
    } catch { setNeedsReload(true); setMessage('Creation outcome could not be confirmed. Reload and inspect existing rules before any further action.') }
    finally { applying.current = false; setSaving(false) }
  }
  if (anonymous) return <p className="text-sm text-muted-foreground">Region controls are unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Region rules</h1><Button size="sm" variant="secondary" disabled={busy || saving} title="Reload source state; keep draft selections" onClick={() => { acknowledgeReload.current = true; setRevision(value => value + 1) }}>Reload region rules</Button></div>
    <p className="text-xs text-muted-foreground">Configured country rules, including paused and scoped rules. A reported rule does not establish global or effective blocking. Existing allow rules, schedules and overlaps can change behavior.</p>
    <div className="flex flex-wrap gap-2"><Button size="sm" variant={mode === 'rules' ? 'secondary' : 'ghost'} disabled={saving} onClick={() => { setMode('rules'); setReview(false) }}>Reported rules</Button><Button data-review-return size="sm" variant={mode === 'add' ? 'secondary' : 'ghost'} disabled={saving} onClick={() => { setMode('add'); setReview(false) }}>Add region block</Button><Button size="sm" variant="ghost" disabled={saving} onClick={onRules}>Open Rules</Button></div>
    {failed ? <p role="status" className="text-sm text-destructive">Region configuration could not be refreshed{view ? '; showing the previous response.' : '.'}</p> : null}
    {needsReload ? <p className="text-xs text-muted-foreground">Reload region rules explicitly and inspect reported rules before another creation. Returning here or switching views does not clear this requirement.</p> : null}
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {busy && !view ? <ContentSkeleton label="Loading configured regions" rows={3} /> : view ? mode !== 'add' ? <>
      <Input aria-label="Search region rules" placeholder="Search regions, scopes or rule IDs" value={ruleQuery} maxLength={256} onChange={event => { setRuleQuery(event.target.value); setPage(0) }} />
      <p className="text-xs text-muted-foreground">{rows.length} matching · {view.rules.length} reported rules{view.rules_omitted ? ` · ${view.rules_omitted} additional rules omitted` : ''}</p>
      <Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0">{rows.slice(activePage * 25, (activePage + 1) * 25).map(row => <div key={row.rule.id} className="space-y-1 px-4 py-3 text-sm"><p className="flex items-center gap-2"><Flag cc={row.rule.target} /><span>{countryLabel(row.rule.target)} ({row.rule.target})</span></p><p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{row.rule.action || 'Action unknown'} · {row.rule.disabled ? 'Paused' : 'Not paused'} · {regionDirectionLabel(row.rule.direction)} · Rule {row.rule.id}{row.rule.readOnly ? ' · Read-only owner' : ''}</p><p className="[overflow-wrap:anywhere]">{row.scope_known ? row.rule.scopeLabel : 'Scope not fully identified'}</p><p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{ruleScheduleLabel(row.rule)}</p></div>)}{!rows.length ? <p className="px-4 py-3 text-sm text-muted-foreground">No matching reported country rules.</p> : null}</CardContent></Card>
      {pages > 1 ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage === 0} onClick={() => setPage(activePage - 1)}>Previous region rules</Button><span>Page {activePage + 1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage + 1 >= pages} onClick={() => setPage(activePage + 1)}>Next region rules</Button></div> : null}
    </> : <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review new region block</h2><dl className="space-y-2">{[['Region', `${countryLabel(country)} (${country})`], ['Scope', `${change?.scope?.label || 'Unavailable'} · ${change?.scope?.kind || ''} ${change?.scope?.id || ''}`], ['Direction', regionDirectionLabel(direction)], ['Action', 'Create one enabled country block']].map(([label, value]) => <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd className="[overflow-wrap:anywhere]">{value}</dd></div>)}</dl><p className="text-xs text-muted-foreground">Existing rules are not deliberately resumed or removed. Matching paused rules found during preflight prevent this addition. Creation is attempted once; an uncertain outcome requires reloading and checking existing rules. Stored readback is not proof of effective enforcement.</p></div> : <fieldset disabled={busy || saving} className="min-w-0 space-y-3 px-4 py-3">
        <div className="space-y-2"><label className="block space-y-1 text-sm"><span>Search target scopes</span><Input aria-label="Search region target scopes" placeholder="Device, group or network" value={scopeQuery} maxLength={256} onChange={event => setScopeQuery(event.target.value)} /></label><select aria-label="Region target scope" className="block w-full max-w-full rounded-md border bg-background px-2 py-1.5 text-sm" value={scope} onChange={event => setScope(event.target.value)}><option value="" disabled>Choose an explicit target scope</option>{scope && !view.scopes.some(entry => regionScopeKey(entry) === scope) ? <option value={scope}>Selected scope no longer reported · {scope}</option> : null}{scopes.map(entry => <option key={regionScopeKey(entry)} value={regionScopeKey(entry)}>{entry.label} · {entry.kind}{entry.tag_type ? `/${entry.tag_type}` : ''}</option>)}</select></div>
        <label className="block space-y-1 text-sm"><span>Direction</span><select aria-label="Region rule direction" className="block w-full rounded-md border bg-background px-2 py-1.5" value={direction} onChange={event => setDirection(event.target.value)}>{['bidirection', 'outbound', 'inbound'].map(value => <option key={value} value={value}>{regionDirectionLabel(value)}</option>)}</select></label>
        <Input aria-label="Search supported regions" placeholder="Search supported region names or codes" value={countryQuery} maxLength={256} onChange={event => setCountryQuery(event.target.value)} />
        {!view.vocabulary_available || !view.countries.length ? <p className="text-sm text-muted-foreground">{view.vocabulary_available ? 'The reported supported-region list is empty.' : 'Supported regions are unavailable from this source.'} No client-side default list is used.</p> : <div role="group" aria-label="Supported regions" className="grid max-h-80 gap-1 overflow-y-auto sm:grid-cols-2">{countries.map(code => <Button key={code} type="button" size="sm" variant={country === code ? 'secondary' : 'ghost'} className="h-auto min-w-0 justify-start whitespace-normal py-2 text-left" aria-pressed={country === code} onClick={() => setCountry(code)}><Flag cc={code} /><span className="min-w-0 [overflow-wrap:anywhere]">{countryLabel(code)} ({code}){country === code ? ' · Selected' : ''}</span></Button>)}</div>}
        {country ? <p className="text-xs text-muted-foreground">Selected: {countryLabel(country)} ({country})</p> : null}
      </fieldset>}
      {change?.duplicate ? <p className="px-4 py-2 text-xs text-muted-foreground">A matching country block already exists, including paused or managed rules. Inspect the reported rule; adding will not resume it.</p> : null}
      {!view.writable ? <p className="px-4 py-2 text-xs text-muted-foreground">Adding requires a supported vocabulary and untruncated rule/scope inventory.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || busy || needsReload || !change?.valid} onClick={() => void apply()}>{saving ? 'Creating…' : 'Create region block'}</Button></> : <Button size="sm" disabled={saving || busy || needsReload || !change?.valid} onClick={() => setReview(true)}>Review region block</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">Region rules are unavailable from this source.</p>}
    {view?.missing_inventories?.length ? <p className="text-xs text-muted-foreground">Some scope inventories were not returned. Only reported identities can be selected.</p> : null}
  </div>
}
