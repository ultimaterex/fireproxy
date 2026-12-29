import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { ProtectionContent, type ProtectionView } from './ProtectionWorkspace'

const view: ProtectionView = { controls: [{ id: 'adblock', label: 'Ad block', runtime_enabled: true, system_policy: false }], queue: { enabled: false, mode: 'adaptive', upload_mbps: 0, wans: [{ id: 'private-wan-id', upload_mbps: 200 }] }, scan: { latest: { state: 'complete', findings: 0, truncated: true } }, country_rules: [{ country: 'GB', rule_id: 'private-rule-id' }] }
describe('read-only queue and protection posture', () => {
  it('keeps explicit DNS inputs and cached MSP association separate from engine mode and entitlement', () => {
    const html = renderToStaticMarkup(<ProtectionContent view={{ ...view, protect_inputs: { dns_runtime_enabled: false, dns_strict_policy: true, msp_association_reported: true } }} section="protect" />)
    expect(html).toContain('DNS protection runtime')
    expect(html).toContain('DNS strict policy flag')
    expect(html).toContain('>On<')
    expect(html).toContain('>Off<')
    expect(html).toContain('Cached MSP association')
    expect(html).toContain('>Reported<')
    expect(html).toContain('does not verify current ownership')
    expect(html).toContain('They do not determine the router engine mode')
    const missing = renderToStaticMarkup(<ProtectionContent view={{ ...view, protect_inputs: { dns_runtime_enabled: true } }} section="protect" />)
    expect(missing).toContain('Cached MSP association')
    expect(missing).not.toContain('Unmanaged')
    expect(missing).not.toContain('Default mode')
    expect(missing).not.toContain('>Reported<')
  })
  it('shows passive aggregate counters only in Ad Block and never browsing context', () => {
    const withStats: ProtectionView = { ...view, adblock_stats: { total_24h: 12, total_7d: 24, daily: [] } }
    const html = renderToStaticMarkup(<ProtectionContent view={withStats} section="adblock" />)
    expect(html).toContain('Reported Ad Block hits')
    expect(html).toContain('>12<')
    expect(html).toContain('Global service')
    expect(renderToStaticMarkup(<ProtectionContent view={withStats} section="protect" />)).not.toContain('Reported Ad Block hits')
    expect(renderToStaticMarkup(<ProtectionContent view={view} section="adblock" />)).not.toContain('Reported Ad Block hits')
  })
  it('keeps global DAP runtime separate from engine mode and device counts', () => {
    const html = renderToStaticMarkup(<ProtectionContent view={{ ...view, dap_runtime_enabled: false }} section="protect" />)
    expect(html).toContain('Global DAP feature')
    expect(html).toContain('>Off<')
    expect(html).toContain('Engine mode')
    expect(html).toContain('does not establish enforcement')
    expect(html).not.toContain('Strict mode')
  })
  it('distinguishes configured zero from unknown settings and measured throughput', () => {
    const html = renderToStaticMarkup(<ProtectionContent view={view} section="queue" />)
    expect(html).toContain('0 Mbps')
    expect(html).toContain('200 Mbps')
    expect(html).toContain('Unknown')
    expect(html).toContain('not measured throughput')
    expect(html).not.toContain('<input')
  })
  it('keeps global service and system policy separate without effective-device claims', () => {
    const html = renderToStaticMarkup(<ProtectionContent view={view} section="adblock" />)
    expect(html).toContain('Global service')
    expect(html).toContain('System policy override')
    expect(html).toContain('>On<')
    expect(html).toContain('>Off<')
    expect(html.toLowerCase()).toContain('effective')
  })
  it('does not turn a complete zero-finding task into a clean scan', () => {
    const html = renderToStaticMarkup(<ProtectionContent view={view} section="scan" />)
    expect(html).toContain('>Complete<')
    expect(html).toContain('Reported finding records')
    expect(html).toContain('does not establish a clean')
    expect(html).not.toContain('No vulnerabilities')
  })
  it('masks WAN and configured-country identifiers', () => {
    const anon = createAnon('protection-synthetic-test')
    expect(renderToStaticMarkup(<ProtectionContent view={view} section="queue" anon={anon} />)).not.toContain('private-wan-id')
    const html = renderToStaticMarkup(<ProtectionContent view={view} section="controls" anon={anon} />)
    expect(html).not.toContain('private-rule-id')
    expect(html).not.toContain('>GB<')
    expect(html).toContain('Region hidden')
  })
})

