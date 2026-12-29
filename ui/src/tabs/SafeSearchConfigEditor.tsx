import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { useRecordHeadingFocus } from '@/lib/record-navigation-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { SEARCH_PLATFORMS, isSafeSearchConfigView, searchPatchConfirmed, initialSearchDraft, searchDraftChanges, searchModes, type SafeSearchConfigView, type SafeSearchDraft } from '@/lib/safe-search-config'

const LABELS = { google: 'Google', bing: 'Bing', duckduckgo: 'DuckDuckGo', youtube: 'YouTube', brave: 'Brave', startpage: 'Startpage' }
export function SafeSearchConfigEditor({ anon }: { anon: Anon | null }) {
  const [view, setView] = useState<SafeSearchConfigView | null>(null)
  const [draft, setDraft] = useState<SafeSearchDraft>({ google: '', bing: '', duckduckgo: '', youtube: '', brave: '', startpage: '' })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [review, setReview] = useState(false)
  const [message, setMessage] = useState('')
  const [needsReload, setNeedsReload] = useState(false)
  const [revision, setRevision] = useState(0)
  const applying = useRef(false)
 const reviewFocus = useInlineReviewFocus(review)
  const heading = useRecordHeadingFocus('safe-search')
  const anonymous = !!anon
  useEffect(() => {
    const controller = new AbortController()
    if (anonymous) return () => controller.abort()
    void (async () => {
      setLoading(true); setMessage('')
      try {
        const response = await api('/v1/fw-app/protection/safe-search/config', { signal: controller.signal })
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!isSafeSearchConfigView(next)) throw new Error('invalid observations')
        if (!controller.signal.aborted) { setView(next); setDraft(initialSearchDraft(next)); setReview(false); setNeedsReload(false) }
      } catch { if (!controller.signal.aborted) { setMessage('Safe Search configuration could not be loaded.'); setNeedsReload(true) } }
      finally { if (!controller.signal.aborted) setLoading(false) }
    })()
    return () => controller.abort()
  }, [anonymous, revision])
  const changes = view ? searchDraftChanges(view, draft) : null
  const cancel = () => { if (view) setDraft(initialSearchDraft(view)); setReview(false); setMessage('') }
  const apply = async () => {
    if (!view || !changes?.changed || !changes.valid || applying.current || loading || needsReload || !view.writable || anonymous || !review) return
    applying.current = true; setSaving(true); setMessage('')
    try {
      const response = await api('/v1/fw-app/protection/safe-search/config', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(changes.patch) })
      if (!response.ok) {
        if (response.status !== 400) setNeedsReload(true)
        setMessage(response.status === 409 ? 'Configuration changed. Reload before applying; draft retained.' : response.status === 400 ? 'Check the platform choices; draft retained.' : 'Update outcome could not be confirmed. Reload before retrying; draft retained.')
        return
      }
      const result = await response.json() as { view: SafeSearchConfigView }
      if (!isSafeSearchConfigView(result.view) || !searchPatchConfirmed(view,result.view,changes.patch.platforms)) throw new Error('unconfirmed preferences')
      setView(result.view); setDraft(initialSearchDraft(result.view)); setReview(false); setMessage('Stored platform preferences verified by readback.')
    } catch { setNeedsReload(true); setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.') }
    finally { applying.current = false; setSaving(false) }
  }
  if (anonymous) return <p className="text-sm text-muted-foreground">Safe Search editing is unavailable in anonymity mode.</p>
  return <div {...reviewFocus} className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Safe Search platform preferences</h1><Button size="sm" variant="secondary" title="Reload discards the current draft" disabled={loading || saving} onClick={() => setRevision(value => value + 1)}>Reload configuration</Button></div>
    <p className="text-xs text-muted-foreground">Shared platform preferences apply where Safe Search is enabled. Global service and system, network, group or device policies are separate. Readback verifies stored preferences; DNS enforcement is not verified.</p>
    {message ? <p role="status" className="text-sm text-muted-foreground">{message}</p> : null}
    {loading && !view ? <ContentSkeleton label="Loading Safe Search preferences" rows={3} /> : view ? <Card className="min-w-0 gap-0 py-0"><CardContent className="px-0">
      {review && changes ? <div className="space-y-3 px-4 py-3 text-sm"><h2 data-review-heading tabIndex={-1} className="font-medium">Review platform preference changes</h2><dl className="divide-y">{changes.rows.map(row => <div key={row.id} className="grid gap-1 py-2 sm:grid-cols-[10rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{LABELS[row.id as keyof typeof LABELS]}</dt><dd>{row.before} → {row.after}</dd></div>)}</dl></div> : <fieldset disabled={loading || saving || !view.writable} className="grid gap-3 px-4 py-3 sm:grid-cols-2"><legend className="px-4 pt-3 text-sm font-medium">Configured platform choices</legend>{SEARCH_PLATFORMS.map(id => <label key={id} className="space-y-1 text-sm"><span>{LABELS[id]}</span><select aria-label={`${LABELS[id]} Safe Search`} className="block w-full rounded-md border bg-background px-2 py-1.5" value={draft[id]} onChange={event => { setDraft(current => ({ ...current, [id]: event.target.value })); setMessage('') }}><option value="" disabled>Unknown</option>{id === 'youtube' && draft[id] === 'on' ? <option value="on" disabled>On (legacy strict)</option> : null}{searchModes(id).map(mode => <option key={mode} value={mode}>{mode[0].toUpperCase() + mode.slice(1)}</option>)}</select></label>)}</fieldset>}
      <p className="border-t px-4 py-3 text-xs text-muted-foreground">Only changed platform choices are submitted. Other configuration entries are preserved.</p>
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving || !changes?.changed && !review} onClick={cancel}>Cancel draft</Button>{review ? <><Button size="sm" variant="ghost" disabled={saving} onClick={() => setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving || loading || needsReload || !view.writable || !changes?.valid || !changes.changed} onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply platform preferences'}</Button></> : <Button size="sm" disabled={saving || loading || needsReload || !view.writable || !changes?.valid || !changes.changed} onClick={() => setReview(true)}>Review changes</Button>}</div>
    </CardContent></Card> : <p className="text-sm text-muted-foreground">Platform editing is unavailable from this source.</p>}
  </div>
}
