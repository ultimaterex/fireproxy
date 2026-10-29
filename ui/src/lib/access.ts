import type { FwAppStatus } from './types'
export type AccessClient = { id: string; name?: string; identity?: string; last_visit?: number; paired_at?: number; self?: boolean }
export type AccessView = { status: FwAppStatus; inventory?: { clients: AccessClient[]; omitted?: number }; refreshed_at?: string }
const record = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
export function isAccessStatus(value: unknown): value is FwAppStatus {
  return record(value) && typeof value.paired === 'boolean' && typeof value.state === 'string'
    && ['device_name', 'email', 'box_ip'].every((key) => value[key] === undefined || typeof value[key] === 'string')
}
export function isAccessView(value: unknown): value is AccessView {
  if (!record(value) || !isAccessStatus(value.status)) return false
  if (value.refreshed_at !== undefined && (typeof value.refreshed_at !== 'string' || !Number.isFinite(Date.parse(value.refreshed_at)))) return false
  if (value.inventory === undefined) return true
  if (!value.status.paired) return false
  const inventory = value.inventory
  if (!record(inventory) || !Array.isArray(inventory.clients)) return false
  if (inventory.omitted !== undefined && (!Number.isSafeInteger(inventory.omitted) || (inventory.omitted as number) < 0)) return false
  const ids = new Set<string>(); let selfCount = 0
  return inventory.clients.every((client: unknown) => {
    if (!record(client) || typeof client.id !== 'string' || !client.id.trim() || ids.has(client.id)) return false
    ids.add(client.id)
    if (!['name', 'identity'].every((key) => client[key] === undefined || typeof client[key] === 'string')) return false
    if (!['last_visit', 'paired_at'].every((key) => client[key] === undefined || Number.isSafeInteger(client[key]) && (client[key] as number) >= 0 && (client[key] as number) < 253402300800)) return false
    if (client.self !== undefined && typeof client.self !== 'boolean') return false
    if (client.self === true && ++selfCount > 1) return false
    return true
  })
}
