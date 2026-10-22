import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from './anonymity'
import { ddnsFamily, globalServicePolicy, serviceState, type NetworkServicesView } from './network-service-read'
import { NetworkServicesSnapshot } from '@/tabs/NetworkServicesDetail'
import { DDNSSnapshot } from '@/tabs/DDNSDetail'

describe('network service read models', () => {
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
