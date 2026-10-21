import { describe, expect, it } from 'vitest'
import { virtualWanScope } from './virtual-wan'
import type { NetIface, VPNInventory } from './types'

const network: NetIface[] = [{ name: 'eth0', uuid: 'wan-1', type: 'wan' }]
const vpn: VPNInventory = { client_profiles: [{ family: 'wireguard', profiles: [{ profile_id: 'vpn-a' }, { profile_id: 'vpn-b' }] }] }

describe('virtual WAN grouping', () => {
  it('places VPN-only failover groups under VPN', () => {
    expect(virtualWanScope({ wans: ['vpn-a', 'vpn-b'], type: 'primary_standby' }, network, vpn)).toBe('vpn')
  })
  it('keeps physical and mixed groups under WAN', () => {
    expect(virtualWanScope({ wans: ['wan-1'] }, network, vpn)).toBe('wan')
    expect(virtualWanScope({ wans: ['eth0', 'vpn-a'] }, network, vpn)).toBe('wan')
  })
  it('does not infer VPN membership from a group name or incomplete data', () => {
    expect(virtualWanScope({ name: 'Proton Miami', wans: ['unknown'] }, network, vpn)).toBe('unknown')
    expect(virtualWanScope({ wans: [] }, network, vpn)).toBe('unknown')
    expect(virtualWanScope({ wans: ['vpn-a'] }, network, null)).toBe('unknown')
  })
})
