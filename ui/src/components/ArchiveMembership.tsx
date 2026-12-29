import { useEffect, useRef, useState } from 'react'
import { CapturedSourceBinding } from '@/components/CapturedSourceBinding'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'
import { isArchiveMembership, type ArchiveMembership as Reply } from '@/lib/archive-membership'

export function ArchiveMembership({ anon, timeZone }: { anon: Anon | null; timeZone?: string }) {
  if (anon) return <p className="text-xs text-muted-foreground">Archive membership identifiers and capture controls are hidden in anonymity mode.</p>
  return <PrivateArchiveMembership timeZone={timeZone} />
}
function PrivateArchiveMembership({ timeZone }: { timeZone?: string }) {
  const [view, setView] = useState<Reply | null>(null), [busy, setBusy] = useState(false), [message, setMessage] = useState(''), [page, setPage] = useState(0)
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])
  const capture = async () => {
    if (active.current) return
    const controller = new AbortController(); active.current = controller; setBusy(true); setMessage('')
    try {
      const response = await api('/v1/agent/alarm-archive', { signal: controller.signal })
      if (!response.ok) throw Error('Archive membership could not be captured; the agent may be offline or require an upgrade.')
      const next: unknown = await response.json()
      if (!isArchiveMembership(next)) throw Error('Archive membership coverage could not be verified.')
      if (!controller.signal.aborted) { setView(next); setPage(0) }
    } catch (error) { if (!controller.signal.aborted) setMessage(`${error instanceof Error ? error.message : 'Capture failed.'}${view ? ' Showing the previous capture.' : ' Coverage is unknown.'}`) }
    finally { if (!controller.signal.aborted) { active.current = null; setBusy(false) } }
  }
  const snapshot = view?.snapshot, zone = alarmZone(timeZone), pages = Math.max(1, Math.ceil((snapshot?.records.length ?? 0) / 25)), current = Math.min(page, pages - 1)
  return <section className="space-y-2 rounded border p-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Archive-set membership and scores</h2><Button size="sm" variant="secondary" disabled={busy} onClick={() => void capture()}>{busy ? 'Capturing…' : view ? 'Capture scores again' : 'Capture archive scores'}</Button></div>
    <p className="text-xs text-muted-foreground">Optional read-only agent capture of the currently retained archive set. Opening this page does not request it.</p>
    {message ? <p role="status" className="text-sm text-destructive">{message}</p> : null}
    {busy ? <p role="status" className="text-xs text-muted-foreground">Capturing archive membership{view ? '; showing the previous capture.' : '…'}</p> : null}
    {view && snapshot ? <><CapturedSourceBinding binding={view.capture_binding} /><p className="text-xs text-muted-foreground">{!snapshot.exists ? 'Archive set was absent at capture.' : snapshot.overflow ? `${snapshot.count} members exceed the 2,000-record limit; scores were not acquired.` : `${snapshot.count} retained members captured atomically.`} Captured {eventDate(snapshot.captured_at / 1000, zone)} · {zone}.</p>
      <p className="text-xs text-muted-foreground">Scores are router archive-set index times. Existing scores may survive repeated archive operations; they do not identify a review outcome or prove a particular action time. Expired, deleted and unarchived records are absent. This capture is not complete history and is separate from loaded alarm summaries.</p>
      {snapshot.records.length ? <><div className="overflow-x-auto"><table className="w-full text-left text-xs"><thead><tr><th className="py-1">Alarm ID</th><th className="py-1">Router archive-set score</th></tr></thead><tbody>{snapshot.records.slice(current * 25, (current + 1) * 25).map(row => <tr key={row.id}><td className="py-1">{row.id}</td><td className="py-1">{eventDate(row.archive_score, zone)}</td></tr>)}</tbody></table></div>{pages > 1 ? <nav aria-label="Archive score pages" className="flex flex-wrap items-center justify-between gap-2"><Button size="sm" variant="outline" disabled={current === 0} onClick={() => setPage(p => p - 1)}>Previous scores</Button><span className="text-xs">Page {current + 1} of {pages}</span><Button size="sm" variant="outline" disabled={current === pages - 1} onClick={() => setPage(p => p + 1)}>Next scores</Button></nav> : null}</> : null}</> : !busy ? <p className="text-xs text-muted-foreground">No archive score capture requested.</p> : null}
  </section>
}
