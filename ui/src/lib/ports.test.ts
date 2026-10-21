import { describe, expect, it } from 'vitest'
import { portChips, reportedRouterPorts } from './ports'

describe('reported router port indicators', () => {
  it('shows Crystal reported interfaces without Gold numbering or virtual interfaces', () => {
    const ports = reportedRouterPorts({ eth0: {}, eth1: {}, br0: {}, 'eth1.50': {}, wg0: {} }, 'crystal')
    expect(ports.map((port) => port.label)).toEqual(['eth0', 'eth1'])
    const chips = portChips(['eth1.50', 'eth2.50'], 50, ports)
    expect(chips).toHaveLength(2)
    expect(chips[0].unused).toBe(true)
    expect(chips[1]).toMatchObject({ label: 'eth1', tagged: true, unused: false, vid: 50 })
  })

  it('does not invent interface assignments from a VLAN ID alone', () => {
    const chips = portChips(undefined, 50, reportedRouterPorts({ eth0: {}, eth1: {} }, 'crystal'))
    expect(chips.every((chip) => chip.unused)).toBe(true)
  })

  it('adapts unknown models to reported Ethernet interfaces and leaves unknown inventory empty', () => {
    expect(reportedRouterPorts({ eth10: {}, eth2: {}, eth0: {} }, 'future-model').map((port) => port.iface)).toEqual(['eth0', 'eth2', 'eth10'])
    expect(reportedRouterPorts(undefined, 'crystal')).toEqual([])
  })

  it('preserves the verified four-port Gold numbering', () => {
    const ports = reportedRouterPorts({ eth0: {}, eth1: {} }, 'gold-se')
    expect(ports.map((port) => port.iface)).toEqual(['eth3', 'eth2', 'eth1', 'eth0'])
    expect(portChips(['eth0'], undefined, ports)[3]).toMatchObject({ n: 4, label: 'Port 4', unused: false })
  })
})
