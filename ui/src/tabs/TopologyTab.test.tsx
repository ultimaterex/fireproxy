import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { NavigationViewStateContext } from '@/lib/navigation-view-state'
import { TopologyTab } from './TopologyTab'
import { routerRackUnit } from '@/vrack/router-unit'
import { resolveGenericShelf } from '@/vrack/engine'
import { reportedRouterPorts } from '@/lib/ports'
import type { IfaceStats } from '@/lib/types'

const eth0: IfaceStats = { rx_bytes: 1024, tx_bytes: 2048, carrier: true, speed_mbps: 1000 }
const eth1: IfaceStats = { rx_bytes: 4096, tx_bytes: 8192, carrier: true, speed_mbps: 2500 }
function render(model: string, state: [string, unknown][] = []) {
  return renderToStaticMarkup(
    <NavigationViewStateContext.Provider value={new Map(state)}>
      <TopologyTab
        view={{ box: { model, name: 'Test router' }, switches: [], tree: [] }}
        network={[{ name: 'wan', type: 'wan', intfs: ['eth1'], ip: '192.0.2.1' }]}
        ifaces={{ eth0, eth1 }} devices={[]}
        onOpenSwitchClients={() => {}} onSelectLan={() => {}}
      />
    </NavigationViewStateContext.Provider>,
  )
}

describe('Topology router interfaces', () => {
  it('renders only two reported Crystal jacks in the tree', () => {
    const html = render('crystal')
    expect(html).toContain('title="eth0 · 1G"')
    expect(html).toContain('title="eth1 · wan · 2.5G"')
    expect(html).not.toContain('title="Port 3')
  })
  it('maps Crystal selected jack 2 to eth1 telemetry and WAN membership', () => {
    const html = render('crystal', [['topology.selectedGoldPort', 2]])
    expect(html).toContain('eth1 · WAN')
    expect(html).toContain('2.5G')
    expect(html).toContain('192.0.2.1')
    expect(html).not.toContain('Port unavailable')
  })
  it('renders a generic Crystal VRACK router rather than omitting unknown hardware', () => {
    const ports = reportedRouterPorts({ eth0, eth1 }, 'crystal')
    const unit = routerRackUnit({ model: 'crystal', name: 'Test router' }, { ifaces: { eth0, eth1 }, linkGold: new Set(), wanByPort: new Map() }, ports)!
    const layout = resolveGenericShelf(unit, 'firewalla')
    expect(unit.ports?.map((port) => port.id)).toEqual(['1', '2'])
    expect(layout.jacks.map((jack) => jack.id)).toEqual(['1', '2'])
  })
  it('preserves Gold four-port chassis and reversed interface mapping', () => {
    const html = render('gold-se', [['topology.selectedGoldPort', 3]])
    expect(html).toContain('Port 3 · WAN')
    expect(html).toContain('title="Port 4')
  })
})

