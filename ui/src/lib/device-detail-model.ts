import { preferredName } from '@/lib/format'
import type { Device, RankedFlow, WirelessClient } from '@/lib/types'

/** Redis local:domain:suffix when known — empty if unset (no invented default). */
export function normalizeDomainSuffix(suffix?: string | null): string {
  return (suffix ?? '').trim().replace(/^\.+|\.+$/g, '').toLowerCase()
}

/** Hostname label only — strip a trailing known suffix if present. */
export function dnsHostnameLabel(host: string, suffix: string): string {
  const h = host.trim()
  const s = normalizeDomainSuffix(suffix)
  if (!h || !s) return h
  const lower = h.toLowerCase()
  const tail = '.' + s
  if (lower.endsWith(tail) && lower.length > tail.length) {
    return h.slice(0, h.length - tail.length)
  }
  return h
}

export function formatLocalFQDN(host: string, suffix?: string | null): string {
  const s = normalizeDomainSuffix(suffix)
  const label = dnsHostnameLabel(host, s)
  if (!label) return ''
  return s ? `${label}.${s}` : label
}

export type DeviceDetailModel = {
  mac: string
  name: string
  ip?: string
  ipv6?: string[]
  vendor?: string
  type?: string
  local_domain?: string
  last_active_ts?: number
  hostname?: string
  os?: string
  upload?: number
  download?: number
  traffic_24h?: Device['traffic_24h']
  destinations_24h?: Device['destinations_24h']
  top_dests?: RankedFlow[]
  tx_kbps?: number
  rx_kbps?: number
  ssid?: string
  band?: string
  ap_mac?: string
  ap_name?: string
  intf_uuid?: string
  tag_ids?: string[]
  dap?: Device['dap']
  ports?: Device['ports']
}

export function deviceFromCatalog(
  d: Device | undefined,
  wifi?: WirelessClient | null,
): DeviceDetailModel | null {
  if (!d && !wifi) return null
  if (!d && wifi) {
    return {
      mac: wifi.mac,
      name: wifi.name?.trim() || wifi.hostname?.trim() || wifi.mac,
      ip: wifi.ip,
      hostname: wifi.hostname,
      os: wifi.os,
      tx_kbps: wifi.tx_kbps,
      rx_kbps: wifi.rx_kbps,
      ssid: wifi.ssid,
      band: wifi.band,
      ap_mac: wifi.ap_mac,
      ap_name: wifi.ap_name,
      last_active_ts: Date.now() / 1000,
    }
  }
  const cat = d!
  return {
    mac: cat.mac,
    name: preferredName(cat),
    ip: cat.ip || wifi?.ip,
    ipv6: cat.ipv6,
    vendor: cat.vendor,
    type: cat.type,
    local_domain: cat.local_domain,
    last_active_ts: cat.last_active_ts,
    hostname: cat.hostname || wifi?.hostname,
    os: cat.os || wifi?.os,
    upload: cat.upload,
    download: cat.download,
    top_dests: cat.top_dests,
    traffic_24h: cat.traffic_24h,
    destinations_24h: cat.destinations_24h,
    tx_kbps: cat.tx_kbps || wifi?.tx_kbps,
    rx_kbps: cat.rx_kbps || wifi?.rx_kbps,
    ssid: cat.ssid || wifi?.ssid,
    band: cat.band || wifi?.band,
    ap_mac: cat.ap_mac || wifi?.ap_mac,
    ap_name: cat.ap_name || wifi?.ap_name,
    intf_uuid: cat.intf_uuid,
    tag_ids: cat.tag_ids,
    dap: cat.dap,
    ports: cat.ports,
  }
}

export function groupNameFor(
  d: DeviceDetailModel,
  labelTag: (id: string, preferType?: string) => string,
): string | undefined {
  const id = d.tag_ids?.[0]
  if (!id) return undefined
  return labelTag(id, 'group')
}
