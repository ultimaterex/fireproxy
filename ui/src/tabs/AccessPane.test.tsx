import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ConnectorStatus, PairedClients } from './AccessPane'
import type { FwAppStatus } from '@/lib/types'
import { eventDate } from '@/lib/upstream-events'

const paired: FwAppStatus = { paired: true, state: 'ready', secrets_ready: true, device_name: 'Synthetic phone', email: 'synthetic@example.test', box_ip: '192.0.2.1' }
const render = (status: FwAppStatus, anonymous = false) => renderToStaticMarkup(<ConnectorStatus status={status} anonymous={anonymous} />)
describe('connector access coverage', () => {
  it('renders server identity markers only and distinguishes unknown timestamps', () => {
    const clients = [{ id: 'synthetic-other', name: 'FireProxy' }, { id: 'synthetic-self', name: 'Phone', self: true, last_visit: 1700000000 }]
    const html = renderToStaticMarkup(<PairedClients clients={clients} anonymous={false} />)
    expect(html.match(/This connector/g)).toHaveLength(1)
    expect(html).toContain('Principal details')
    expect(html).not.toContain('<details open')
    expect(html).toContain('Last visit')
    expect(html).toContain('—')
    const hidden = renderToStaticMarkup(<PairedClients clients={clients} anonymous />)
    expect(hidden).not.toContain('synthetic-other')
    expect(hidden).not.toContain('synthetic-self')
    expect(hidden).not.toContain('Phone')
    expect(hidden).toContain('Hidden')
  })
  it('keeps duplicate names identifiable through details and uses the box timezone', () => {
    const clients = [{ id: 'synthetic-one', name: 'Same name', last_visit: 1700000000 }, { id: 'synthetic-two', name: 'Same name', self: true }]
    const html = renderToStaticMarkup(<PairedClients clients={clients} anonymous={false} timeZone="America/Buenos_Aires" />)
    expect(html).toContain('synthetic-one')
    expect(html).toContain('synthetic-two')
    expect(html.match(/This connector/g)).toHaveLength(1)
    expect(html).toContain(eventDate(1700000000, 'America/Buenos_Aires'))
    expect(html).toContain('Client types and access levels are not reported')
    expect(renderToStaticMarkup(<PairedClients clients={clients} anonymous={false} timeZone="Invalid/Zone" />)).toContain('Times · UTC')
  })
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
