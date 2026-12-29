import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { isDNSAuthorityView, type DNSAuthorityView } from '@/lib/dns-authority'
import { DNSAuthorityObservation, DNSAuthorityRows } from './DNSAuthorityObservation'
import { DDNSDetail } from '@/tabs/DDNSDetail'
import { createAnon } from '@/lib/anonymity'

const at = '2026-10-26T12:00:00Z'
const empty = { status: 'no_data', authoritative: true, records: [], omitted: 0, observed_at: at }
const view: DNSAuthorityView = { hostname: 'router.example.test', zone: 'example.test', discovery: 'system_resolver_ns_records', authorities: [{ name: 'ns.example.test', endpoint: '192.0.2.53', a: { ...empty, status: 'records', records: [{ address: '192.0.2.1', ttl: 60 }] }, aaaa: empty }], authorities_omitted: 0, dnssec_validated: false, read_at: at }
describe('authoritative DNS observations', () => {
  it('presents TTL and negative evidence separately without claiming propagation or authenticated ownership', () => {
    expect(isDNSAuthorityView(view)).toBe(true)
    const html = renderToStaticMarkup(<DNSAuthorityRows view={view} timeZone="UTC" />)
    for (const text of ['192.0.2.1', 'TTL 60s', 'no records of this type', 'enclosing SOA', 'Queried endpoint']) expect(html).toContain(text)
    const card = renderToStaticMarkup(<DNSAuthorityObservation />)
    for (const text of ['No authoritative observation requested', 'recursion disabled', 'DNSSEC is not validated', 'ownership/success of a DDNS update']) expect(card).toContain(text)
    expect(card).not.toContain('192.0.2.1')
  })
  it('rejects contradictory discovery, missing endpoints, malformed family/address/TTL and forged DNSSEC claims', () => {
    for (const change of [{ discovery: 'failed' }, { zone: undefined }, { zone: 'unrelated.test' }, { dnssec_validated: true }, { authorities_omitted: -1 }, { authorities: [{ ...view.authorities[0], endpoint: undefined }] }, { authorities: [...view.authorities, ...view.authorities] }]) expect(isDNSAuthorityView({ ...view, ...change })).toBe(false)
    for (const a of [{ ...empty, status: 'records' }, { ...view.authorities[0].a, authoritative: false }, { ...view.authorities[0].a, records: [{ address: ':::', ttl: 1 }] }, { ...view.authorities[0].a, records: [{ address: '192.0.2.1', ttl: 4294967296 }] }, { ...empty, status: 'name_error', authoritative: false }, { ...empty, status: 'timeout' }, { ...empty, alias: 'SECRET' }]) expect(isDNSAuthorityView({ ...view, authorities: [{ ...view.authorities[0], a }] })).toBe(false)
    expect(isDNSAuthorityView({ ...view, discovery: 'failed', zone: undefined, authorities: [] })).toBe(true)
  })
  it('keeps aliases and mapped IPv6 records distinct from requested-owner A records', () => {
    const alias = { ...view, authorities: [{ ...view.authorities[0], a: { ...empty, status: 'alias', alias: 'other.example.test' }, aaaa: { ...empty, status: 'records', records: [{ address: '::ffff:192.0.2.1', ttl: 0 }] } }] }
    expect(isDNSAuthorityView(alias)).toBe(true)
    const html = renderToStaticMarkup(<DNSAuthorityRows view={alias} />)
    expect(html).toContain('target address records were not followed')
    expect(html).toContain('::ffff:192.0.2.1')
  })
  it('unmounts the authority reader in anonymity mode', () => {
    const html = renderToStaticMarkup(<DDNSDetail anon={createAnon('dns-authority-test')} />)
    expect(html).not.toContain('Observe authoritative DNS')
    expect(html).not.toContain('Authoritative DNS observations')
  })
})
