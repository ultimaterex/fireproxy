import { describe, expect, it } from 'vitest'
import { trafficInterfaces, trafficRate } from './throughput'
import type { LatestView } from './types'
const view = { snapshot: { ts: 1700000000, wan: { eth0: {} } }, rates: { eth0: { rx_mbps: 20, tx_mbps: 5 }, eth1: { rx_mbps: 5, tx_mbps: 20 }, br0: { rx_mbps: 0, tx_mbps: 0 }, wg0: { rx_mbps: 2, tx_mbps: 3 } } } as unknown as LatestView

describe('interface throughput', () => {
  it('uses router receive/transmit direction for WAN and LAN correctly', () => {
    expect(trafficRate(view, 'eth0', 'wan')).toEqual({ upload: 5, download: 20 })
    expect(trafficRate(view, 'eth1', 'lan')).toEqual({ upload: 5, download: 20 })
    expect(trafficRate(view, 'br0', 'lan')).toEqual({ upload: 0, download: 0 })
    expect(trafficRate(view, 'missing', 'lan')).toEqual({ upload: null, download: null })
  })
  it('separates WAN, physical LAN and reported bridge interfaces without summing overlapping counters', () => {
    expect(trafficInterfaces(view, [], 'wan').map((row) => row.iface)).toEqual(['eth0'])
    expect(trafficInterfaces(view, [{ name: 'LAN', type: 'lan', intfs: ['br0'] }], 'lan').map((row) => row.iface)).toEqual(['br0', 'eth1'])
    expect(trafficInterfaces(null, [], 'wan')).toEqual([])
  })
})