it('labels MSP counts and flags as cached reports without claiming outcomes', () => {
  const html = renderToStaticMarkup(<ProtectionContent view={{ ...view, msp_reported: { create: 0, ignore: 162, review: 103, fire_ai: true, alarm_apply: [{ id: 'default', state: 'ready' }] } }} section="protect" />)
  expect(html).toContain('Cached MSP-reported fields')
  expect(html).toContain('>103<')
  expect(html).toContain('period, freshness and count definitions are unknown')
  expect(html).toContain('does not establish entitlement or active processing')
  expect(html).toContain('do not establish an applied configuration or review outcome')
})

it('describes retained block buckets as distinct bounded observations', () => {
 const html = renderToStaticMarkup(<ProtectionContent view={{ ...view, recent_block_stats: { omitted: 1, buckets: [{ timestamp: 1700000000, duration: 86400, entries: [{ kind: 'block::country', devices: 2, sample_records: 5 }] }] } }} section="protect" />)
 expect(html).toContain('Reported retained block buckets')
 expect(html).toContain('not block totals and not additive across buckets')
 expect(html).toContain('example records 5')
 expect(html).toContain('1 malformed, unsupported or excess')
})

it('presents router bridge STP without claiming complete topology and hides port names in anonymity mode', () => {
 const x: ProtectionView = { ...view, router_bridge_stp: { ports: [{ interface: 'private0', role: 'root', state: 'forwarding' }], omitted: 0 } }
 const html = renderToStaticMarkup(<ProtectionContent view={x} section="protect" />)
 expect(html).toContain('Router-reported bridge STP')
 expect(html).toContain('absence does not establish healthy or disabled STP')
 expect(html).toContain('private0')
 const anonymous = renderToStaticMarkup(<ProtectionContent view={x} section="protect" anon={createAnon('anonymous-123456789')} />)
 expect(anonymous).not.toContain('private0')
 expect(anonymous).toContain('Port 1')
})

it('labels DAP state event counts as observations rather than outcomes', () => {
 const html=renderToStaticMarkup(<ProtectionContent section="protect" view={{ ...view, dap_state_events: { reported: 2, optimizing: 1, learning: 1, disabled: 0, not_applicable: 0, unknown: 0, omitted: 0 } }} />)
 expect(html).toContain('Latest reported DAP state labels')
 expect(html).toContain('not a complete device population')
 expect(html).toContain('successful optimization or effective protection')
})

it('hides reported block example identifiers in anonymity mode', () => {
 const x: ProtectionView = { ...view, recent_block_stats: { omitted: 0, buckets: [{ timestamp: 1700000000, duration: 86400, entries: [{ kind: 'block::country', sample_records: 1, samples_omitted: 0, samples: [{ device: '02:00:00:00:00:01', destination: 'example.test' }] }] }] } }
 const privateHTML=renderToStaticMarkup(<ProtectionContent view={x} section="protect" />)
 expect(privateHTML).toContain('example.test')
 const anonymous=renderToStaticMarkup(<ProtectionContent view={x} section="protect" anon={createAnon('anonymous-123456789')} />)
 expect(anonymous).not.toContain('example.test')
 expect(anonymous).not.toContain('02:00:00:00:00:01')
 expect(anonymous).toContain('Example identifiers are hidden')
})

it('labels a false boot marker without claiming a live health check',()=>{const html=renderToStaticMarkup(<ProtectionContent section="protect" view={{...view,boot_complete:false}} />);expect(html).toContain('Not reported complete');expect(html).toContain('not a current health check')})
