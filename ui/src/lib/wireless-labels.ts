import type { WirelessAP, WirelessClient, WirelessNetwork } from '@/lib/types'

export function apLabel(ap: WirelessAP): string {
  return ap.name?.trim() || ap.mac
}

export function netKey(n: WirelessNetwork): string {
  return n.id || n.name
}

export function clientLabel(c: WirelessClient): string {
  return c.name?.trim() || c.hostname?.trim() || c.mac
}

export function clientOnNetwork(c: WirelessClient, n: WirelessNetwork): boolean {
  const ssid = c.ssid?.trim().toLowerCase()
  if (!ssid) return false
  const keys = [n.name, n.ssid]
    .map((s) => s?.trim().toLowerCase())
    .filter((s): s is string => !!s)
  return keys.includes(ssid)
}
