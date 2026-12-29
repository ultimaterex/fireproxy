import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { initialQueueDraft, queueDraftChanges, isQueueConfigView, queuePatchConfirmed, type QueueConfigView } from './queue-config'
import { QueueConfigEditor } from '@/tabs/QueueConfigEditor'

describe('global queue drafts', () => {
  const view: QueueConfigView = { queue: { enabled: false, mode: 'adaptive', upload_mbps: 100, download_mbps: 500 }, revision: 'a'.repeat(64), writable: true }
  it('keeps unchanged fields and unknown discipline out of patch', () => {
    const draft = initialQueueDraft(view)
    expect(draft.discipline).toBe('')
    const changes = queueDraftChanges(view, { ...draft, enabled: 'on' })
    expect(changes.patch).toEqual({ revision: view.revision, enabled: true })
    expect(changes.valid).toBe(true)
  })
  it('requires explicit state and both positive integer rates only when changed', () => {
    const unknown = { ...view, queue: {} }
    expect(queueDraftChanges(unknown, { ...initialQueueDraft(unknown), mode: 'adaptive' }).valid).toBe(false)
    const changes = queueDraftChanges(view, { ...initialQueueDraft(view), upload: '0' })
    expect(changes.valid).toBe(false)
    expect(queueDraftChanges(view, { ...initialQueueDraft(view), upload: '200' }).patch).toEqual({ revision: view.revision, upload_mbps: 200 })
  })
  it('hides editor under anonymity', () => {
    const html = renderToStaticMarkup(<QueueConfigEditor anon={createAnon('synthetic-queue-test')} />)
    expect(html).toContain('unavailable in anonymity mode')
    expect(html).not.toContain('Apply global configuration')
  })
})

describe('existing WAN queue overrides', () => {
 const view: QueueConfigView = { queue: { wans: [{ id: 'wan-test', upload_enabled: false, upload_mbps: 20 }] }, revision: 'b'.repeat(64), writable: true, wan_editability: { 'wan-test': { policy: true, rates: true } } }
 it('emits only changed WAN fields and retains missing values', () => {
   const draft = initialQueueDraft(view)
   expect(draft.wans?.[0].download).toBe('')
   const changes = queueDraftChanges(view, { ...draft, wans: draft.wans?.map(wan => ({ ...wan, uploadEnabled: 'on', upload: '30' })) })
   expect(changes.valid).toBe(true)
   expect(changes.patch).toEqual({ revision: view.revision, wans: [{ id: 'wan-test', upload_enabled: true, upload_mbps: 30 }] })
   expect(changes.rows[0].label).toContain('wan-test')
 })
 it('rejects invalid rates, unknown WANs and missing editable entries', () => {
   const draft = initialQueueDraft(view)
   expect(queueDraftChanges(view, { ...draft, wans: draft.wans?.map(wan => ({ ...wan, upload: '0' })) }).valid).toBe(false)
   expect(queueDraftChanges(view, { ...draft, wans: draft.wans?.map(wan => ({ ...wan, id: 'new-wan' })) }).valid).toBe(false)
   expect(queueDraftChanges({ ...view, wan_editability: {} }, { ...draft, wans: draft.wans?.map(wan => ({ ...wan, uploadEnabled: 'on' })) }).valid).toBe(false)
 })
})


describe('queue observation contract', () => {
 const view: QueueConfigView = { queue: {enabled:false,wans:[{id:'synthetic-wan',upload_enabled:false,upload_mbps:20}]},revision:'reported',writable:true,wan_editability:{'synthetic-wan':{policy:true,rates:true}} }
 it('keeps absent state unknown and rejects malformed identities, flags and capabilities',()=>{
  expect(isQueueConfigView(view)).toBe(true)
  expect(isQueueConfigView({...view,queue:{},wan_editability:undefined})).toBe(true)
  for(const bad of [null,{}, {...view,queue:null}, {...view,revision:''}, {...view,writable:'true'}, {...view,queue:{enabled:'false'}}, {...view,queue:{wans:[{id:'same'},{id:'same'}]}}, {...view,queue:{upload_mbps:-1}}, {...view,wan_editability:{'unknown-wan':{policy:true,rates:true}}}]) expect(isQueueConfigView(bad)).toBe(false)
 })
 it('requires exact selected global and WAN observations without assuming missing is false',()=>{
  expect(queuePatchConfirmed(view,{revision:'old',enabled:false,wans:[{id:'synthetic-wan',upload_enabled:false,upload_mbps:20}]})).toBe(true)
  expect(queuePatchConfirmed(view,{revision:'old',enabled:true})).toBe(false)
  expect(queuePatchConfirmed(view,{revision:'old',wans:[{id:'synthetic-wan',download_enabled:false}]})).toBe(false)
  expect(queuePatchConfirmed(view,{revision:'old',wans:[{id:'missing',upload_mbps:20}]})).toBe(false)
 })
})
