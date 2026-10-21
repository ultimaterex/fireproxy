import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { AlarmEventDetails } from './AlarmEventDetails'
import { anonymizeAlarms, createAnon } from '@/lib/anonymity'
import type { AlarmSample } from '@/lib/types'

describe('alarm event details', () => {
  it('uses direction to label the remote endpoint without assuming a block', () => {
    const inbound = renderToStaticMarkup(<AlarmEventDetails event={{ direction: 'inbound', remote_ip: '198.51.100.25', remote_port: '1234', device_port: '443' }} />)
    expect(inbound).toContain('Source')
    expect(inbound).not.toContain('Blocked')
    const outbound = renderToStaticMarkup(<AlarmEventDetails event={{ direction: 'outbound', remote_name: 'example.test', result: 'block', result_method: 'auto' }} />)
    expect(outbound).toContain('Destination')
    expect(outbound).toContain('Blocked')
    expect(outbound).toContain('Automatically')
  })
  it('keeps missing event metrics absent and renders explicit zero', () => {
    expect(renderToStaticMarkup(<AlarmEventDetails event={{}} />)).toBe('')
    const html = renderToStaticMarkup(<AlarmEventDetails event={{ upload: 0, destinations: [{ name: 'example.test', bytes: 1024 }] }} />)
    expect(html).toContain('0 B')
    expect(html).toContain('Top destinations')
    expect(html).not.toContain('Previous 24 hours')
  })
  it('masks identifiers and omits unstructured intelligence in anonymity mode', () => {
    const alarm: AlarmSample = { aid: 1, message: 'private.test', event: {
      remote_ip: '198.51.100.25', remote_name: 'private.test', network: 'Secret network', reason: 'Secret evidence', category: 'Secret category', tags: ['Secret tag'], device_vendor: 'Secret vendor',
      begin: 1700000000, last24_history: [{ ts: 1700000000, upload: 0 }], destinations: [{ name: 'private.test', bytes: 1024 }],
    } }
    const result = anonymizeAlarms(createAnon('alarm-event-test'), [alarm])[0]
    const json = JSON.stringify(result)
    for (const value of ['198.51.100.25', 'private.test', 'Secret network', 'Secret evidence', 'Secret category', 'Secret tag', 'Secret vendor']) expect(json).not.toContain(value)
    expect(result.event?.last24_history?.[0].ts).toBe(result.event?.begin)
    expect(result.event?.last24_history?.[0].upload).toBe(0)
  })
})
