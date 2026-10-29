import { useInlineReviewFocus } from '@/lib/inline-review-focus'
import { ContentSkeleton } from '@/components/Skeleton'
import { useEffect, useId, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Anon } from '@/lib/anonymity'
import { api } from '@/lib/api'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import { dnsRecordChanges, initialDNSRecordDraft, isDNSRecordsView, isDNSRecord, dnsRecordConfirmed, type DNSRecordsView, type DNSRecordDraft, type DNSRecord } from '@/lib/dns-records'

export function DNSRecordsEditor({ anon, selectedID, onSelect, onBack, onCreate }: { anon: Anon | null; selectedID?: string; onSelect: (id: string) => void; onBack: () => void; onCreate?: () => void }) {
 const [view, setView] = useState<DNSRecordsView | null>(null)
 const selected = selectedID || ''
 const [query, setQuery] = useNavigationViewState('dns-records.query', '')
 const [page, setPage] = useNavigationViewState('dns-records.page', 0)
 const [draft, setDraft] = useState<DNSRecordDraft>({domain:'',answer:'',notes:''})
 const [busy, setBusy] = useState(true), [saving, setSaving] = useState(false), [review, setReview] = useState(false), [needsReload, setNeedsReload] = useState(false)
 const { container: listFocus, remember, record: pendingReturn } = useRecordReturnFocus<HTMLDivElement>('dns-records.returnFocus', !selected, !busy)
 const heading = useRecordHeadingFocus(!selected && pendingReturn ? undefined : 'dns-records')
 const [deleteReview,setDeleteReview]=useState(false)
 const [message, setMessage] = useState(''), [revision, setRevision] = useState(0)
 const applying = useRef(false)
 const errorsID = useId()
 const reviewFocus = useInlineReviewFocus(review || deleteReview)
 const anonymous = !!anon
 const record = view?.records.find(row => row.id === selected)
 const rows = (view?.records ?? []).filter(row => !query.trim() || [row.domain, row.answer, row.notes, row.id].join(' ').toLowerCase().includes(query.trim().toLowerCase()))
 const pages = Math.max(1, Math.ceil(rows.length / 25))
 const activePage = Math.max(0, Math.min(page, pages - 1))
 useEffect(() => {
  const controller = new AbortController()
  if (anonymous) return () => controller.abort()
  void (async () => {
   setBusy(true);setMessage('')
   try {
    const response = await api('/v1/fw-app/services/dns/records', {signal:controller.signal})
    if (!response.ok) throw new Error('unavailable')
    const next: unknown = await response.json()
    if (!isDNSRecordsView(next)) throw new Error('invalid observations')
    if (!controller.signal.aborted) {setView(next);const record=next.records.find(row=>row.id===selected);if(record)setDraft(initialDNSRecordDraft(record));setReview(false);setDeleteReview(false);setNeedsReload(false)}
   } catch {if(!controller.signal.aborted){setNeedsReload(true);setMessage('Custom DNS records could not be loaded.')}}
   finally {if(!controller.signal.aborted)setBusy(false)}
  })()
  return () => controller.abort()
 },[anonymous,revision,selected])
 const changes = record ? dnsRecordChanges(record,draft) : null
 const cancel = () => {if(record)setDraft(initialDNSRecordDraft(record));setReview(false);setDeleteReview(false);setMessage('')}
 const remove = async () => {
  if(!record||!record.writable||!['address','resolve'].includes(record.action)||!deleteReview||changes?.changed||saving||busy||needsReload||anonymous||applying.current)return
  applying.current=true;setSaving(true);setMessage('')
  try {
   const response=await api(`/v1/fw-app/services/dns/records/${encodeURIComponent(record.id)}`,{method:'DELETE',headers:{'Content-Type':'application/json'},body:JSON.stringify({revision:record.revision})})
   if(!response.ok){setNeedsReload(true);setMessage(response.status===409?'Record changed. Reload and inspect before removal.':'Removal could not be confirmed. Reload and inspect records before any further action.');return}
   const result=await response.json() as {deleted?:boolean}
   if(result.deleted!==true){setNeedsReload(true);setMessage('Removal could not be confirmed. Reload and inspect records.');return}
   setDeleteReview(false);onBack()
  }catch{setNeedsReload(true);setMessage('Removal could not be confirmed. Reload and inspect records before any further action.')}
  finally{applying.current=false;setSaving(false)}
 }
 const apply = async () => {
  if(!record || !record.writable || !changes?.changed || !changes.valid || saving || busy || needsReload || anonymous || applying.current || !review || deleteReview)return
  applying.current=true;setSaving(true);setMessage('')
  try {
   const response=await api('/v1/fw-app/services/dns/records',{method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify(changes.patch)})
   if(!response.ok){if(response.status!==400)setNeedsReload(true);setMessage(response.status===409?'Record changed. Reload before applying; draft retained.':response.status===400?'Check domain, literal IP answer and notes; draft retained.':'Update outcome could not be confirmed. Reload before retrying; draft retained.');return}
   const result=await response.json() as {record:DNSRecord}
   if (!isDNSRecord(result.record) || !dnsRecordConfirmed(record,result.record,changes.patch)) throw new Error('unconfirmed record')
   setView(current=>current?{...current,records:current.records.map(row=>row.id===result.record.id?result.record:row)}:current);setDraft(initialDNSRecordDraft(result.record));setReview(false);setMessage('Stored DNS record verified by readback.')
  } catch {setNeedsReload(true);setMessage('Update outcome could not be confirmed. Reload before retrying; draft retained.')}
  finally {applying.current=false;setSaving(false)}
 }
 if(anonymous)return <p className="text-sm text-muted-foreground">DNS record editing is unavailable in anonymity mode.</p>
 return <div ref={listFocus}><div {...reviewFocus} className="space-y-3">
  <div className="flex flex-wrap items-center justify-between gap-2"><h1 ref={heading} tabIndex={-1} className="text-lg font-semibold">Custom DNS records</h1><Button size="sm" variant="secondary" disabled={busy||saving} title="Reload discards the current draft" onClick={()=>setRevision(value=>value+1)}>Reload records</Button></div>
  <p className="text-xs text-muted-foreground">Existing address mappings and upstream resolver rules. Edit one address answer or literal upstream resolver IP at a time. Reported scope and matching settings stay unchanged; stored readback does not verify DNS enforcement.</p>
  {message?<p role="status" className="text-sm text-muted-foreground">{message}</p>:null}
  {busy&&!view?<ContentSkeleton label="Loading DNS records" rows={3} />:view?<>
   {!selected&&onCreate?<Button size="sm" variant="secondary" data-record-focus="create" disabled={busy||saving} onClick={()=>{remember('create');onCreate()}}>Add DNS rule</Button>:null}
   {!selected?<Input aria-label="Search DNS records" placeholder="Search DNS records" value={query} onChange={event=>{setQuery(event.target.value);setPage(0)}}/>:null}
   {selected?<Button size="sm" variant="ghost" disabled={busy||saving} onClick={onBack}>Back to records</Button>:null}
   {record?<Card className="min-w-0 gap-0 py-0"><CardContent className="px-0"><div className="space-y-2 border-b px-4 py-3 text-sm"><h2 className="font-medium [overflow-wrap:anywhere]">{record.domain} · #{record.id}</h2><p className="text-xs text-muted-foreground">{record.action==='address'?'Literal address mapping':'Upstream resolver rule'} · {record.exact_match===true?'Exact-match setting on':record.exact_match===false?'Exact-match setting off':'Matching setting unspecified'}</p><p className="text-xs [overflow-wrap:anywhere]">Scope selectors: {record.scope_known===false?'Unknown scope':record.scopes.length?record.scopes.map(scope=>`${scope.kind}: ${scope.id}`).join(' · '):'Global selector'}</p></div>
    {!record.writable?<div className="space-y-2 px-4 py-3 text-sm [overflow-wrap:anywhere]"><p>Reported answer / resolver: {record.answer_withheld?'Unsupported format; value withheld':record.answer || 'Unknown'}</p>{record.notes ? <p>Notes: {record.notes}</p> : null}<p className="text-muted-foreground">This rule is read-only here. Unsupported resolver formats, types and unknown configuration are retained.</p></div>:review&&changes?<div className="space-y-2 px-4 py-3 text-sm"><h3 data-review-heading tabIndex={-1} className="font-medium">Review DNS record changes</h3>{record.action==='resolve'?<p className="text-xs text-muted-foreground">This is an upstream resolver rule, not a literal address answer. Matching queries can be forwarded to the configured resolver. Changing it can change where DNS queries are sent. Scope, matching, query flags and schedules are retained. Stored readback does not verify forwarding, fallback or resolution.</p>:null}<dl className="divide-y">{changes.rows.map(row=><div key={row.label} className="grid gap-1 py-2 sm:grid-cols-[10rem_minmax(0,1fr)]"><dt className="text-muted-foreground">{row.label}</dt><dd className="min-w-0 [overflow-wrap:anywhere]">{row.before} → {row.after}</dd></div>)}</dl></div>:<fieldset disabled={busy||saving||deleteReview} className="grid gap-3 px-4 py-3"><label className="space-y-1 text-sm"><span>Domain / pattern</span><Input aria-label="DNS record domain" aria-invalid={!!changes?.errors.domain} aria-describedby={`${errorsID}-domain`} aria-required="true" value={draft.domain} onChange={event=>setDraft(current=>({...current,domain:event.target.value}))}/><span id={`${errorsID}-domain`} className="block text-xs text-destructive">{changes?.errors.domain ? changes?.errors.domain : null}</span></label><p className="text-xs text-muted-foreground">ASCII domain or leading *. wildcard. The existing exact-match setting is retained; wildcard behavior follows the router.</p><label className="space-y-1 text-sm"><span>{record.action==='resolve'?'Upstream resolver IP':'Literal IP answer'}</span><Input aria-label={record.action==='resolve'?'DNS resolver IP':'DNS record answer'} aria-invalid={!!changes?.errors.answer} aria-describedby={`${errorsID}-answer`} aria-required="true" value={draft.answer} onChange={event=>setDraft(current=>({...current,answer:event.target.value}))}/><span id={`${errorsID}-answer`} className="block text-xs text-destructive">{changes?.errors.answer ? changes?.errors.answer : null}</span></label><label className="space-y-1 text-sm"><span>Notes</span><Input aria-label="DNS record notes" aria-invalid={!!changes?.errors.notes} aria-describedby={`${errorsID}-notes`} value={draft.notes} onChange={event=>setDraft(current=>({...current,notes:event.target.value}))}/><span id={`${errorsID}-notes`} className="block text-xs text-destructive">{changes?.errors.notes ? changes?.errors.notes : null}</span></label><p className="text-xs text-muted-foreground">{record.action==='resolve'?'One literal IPv4 or IPv6 upstream resolver. Custom ports, hostnames, URLs and multiple resolvers are unavailable here.':'One IPv4 or IPv6 address. Other record types and multiple answers are unavailable.'} Notes up to 200 UTF-8 bytes.</p></fieldset>}
    {record.writable?<><div className="flex flex-wrap justify-end gap-2 border-t px-4 py-3"><Button size="sm" variant="ghost" disabled={saving||!changes?.changed&&!review} onClick={cancel}>Cancel draft</Button>{review?<><Button size="sm" variant="ghost" disabled={saving} onClick={()=>setReview(false)}>Edit draft</Button><Button size="sm" disabled={saving||busy||needsReload||deleteReview||!changes?.valid||!changes.changed} onClick={()=>void apply()}>{saving?'Applying…':'Apply record changes'}</Button></>:<Button size="sm" disabled={saving||busy||needsReload||deleteReview||!changes?.valid||!changes.changed} onClick={()=>setReview(true)}>Review changes</Button>}</div></>:null}
    {record.writable&&['address','resolve'].includes(record.action)?<div className="space-y-2 border-t px-4 py-3">{deleteReview?<><h3 data-review-heading tabIndex={-1} className="text-sm font-medium">Review DNS record removal</h3><p className="text-sm [overflow-wrap:anywhere]">Remove stored {record.action==='resolve'?'upstream resolver rule':'mapping'} {record.domain} → {record.answer} · Rule {record.id}.</p><p className="text-xs [overflow-wrap:anywhere]">Scope: {record.scopes.length?record.scopes.map(scope=>`${scope.kind}: ${scope.id}`).join(' · '):'Global selector'}. {record.exact_match===true?'Exact-match setting on':record.exact_match===false?'Exact-match setting off':'Matching setting unspecified'}.</p><p className="text-xs text-muted-foreground">{record.action==='resolve'?'The router removes this upstream resolver rule and requests DNS reconfiguration. Matching DNS queries may be sent to another resolver afterward; the resulting destination and fallback are not verified here.':'The router removes this mapping and requests DNS reconfiguration.'} Existing DNS answers can remain cached; fallback resolution can differ. The router may submit policy feedback. Removal cannot be undone here. Other records are not requested for removal. An uncertain outcome requires reloading and inspecting records.</p><div className="flex flex-wrap justify-end gap-2"><Button size="sm" variant="ghost" disabled={saving} onClick={()=>setDeleteReview(false)}>Cancel removal</Button><Button size="sm" variant="destructive" disabled={saving||busy||needsReload||!!changes?.changed} onClick={()=>void remove()}>{saving?'Removing…':record.action==='resolve'?'Remove resolver rule':'Remove DNS mapping'}</Button></div></>:<Button size="sm" variant="ghost" disabled={saving||busy||needsReload||review||!!changes?.changed} title="Cancel any editing draft before removal" onClick={()=>setDeleteReview(true)}>Review removal</Button>}</div>:null}
   </CardContent></Card>:selected?<p className="text-sm text-muted-foreground">Selected record is no longer in the returned list.</p>:rows.length?<Card className="min-w-0 gap-0 py-0"><CardContent className="divide-y px-0">{rows.slice(activePage*25,(activePage+1)*25).map(row=><button key={row.id} type="button" data-record-focus={`record:${row.id}`} disabled={busy||saving} onClick={()=>{remember(`record:${row.id}`);onSelect(row.id)}} className="block w-full space-y-1 px-4 py-3 text-left text-sm hover:bg-muted/30"><span className="block [overflow-wrap:anywhere]">{row.domain} · #{row.id}</span><span className="block text-xs text-muted-foreground [overflow-wrap:anywhere]">{row.action==='address'?'Address':'Resolver'} · {row.answer_withheld?'Unsupported value withheld':row.answer||'Answer unknown'} · {row.scope_known===false?'Unknown scope':row.scopes.length?`${row.scopes.length} scope selectors`:'Global selector'}{row.writable?'':' · Read-only'}</span></button>)}</CardContent></Card>:<p className="text-sm text-muted-foreground">No custom DNS rules returned.</p>}
   {!selected&&pages>1?<div className="flex flex-wrap items-center justify-between gap-2 text-xs"><Button size="sm" variant="ghost" disabled={activePage===0} onClick={()=>setPage(activePage-1)}>Previous records</Button><span>Page {activePage+1} of {pages}</span><Button size="sm" variant="ghost" disabled={activePage+1>=pages} onClick={()=>setPage(activePage+1)}>Next records</Button></div>:null}
   {view.omitted?<p className="text-xs text-muted-foreground">{view.omitted} additional records omitted.</p>:null}
  </>:<p className="text-sm text-muted-foreground">Custom DNS records are unavailable from this source.</p>}
 </div></div>
}
