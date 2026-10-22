import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { adBlockDraftChanges, type AdBlockConfigView } from './adblock-config'
import { AdBlockConfigEditor } from '@/tabs/AdBlockConfigEditor'
describe('configured Ad Block drafts', () => {
 const view: AdBlockConfigView = {mode:'default',revision:'a'.repeat(64),writable:true}
 it('emits only the reviewed mode and revision', () => {
  expect(adBlockDraftChanges(view,'default').changed).toBe(false)
  expect(adBlockDraftChanges(view,'strict').patch).toEqual({revision:view.revision,mode:'strict'})
  expect(adBlockDraftChanges(view,'on').valid).toBe(false)
 })
 it('keeps unknown source mode unknown', () => {
  const change=adBlockDraftChanges({...view,mode:undefined},'default')
  expect(change.before).toBe('Unknown');expect(change.changed).toBe(true)
  expect(adBlockDraftChanges({...view,mode:undefined},'').valid).toBe(false)
 })
 it('hides editor in anonymity mode', () => {
  const html=renderToStaticMarkup(<AdBlockConfigEditor anon={createAnon('synthetic-adblock')} />)
  expect(html).toContain('unavailable in anonymity mode');expect(html).not.toContain('Apply filter mode')
 })
})
