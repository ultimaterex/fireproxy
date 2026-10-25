import { describe, expect, it } from 'vitest'

import { normalizeFeaturesView } from './FeaturesDNSSettings'

describe('normalizeFeaturesView', () => {
  it('defaults missing feature and DNS data', () => {
    expect(normalizeFeaturesView({ status: { state: 'lan-ok' } })).toEqual({
      status: { state: 'lan-ok' },
      features: [],
      dns: {
        unbound_summary: 'Unknown',
        doh_enabled: null,
        doh_known: false,
        unbound_known: false,
        doh_selected: [],
        config_writable: false,
      },
    })
  })

  it('defaults missing DNS fields independently', () => {
    expect(
      normalizeFeaturesView({
        status: { state: 'lan-ok' },
        dns: { doh_enabled: true, doh_known: true },
      }).dns,
    ).toEqual({
      unbound_summary: 'Unknown',
      doh_enabled: true,
      doh_known: true,
      unbound_known: false,
      doh_selected: [],
      config_writable: false,
    })
  })
  it('does not trust old or malformed enabled values without explicit known state', () => {
    const features = [
      { id: 'doh', label: 'DoH', enabled: false, writable: true, confirm: true, known: false },
      { id: 'unbound', label: 'Unbound', enabled: true, writable: true, confirm: true },
      { id: 'adblock', label: 'Ad Block', enabled: 'false', writable: true, confirm: false, known: true },
    ]
    const view = normalizeFeaturesView({ features } as unknown as Parameters<typeof normalizeFeaturesView>[0])
    expect(view.features.every(feature => !feature.known && !feature.writable)).toBe(true)
    expect(normalizeFeaturesView({ dns: { doh_enabled: false, unbound_summary: 'off' } }).dns).toMatchObject({ doh_enabled: null, unbound_summary: 'Unknown' })
    expect(normalizeFeaturesView({ dns: { doh_enabled: false, doh_known: true } }).dns.doh_enabled).toBe(false)
  })
})
