import type { Switch } from './types'

export function workspacePorts(sw: Switch) {
  return [...(sw.ports ?? [])].sort((a, b) => a.id.localeCompare(b.id, undefined, { numeric: true }))
}

export function workspaceClients(sw: Switch, portId: string) {
  const port = sw.ports?.find((p) => p.id === portId)
  const capability = port ? sw.capabilities == null || sw.capabilities.port_clients === true : sw.capabilities?.clients !== false
  const macs = port ? port.clients : sw.clients
  const unique = [...new Set((macs ?? []).map((mac) => mac.toUpperCase()))]
  return {
    supported: capability && macs != null,
    rows: unique.map((mac) => ({ mac, ports: (sw.ports ?? []).filter((p) => p.clients?.some((m) => m.toUpperCase() === mac)).map((p) => p.id) })),
  }
}
