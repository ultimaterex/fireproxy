import type { Anon } from './anonymity'
import type { Device } from './types'

export type PassiveScanFinding = { port?: number; protocol?: string; service?: string; records: number }
export type PassiveScanHost = { id: string; device?: string; observed_at?: number; finding_records?: number; groups: PassiveScanFinding[]; findings_omitted?: number }
export type PassiveScanTask = { state?: string; started?: number; ended?: number; reported_hosts?: number; pending_hosts?: number; findings?: number; truncated?: boolean; result_rows?: PassiveScanHost[]; results_omitted?: number }
export const scanService = (value?: string) => ({ ftp: 'FTP', ssh: 'SSH', telnet: 'Telnet', http: 'HTTP', mysql: 'MySQL', redis: 'Redis' }[value || ''] || 'Unknown service')
export function scanTarget(row: PassiveScanHost, devices: Device[], anon: Anon | null) {
  const device = row.device ? devices.find(entry => entry.mac.toUpperCase() === row.device!.toUpperCase()) : undefined
  const label = row.device ? anon ? anon.entityName(row.device, 'device', device?.name || row.device) : device?.name || row.device : 'Unresolved scan target'
  return { label, mac: row.device ? anon ? anon.fakeMAC(row.device) : row.device : undefined, knownDevice: !!device }
}
export function scanResultMatches(row: PassiveScanHost, devices: Device[], anon: Anon | null, query: string) {
  const target = scanTarget(row, devices, anon), filter = query.trim().toLowerCase()
  return !filter || [target.label, target.mac, ...row.groups.flatMap(group => [scanService(group.service), group.protocol, group.port == null ? undefined : String(group.port)])].some(value => value?.toLowerCase().includes(filter))
}
