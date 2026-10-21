import type { NetIface, VPNInventory, VirtWAN } from './types'

export function virtualWanScope(group: VirtWAN, network: NetIface[], vpn: VPNInventory | null): 'wan' | 'vpn' | 'unknown' {
  const members = group.wans ?? []
  const physical = new Set(network.filter((iface) => iface.type === 'wan').flatMap((iface) => [iface.uuid, iface.name]).filter(Boolean))
  if (members.some((member) => physical.has(member))) return 'wan'
  const profiles = new Set([
    ...(vpn?.client_profiles ?? []).flatMap((family) => family.profiles ?? []),
    ...(vpn?.wg_clients ?? []),
  ].map((profile) => profile.profile_id).filter(Boolean))
  return members.length > 0 && members.every((member) => profiles.has(member)) ? 'vpn' : 'unknown'
}
