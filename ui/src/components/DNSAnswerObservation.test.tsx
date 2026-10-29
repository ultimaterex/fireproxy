import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { isDNSObservation, type DNSObservation } from '@/lib/dns-observation'
import { DNSAnswerObservation, DNSAnswerRows } from './DNSAnswerObservation'

const view: DNSObservation = { hostname: 'router.example.test', resolver: 'fireproxy_server_system_resolver', coverage: 'server_resolver_answer_observation', limitations: [], a: { addresses: ['192.0.2.1'], status: 'answers', observed_at: '2026-10-26T12:00:00Z', omitted: 0 }, aaaa: { addresses: [], status: 'timeout', observed_at: '2026-10-26T12:00:01Z', omitted: 0 } }
describe('DNS observation fallback', () => {
  it('keeps IPv4 answers separate from an IPv6 failure', () => {
    expect(isDNSObservation(view)).toBe(true)
    const html = renderToStaticMarkup(<DNSAnswerRows view={view} timeZone="UTC" />)
    expect(html).toContain('192.0.2.1')
    expect(html).toContain('Resolver query timed out')
    expect(html).not.toContain('Published')
  })
  it('offers explicit lookup without claiming publication or requesting an update', () => {
    const html = renderToStaticMarkup(<DNSAnswerObservation />)
    for (const text of ['No DNS observation requested', 'Observe DNS answers', 'does not request a DDNS update', 'do not prove authoritative publication', 'system resolver']) expect(html).toContain(text)
  })
  it('discloses invalid resolver answers without presenting a partial result as complete', () => {
    const partial = { ...view, a: { ...view.a, invalid: 2 } }
    expect(isDNSObservation(partial)).toBe(true)
    expect(renderToStaticMarkup(<DNSAnswerRows view={partial} />)).toContain('invalid or wrong-family addresses withheld; the response may be incomplete')
    expect(isDNSObservation({ ...view, a: { ...view.a, invalid: -1 } })).toBe(false)
    expect(isDNSObservation({ ...view, a: { ...view.a, invalid: 'unknown' } })).toBe(false)
    expect(isDNSObservation({ ...view, a: { ...view.a, status: 'no_records_or_name', addresses: [], invalid: 1 } })).toBe(false)
    expect(isDNSObservation({ ...view, a: { ...view.a, status: 'timeout', addresses: [], invalid: 1 } })).toBe(false)
    expect(isDNSObservation({ ...view, a: { ...view.a, status: 'failed', addresses: [], invalid: 1 } })).toBe(true)
    expect(isDNSObservation(view)).toBe(true) // older servers may omit the count
  })
  it('rejects contradictory statuses and malformed addresses', () => {
    for (const a of [{ ...view.a, addresses: [] }, { ...view.a, status: 'failed' }, { ...view.a, addresses: ['SECRET'] }, { ...view.a, observed_at: '' }, { ...view.a, addresses: ['999.0.0.1'] }]) expect(isDNSObservation({ ...view, a })).toBe(false)
    expect(isDNSObservation({ ...view, coverage: 'authoritative' })).toBe(false)
    expect(isDNSObservation({ ...view, a: { ...view.a, status: 'no_records_or_name', addresses: [] } })).toBe(true)
    for (const address of [':', '::::', 'ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff', '2001::db8::1']) expect(isDNSObservation({ ...view, aaaa: { ...view.aaaa, status: 'answers', addresses: [address] } })).toBe(false)
    for (const address of ['::', '2001:db8::1', '2001:db8:0:1:2:3:4:5']) expect(isDNSObservation({ ...view, aaaa: { ...view.aaaa, status: 'answers', addresses: [address] } })).toBe(true)
  })
})
