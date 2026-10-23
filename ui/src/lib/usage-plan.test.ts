import { describe, expect, it } from 'vitest'
import { initialUsagePlanDraft, usagePlanChanges, type UsagePlanView } from './usage-plan'
const view: UsagePlanView = { total_bytes: 1000000000000, reset_day: 15, wans: [{ id: 'wan-a', total_bytes: 500000000000 }, { id: 'wan-b' }], revision: 'a'.repeat(64), writable: true }
describe('WAN billing plan drafts', () => {
  it('keeps absent override values unspecified and patches exact changed scope', () => {
    const draft = initialUsagePlanDraft(view)
    expect(draft.wans[1]).toEqual({ id: 'wan-b', total: '', day: '', inheritTotal:true,inheritDay:true,alarm:'' })
    expect(usagePlanChanges(view, draft).changed).toBe(false)
    draft.wans[0]!.total = '750000000000'
    const changes = usagePlanChanges(view, draft)
    expect(changes.valid).toBe(true)
    expect(changes.patch).toEqual({ revision: view.revision, wans: [{ id: 'wan-a', total_bytes: 750000000000 }] })
    expect(changes.rows[0]?.label).toBe('wan-a · limit (bytes)')
  })
  it('validates exact positive safe integer bytes and reset days', () => {
    for (const total of ['', '0', '-1', '1.5', '1e9', '9007199254740992']) expect(usagePlanChanges(view, { ...initialUsagePlanDraft(view), total }).valid).toBe(false)
    for (const day of ['', '0', '32', '1.5']) expect(usagePlanChanges(view, { ...initialUsagePlanDraft(view), day }).valid).toBe(false)
    expect(usagePlanChanges(view, { ...initialUsagePlanDraft(view), total: '9007199254740991', day: '31' }).valid).toBe(true)
  })
  it('blocks unsupported source shapes and unknown or repeated WAN identities', () => {
    expect(usagePlanChanges({ ...view, writable: false }, { ...initialUsagePlanDraft(view), day: '1' }).valid).toBe(false)
    const draft = initialUsagePlanDraft(view)
    draft.wans.push({ id: 'wan-a', total: '5', day: '1' })
    expect(usagePlanChanges(view, draft).valid).toBe(false)
    draft.wans = [{ id: 'new-wan', total: '5', day: '1' }]
    expect(usagePlanChanges(view, draft).valid).toBe(false)
  })
})

it('reviews inheritance separately from explicit values and uses the revised global default',()=>{
 const source={...view,wans:[{id:'wan-a',total_bytes:500,reset_day:20}]}
 const draft=initialUsagePlanDraft(source)
 draft.total='900';draft.wans[0]!.inheritTotal=true;draft.wans[0]!.inheritDay=true
 const result=usagePlanChanges(source,draft)
 expect(result).toMatchObject({valid:true,patch:{total_bytes:900,wans:[{id:'wan-a',inherit_total:true,inherit_reset_day:true}]}})
 expect(result.rows).toContainEqual({label:'wan-a · limit (bytes)',before:'500',after:'Use global (900)'})
 expect(result.patch.wans![0]).not.toHaveProperty('total_bytes')
 expect(usagePlanChanges(view,initialUsagePlanDraft(view)).changed).toBe(false)
 draft.wans[0]!.inheritTotal=false
 expect(usagePlanChanges(source,draft).patch.wans![0]).not.toHaveProperty('inherit_total')
})

it('requires explicit values and a reported identity for a new WAN entry',()=>{
 const source={...view,wan_inventory_available:true,reported_wans:[{id:'wan-c',name:'eth9'}]}
 const draft=initialUsagePlanDraft(source);draft.wans.push({id:'wan-c',create:true,total:'500',day:'5'})
 const result=usagePlanChanges(source,draft)
 expect(result).toMatchObject({valid:true,patch:{wans:[{id:'wan-c',create:true,total_bytes:500,reset_day:5}]}})
 expect(result.rows).toContainEqual({label:'wan-c · new WAN plan',before:'No stored entry',after:'Create with alarm activation off; other WANs retained'})
 for(const change of [{total:''},{day:''},{inheritTotal:true},{id:'missing'},{id:'wan-a'}]) {
  const altered={...draft,wans:[...draft.wans.slice(0,-1),{...draft.wans.at(-1)!,...change}]}
  expect(usagePlanChanges(source,altered).valid).toBe(false)
 }
 expect(usagePlanChanges({...source,wan_inventory_available:false},draft).valid).toBe(false)
 expect(usagePlanChanges({...source,reported_wans:[]},draft).valid).toBe(false)
})

it('keeps unknown alarm flags unknown and reviews explicit per-WAN changes',()=>{
 const source={...view,wan_inventory_available:true,reported_wans:[{id:'wan-a',name:'eth0'}]}
 const draft=initialUsagePlanDraft(source);expect(draft.wans[0]!.alarm).toBe('')
 draft.wans[0]!.alarm='on'
 expect(usagePlanChanges(source,draft)).toMatchObject({valid:true,patch:{wans:[{id:'wan-a',alarm_enabled:true}]}})
 expect(usagePlanChanges({...source,wan_inventory_available:false},draft).valid).toBe(false)
 draft.wans[0]!.alarm='off'
 expect(usagePlanChanges({...source,wan_inventory_available:false},draft)).toMatchObject({valid:true,patch:{wans:[{id:'wan-a',alarm_enabled:false}]}})
})
it('requires a positive prospective quota before enabling alarm checks',()=>{
 const source={...view,total_bytes:0,wans:[{id:'wan-a',total_bytes:0}],wan_inventory_available:true,reported_wans:[{id:'wan-a',name:'eth0'}]}
 const draft=initialUsagePlanDraft(source);draft.wans[0]!.alarm='on'
 expect(usagePlanChanges(source,draft).valid).toBe(false)
 draft.total='500'
 expect(usagePlanChanges(source,draft)).toMatchObject({valid:true,patch:{total_bytes:500,wans:[{id:'wan-a',alarm_enabled:true}]}})
})
