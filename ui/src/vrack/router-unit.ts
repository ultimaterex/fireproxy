import type { RouterPort } from '@/lib/ports'
import type { BoxInfo, IfaceStats, NetIface, Switch } from '@/lib/types'

export function routerRackUnit(
  box: BoxInfo | null | undefined,
  opts: {
    ifaces?: Record<string, IfaceStats>
    linkGold: Set<number>
    wanByPort: Map<number, NetIface>
  },
  routerPorts: RouterPort[],
): Switch | undefined {
  if (!box) return undefined
  return {
    mac: boxMac(box),
    name: box.name,
    model: box.license || box.model,
    kind: 'box',
    healthy: true,
    ports: routerPorts.map(({ n, iface }) => ({
      id: String(n),
      up: opts.linkGold.has(n) || opts.wanByPort.has(n) || !!opts.ifaces?.[iface]?.carrier,
    })),
  }
}

function boxMac(box: BoxInfo): string {
  const first = box.macs?.[0]
  if (!first) return '__box__'
  return typeof first === 'string' ? first : first.mac || '__box__'
}

