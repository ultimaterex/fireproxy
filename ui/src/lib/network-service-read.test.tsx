import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from './anonymity'
import { isDDNSResponse, isServicesResponse, ddnsFamily, globalServicePolicy, serviceState, type NetworkServicesView } from './network-service-read'
import { NetworkServicesSnapshot } from '@/tabs/NetworkServicesDetail'
import { DDNSSnapshot } from '@/tabs/DDNSDetail'

describe('network service read models', () => {
  it('reports configured WAN selection separately from override and publication, masking identities', () => {
    const view = { wan_binding: { mode: 'wan' as const, wan: { id: 'private-wan-id', name: 'Synthetic private WAN' }, address_override: true } }
    const html = renderToStaticMarkup(<DDNSSnapshot view={view} anon={null} />)
    expect(html).toContain('Synthetic private WAN')
    expect(html).toContain('Configured (address withheld)')
    expect(html).toContain('does not verify the active outgoing WAN')
    expect(html).toContain('takes precedence')
    const hidden = renderToStaticMarkup(<DDNSSnapshot view={view} anon={createAnon('ddns-binding')} />)
    expect(hidden).not.toContain('private-wan-id')
    expect(hidden).not.toContain('Synthetic private WAN')
    expect(hidden).toContain('Selected WAN (identity hidden)')
    expect(renderToStaticMarkup(<DDNSSnapshot view={{ wan_binding: { mode: 'automatic', address_override: false } }} anon={null} />)).toContain('Automatic')
    expect(renderToStaticMarkup(<DDNSSnapshot view={{ wan_binding: { mode: 'unreported', address_override: false } }} anon={null} />)).toContain('Selected WAN unresolved')
  })
  it('keeps absent state and configured false distinct', () => {
    expect(serviceState()).toBe('Unavailable')
    expect(serviceState(false)).toBe('Disabled')
    expect(globalServicePolicy(false)).toBe('Not enabled globally')
    expect(ddnsFamily({ ipv4_enabled: true })).toBe('Unavailable')
    expect(ddnsFamily({ ipv4_enabled: true, ipv6_enabled: false })).toBe('IPv4')
  })
  it('renders unknown coverage, explicit zero entries and resolver anonymity', () => {
    const services: NetworkServicesView = { doh: { feature_enabled: true, global_policy: false }, unbound: {}, ntp: {}, radius: {}, selected_resolvers: ['Synthetic private resolver'], available_resolvers: [], radius_client_entries: 0 }
    const html = renderToStaticMarkup(<NetworkServicesSnapshot services={services} anon={null} />)
    expect(html).toContain('Not enabled globally')
    expect(html).toContain('Global client entries')
    expect(html).toContain('>0</dd>')
    expect(html).toContain('Unknown')
    const hidden = renderToStaticMarkup(<NetworkServicesSnapshot services={services} anon={createAnon('synthetic-services')} />)
    expect(hidden).not.toContain('Synthetic private resolver')
    expect(hidden).toContain('Resolver 1')
  })
  it('shows configured NTP network states and hides network identities in anonymity mode', () => {
    const services: NetworkServicesView = { doh: {}, unbound: {}, ntp: {}, radius: {}, selected_resolvers: [], available_resolvers: [], ntp_networks: [
      { id: 'private-network-id', label: 'Synthetic private LAN', state: 'inherit' },
      { id: 'second', label: 'Synthetic guest', state: 'exclude' },
      { id: 'third', label: 'Synthetic unset', state: 'unset' },
      { id: 'fourth', label: 'Synthetic unknown', state: 'unknown' },
    ] }
    const html = renderToStaticMarkup(<NetworkServicesSnapshot services={services} anon={null} />)
    for (const label of ['Inherit / reset', 'Excluded override', 'Not configured', 'Unknown override', 'Synthetic private LAN']) expect(html).toContain(label)
    const hidden = renderToStaticMarkup(<NetworkServicesSnapshot services={services} anon={createAnon('ntp')} />)
    expect(hidden).not.toContain('Synthetic private LAN')
    expect(hidden).not.toContain('private-network-id')
    expect(hidden).toContain('Network 1')
    expect(hidden).toContain('Inherit / reset')
  })
  it('masks DDNS hostname consistently without claiming published DNS', () => {
    const view = { hostname: 'synthetic.private.example.invalid', enabled: false }
    const html = renderToStaticMarkup(<DDNSSnapshot view={view} anon={createAnon('synthetic-services')} />)
    expect(html).not.toContain(view.hostname)
    expect(html).toContain('Published addresses')
    expect(html).toContain('Unavailable')
    expect(html).toContain('Disabled')
    expect(view.hostname).toBe('synthetic.private.example.invalid')
  })
})

it('validates service observations without coercing malformed booleans or inventories', () => {
  const services = { doh: {}, unbound: {}, ntp: {}, radius: {}, selected_resolvers: null, available_resolvers: [], radius_client_entries: 0 }
  expect(isServicesResponse({ services })).toBe(true)
  expect(isServicesResponse({ services: null })).toBe(true)
  for (const value of [{}, { services: { ...services, doh: { feature_enabled: 'false' } } }, { services: { ...services, selected_resolvers: {} } }, { services: { ...services, ntp_networks: [null] } }, { services: { ...services, radius_client_entries: -1 } }]) expect(isServicesResponse(value)).toBe(false)
})
it('validates DDNS binding presence instead of presenting omitted overrides as false', () => {
  expect(isDDNSResponse({ ddns: null })).toBe(true)
  expect(isDDNSResponse({ ddns: {} })).toBe(true)
  expect(isDDNSResponse({ ddns: { enabled: false, wan_binding: { mode: 'automatic', address_override: false } } })).toBe(true)
  for (const ddns of [{ enabled: 'false' }, { hostname: {} }, { wan_binding: { mode: 'automatic' } }, { wan_binding: { mode: 'wan', address_override: false } }]) expect(isDDNSResponse({ ddns })).toBe(false)
})
