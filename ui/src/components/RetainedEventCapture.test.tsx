import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { FrozenEventCoverage, FrozenEventDetails, RetainedEventCapture } from './RetainedEventCapture'
const noop = () => {}
describe('retained event reader', () => {
  it('requires an advertised capability and explicit capture', () => {
    const html = renderToStaticMarkup(<RetainedEventCapture anon={null} onHistory={noop} onAgent={noop} />)
    expect(html).toContain('Capture retained events')
    expect(html).toContain('No retained event capture acquired')
    expect(html).toContain('capability only')
    expect(html).toContain('disabled')
  })
  it('unmounts private reader and controls under anonymity', () => {
    const html = renderToStaticMarkup(<RetainedEventCapture anon={createAnon('retained-events')} onHistory={noop} onAgent={noop} />)
    expect(html).toContain('No retained event read is requested')
    expect(html).not.toContain('Capture retained events')
    expect(html).not.toContain('Retained event source')
  })
  it('labels retained membership and expiry/deletion limits without a whole history claim', () => {
    const html = renderToStaticMarkup(<FrozenEventCoverage timeZone="UTC" snapshot={{ id: 'a'.repeat(32), query: { source: 'activity', scope: 'retained' }, captured_at: 1700000000000, expires_at: 1700000600000, coverage: 'retained-members', retained_count: 50, window_count: 50, oldest: 1690000000, newest: 1700000000, raw_count: 50, excluded_hidden: 5, total_records: 45 }} />)
    expect(html).toContain('50 retained members read atomically')
    expect(html).toContain('45 visible events')
    expect(html).toContain('5 source-hidden activities excluded')
    expect(html).toContain('does not reconstruct expired or deleted events')
    expect(html).toContain('not configured retention promises')
  })
  it('keeps source score and payload time separate and failed outcomes explicit', () => {
    const html = renderToStaticMarkup(<FrozenEventDetails timeZone="UTC" event={{ id: '1'.padStart(64, '0'), timestamp: 1700000000, reported_timestamp: 1699999999, category: 'cmd', kind: 'policy', success: false }} />)
    expect(html).toContain('Indexed time')
    expect(html).toContain('Payload-reported time')
    expect(html).toContain('Failed')
    expect(html).toContain('Unknown')
  })
})
