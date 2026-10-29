import type { LatestView, NetIface } from './types'
import { managerKind } from './ports'
import { netLabel } from './format'
export type TrafficMode = 'wan' | 'lan'
// Stream samples arrive in source order. A backward timestamp indicates a new
// clock epoch: keep the new observation, but don't join incompatible histories.
export function appendThroughputSample(rows: LatestView[], sample: LatestView): LatestView[] {
  const previous = rows.at(-1)
  if (!previous) return [sample]
  if (sample.snapshot.ts < previous.snapshot.ts) return [sample]
  if (sample.snapshot.ts === previous.snapshot.ts) return rows
  return [...rows, sample].slice(-120)
}
export function trafficInterfaces(view: LatestView | null, networks: NetIface[], mode: TrafficMode) {
  if (!view) return []
  const wan = new Set(Object.keys(view.snapshot.wan || {}))
  for (const net of networks.filter((n) => managerKind(n) === 'wan')) for (const iface of net.intfs || [net.name]) wan.add(iface)
  const lan = new Set(networks.filter((n) => managerKind(n) === 'lan').flatMap((n) => n.intfs || [n.name]))
  return Object.keys(view.rates || {}).filter((iface) => mode === 'wan' ? wan.has(iface) : !wan.has(iface) && !/^(lo|wg|tun|tap)/.test(iface) && (lan.has(iface) || /^(eth\d+|en\w+|bond\d+)(\.\d+)?$/.test(iface))).sort().map((iface) => {
    const matching = networks.filter((n) => managerKind(n) === mode && (n.intfs || [n.name]).includes(iface))
    return { iface, label: matching.length === 1 ? `${netLabel(matching[0])} · ${iface}` : iface }
  })
}
export function trafficRate(view: LatestView, iface: string, mode: TrafficMode) {
  const rates = view.rates?.[iface]
  const valid = (value: number | null | undefined) => value != null && Number.isFinite(value) && value >= 0 ? value : null
  return { upload: valid(mode === 'wan' ? rates?.tx_mbps : rates?.rx_mbps), download: valid(mode === 'wan' ? rates?.rx_mbps : rates?.tx_mbps) }
}
