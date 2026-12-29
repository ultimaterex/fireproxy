import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'

export type DoHResolverView = { candidates: { id: string; selected: boolean }[]; preserved_selected: number; revision: string; writable: boolean }
export function isDoHResolverView(value: unknown): value is DoHResolverView {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return false
  const view = value as Record<string, unknown>
  if (!Array.isArray(view.candidates) || typeof view.revision !== 'string' || !view.revision.trim() || typeof view.writable !== 'boolean' || !Number.isSafeInteger(view.preserved_selected) || (view.preserved_selected as number) < 0) return false
  const ids = new Set<string>()
  return view.candidates.every(row => {
    if (!row || typeof row !== 'object' || typeof row.id !== 'string' || !row.id.trim() || ids.has(row.id) || typeof row.selected !== 'boolean') return false
    ids.add(row.id)
    return true
  })
}

export type ResolverDraftChanges = { add: string[]; remove: string[] }
export function resolverDraftChanges(view: DoHResolverView, chosen: Set<string>): ResolverDraftChanges {
  return { add: view.candidates.filter(row => chosen.has(row.id) && !row.selected).map(row => row.id), remove: view.candidates.filter(row => !chosen.has(row.id) && row.selected).map(row => row.id) }
}

export function DoHResolverEditor({ anon }: { anon: Anon | null }) {
  const heading = useRecordHeadingFocus('doh-resolvers')
  const [view, setView] = useState<DoHResolverView | null>(null)
  const [chosen, setChosen] = useState<Set<string>>(new Set())
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const applying = useRef(false)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [review, setReview] = useState(false)
  const [saved, setSaved] = useState(false)
  const [revision, setRevision] = useState(0)
  const [needsReload, setNeedsReload] = useState(false)
 const reviewFocus = useInlineReviewFocus(review)
  const anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) { setView(null); setChosen(new Set()); setReview(false); return () => controller.abort() }
    void (async () => {
      setLoading(true); setFailed(false); setUnsupported(false); setError(null); setSaved(false)
      try {
        const response = await api('/v1/fw-app/services/doh/resolvers', { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true); setNeedsReload(true) }; return }
        if (!response.ok) throw new Error('read unavailable')
        const next: unknown = await response.json()
        if (!isDoHResolverView(next)) throw new Error('invalid observations')
        if (!controller.signal.aborted) { setView(next); setChosen(new Set(next.candidates.filter(row => row.selected).map(row => row.id))); setReview(false); setNeedsReload(false) }
      } catch { if (!controller.signal.aborted) { setFailed(true); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setLoading(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  const changes = useMemo(() => view ? resolverDraftChanges(view, chosen) : { add: [], remove: [] }, [view, chosen])
  const changed = changes.add.length + changes.remove.length > 0
  const empty = chosen.size + (view?.preserved_selected ?? 0) === 0
  const toggle = (id: string) => { setChosen(current => { const next = new Set(current); if (next.has(id)) next.delete(id); else next.add(id); return next }); setSaved(false); setError(null) }
  const cancel = () => { if (!view) return; setChosen(new Set(view.candidates.filter(row => row.selected).map(row => row.id))); setReview(false); setError(null) }
  const apply = async () => {
    if (!view || applying.current || saving || anon || !changed || empty || loading || needsReload || !view.writable) return
    applying.current = true
    setSaving(true); setError(null)
    try {
      const response = await api('/v1/fw-app/services/doh/resolvers', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ revision: view.revision, ...changes }) })
      if (!response.ok) {
        if (response.status !== 400) setNeedsReload(true)
        setError(response.status === 409 ? 'Configuration changed. Reload before applying; your draft is retained.' : response.status === 400 ? 'Selection could not be applied. Check the resolver choices; your draft is retained.' : 'Update outcome could not be confirmed. Reload configuration before retrying; your draft is retained.')
        return
      }
      const result = await response.json() as { view: DoHResolverView }
      if (!isDoHResolverView(result.view) || !changes.add.every(id => result.view.candidates.some(row => row.id === id && row.selected)) || !changes.remove.every(id => !result.view.candidates.some(row => row.id === id && row.selected))) throw new Error('unconfirmed selection')
      setView(result.view); setChosen(new Set(result.view.candidates.filter(row => row.selected).map(row => row.id))); setReview(false); setSaved(true)
    } catch { setNeedsReload(true); setError('Update outcome could not be confirmed. Reload configuration before retrying; your draft is retained.') }
    finally { applying.current = false; setSaving(false) }
  }
  if (anon) return <p className="text-sm text-muted-foreground">Resolver editing is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">DoH resolver selection</h1><Button size="sm" variant="secondary" disabled={loading || saving} onClick={() => { setRevision(value => value + 1); setReview(false) }}>Reload configuration</Button></div>
    <p className="text-xs text-muted-foreground">Global resolver selection only. This does not enable DoH or change device/network policies, custom resolver definitions or the kill switch.</p>
    {failed ? <p role="status" className="text-sm text-destructive">Resolver configuration could not be loaded{view ? '; showing the previous response.' : '.'}</p> : null}
    {unsupported && view ? <p role="status" className="text-sm text-muted-foreground">Resolver reads are unavailable on this server; showing the previous response. Your draft is retained.</p> : null}
    {error ? <p role="status" className="text-sm text-destructive">{error}</p> : null}
    {saved ? <p role="status" className="text-sm text-muted-foreground">Resolver selection verified by readback.</p> : null}
    {loading && !view ? <ContentSkeleton label="Loading resolver configuration" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review ? <ResolverReview changes={changes} preserved={view.preserved_selected} /> : <fieldset disabled={saving || loading || !view.writable} className="divide-y"><legend className="w-full border-b px-4 py-3 text-sm font-medium">Available resolver labels</legend>{view.candidates.length ? view.candidates.map(candidate => <label key={candidate.id} className="flex cursor-pointer items-start gap-3 px-4 py-3 text-sm"><input type="checkbox" className="mt-0.5 shrink-0" checked={chosen.has(candidate.id)} onChange={() => toggle(candidate.id)} /><span className="min-w-0 [overflow-wrap:anywhere]">{candidate.id}</span></label>) : <p className="px-4 py-3 text-sm text-muted-foreground">No editable resolver labels reported.</p>}</fieldset>}
      {view.preserved_selected > 0 ? <p className="border-t px-4 py-3 text-xs text-muted-foreground">{view.preserved_selected} other selected entries will be preserved. Their labels or definitions are not exposed here.</p> : null}
      {empty ? <p className="border-t px-4 py-3 text-xs text-muted-foreground">Choose at least one resolver. Empty selections make the router fall back to all known resolvers.</p> : null}
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || loading || needsReload || !changed || empty || !view.writable} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply selection'}</Button></> : <Button size="sm" disabled={saving || loading || needsReload || !changed || empty || !view.writable} onClick={() => setReview(true)}>Review changes</Button>}</div>
    </CardContent></Card> : !failed ? <p className="text-sm text-muted-foreground">{unsupported ? 'Resolver editing is unavailable on this server.' : 'Resolver configuration unavailable.'}</p> : null}
  </div>
}

export function ResolverReview({ changes, preserved }: { changes: ResolverDraftChanges; preserved: number }) {
  return <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review global resolver changes</h2><dl className="space-y-2">{[['Add', changes.add], ['Remove', changes.remove]].map(([label, entries]) => <div key={String(label)} className="grid gap-1 sm:grid-cols-[5rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{(entries as string[]).length ? (entries as string[]).join(' · ') : 'None'}</dd></div>)}</dl><p className="text-xs text-muted-foreground">{preserved ? `${preserved} other selected entries retained. ` : ''}All other DoH settings stay unchanged. Apply sends one selection update, then reads it back.</p></div>
}
