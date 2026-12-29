import { describe, expect, it } from 'vitest'
import { appendThroughputSample, trafficInterfaces, trafficRate } from './throughput'
import type { LatestView } from './types'
const view = { snapshot: { ts: 1700000000, wan: { eth0: {} } }, rates: { eth0: { rx_mbps: 20, tx_mbps: 5 }, eth1: { rx_mbps: 5, tx_mbps: 20 }, br0: { rx_mbps: 0, tx_mbps: 0 }, wg0: { rx_mbps: 2, tx_mbps: 3 } } } as unknown as LatestView

describe('interface throughput', () => {
  it('starts a new history on a backward source clock and retains later samples', () => {
    const sample = (ts: number) => ({ ...view, snapshot: { ...view.snapshot, ts } })
    const original = [sample(100), sample(101)]
    expect(appendThroughputSample(original, sample(101))).toBe(original)
    const corrected = appendThroughputSample(original, sample(50))
    expect(corrected.map(row => row.snapshot.ts)).toEqual([50])
    expect(appendThroughputSample(corrected, sample(51)).map(row => row.snapshot.ts)).toEqual([50, 51])
    expect(original.map(row => row.snapshot.ts)).toEqual([100, 101])
  })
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
