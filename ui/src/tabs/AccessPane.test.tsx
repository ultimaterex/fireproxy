import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ConnectorStatus } from './AccessPane'
import type { FwAppStatus } from '@/lib/types'

const paired: FwAppStatus = { paired: true, state: 'ready', secrets_ready: true, device_name: 'Synthetic phone', email: 'synthetic@example.test', box_ip: '192.0.2.1' }
const render = (status: FwAppStatus, anonymous = false) => renderToStaticMarkup(<ConnectorStatus status={status} anonymous={anonymous} />)
describe('connector access coverage', () => {
  it('identifies this installation from status origin even when named like a phone', () => {
    const html = render(paired)
    expect(html).toContain('This installation')
    expect(html).toContain('Synthetic phone')
    expect(html).toContain('Not checked')
    expect(html).not.toContain('LAN OK')
  })
  it('keeps pairing failures unknown and hides stale identity while unpaired', () => {
    const html = render({ ...paired, paired: false, state: 'error' })
    expect(html).toContain('Unavailable')
    expect(html).not.toContain('Not paired')
    expect(html).not.toContain('Synthetic phone')
    expect(render({ ...paired, paired: false, state: 'unpaired' })).toContain('Not paired')
  })
  it('does not expose identifiers in anonymous mode', () => {
    const html = render(paired, true)
    for (const value of [paired.device_name!, paired.email!, paired.box_ip!]) expect(html).not.toContain(value)
    expect(html).toContain('user@example.com')
  })
})
