import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { createAnon } from './anonymity'
import { initialQueueDraft, queueDraftChanges, type QueueConfigView } from './queue-config'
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
