import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { NetworkTab } from './NetworkTab'
import type { WanTest } from '@/lib/types'

describe('WAN last-test age', () => {
  const start = 1_700_000_000_000
  const render = (nowMs: number, wanTest: WanTest) => renderToStaticMarkup(
    <NetworkTab network={[]} nowMs={nowMs} wanTest={wanTest} onSelectLan={() => {}} />,
  )

  it('advances existing test ages with the bootstrap clock for seconds and milliseconds', () => {
    const wanTest = { connected: true, wans: {
      eth1: { ts: start / 1000 }, eth2: { ts: start },
    } }
    expect(render(start + 60_000, wanTest)).toContain('eth1 · Checked 1m ago')
    const later = render(start + 3_600_000, wanTest)
    expect(later).toContain('eth1 · Checked 1h ago')
    expect(later).toContain('eth2 · Checked 1h ago')
  })

  it('ages a new test received after the original mount time', () => {
    const wanTest = { connected: true, wans: { eth1: { ts: (start + 120_000) / 1000 } } }
    expect(render(start + 125_000, wanTest)).toContain('eth1 · Checked 5s ago')
    expect(render(start + 240_000, wanTest)).toContain('eth1 · Checked 2m ago')
  })

  it('marks stale init extras separately from the WAN interface data', () => {
    const markup = renderToStaticMarkup(
      <NetworkTab network={[]} nowMs={start} onSelectLan={() => {}}
        extrasProvenance={{ source: 'fw-app-init', stale: true, reason: 'fallback' }} />,
    )
    expect(markup).toContain('WAN settings may be outdated')
    expect(markup).toContain('Control')
    expect(markup).not.toContain('supplied by')
  })

  it('distinguishes loading, failed reads, and successfully reported empty interfaces', () => {
    const output = (networkState: 'loading' | 'ready' | 'error') => renderToStaticMarkup(
      <NetworkTab network={[]} networkState={networkState} nowMs={start} onSelectLan={() => {}} />,
    )
    expect(output('loading')).toContain('Loading WAN interfaces…')
    expect(output('error')).toContain('WAN interfaces could not be loaded.')
    expect(output('ready')).toContain('No WAN interfaces reported by the current source.')
    expect(output('loading')).not.toContain('No WAN interfaces reported')
  })

  it('shows enabled features while hiding disabled and unreported features', () => {
    const output = renderToStaticMarkup(
      <NetworkTab network={[]} features={{ dual_wan: true, single_wan_conn_check: false }} nowMs={start} onSelectLan={() => {}} />,
    )
    expect(output).toContain('Dual WAN')
    expect(output).not.toContain('Connection checks')
    expect(output).not.toContain('dual_wan')
    expect(render(start, { connected: true, wans: {} })).not.toContain('Connection checks off')
  })
})
