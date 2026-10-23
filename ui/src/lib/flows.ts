import type { Anon } from './anonymity'

export type FlowRecord = {
  id: string; timestamp: number; outcome: 'observed' | 'blocked' | 'unknown'; device?: string; device_ip?: string
  peer?: string; peer_name?: string; peer_device?: string; protocol?: string; direction?: string
  device_port?: number; peer_port?: number; upload?: number; download?: number; count?: number; duration?: number; rule?: string; reason?: string
}
export type FlowView = {
  scope: 'network' | 'local'; outcome: string; device?: string; begin: number; end: number
  limit: number; coverage: 'returned-records'; records: FlowRecord[]; omitted?: number
}
export type FlowSelection = { provider?: 'agent-snapshot'; snapshotID?: string; id: string; scope: 'network' | 'local'; outcome: 'all' | 'observed' | 'blocked'; device: string; begin: number; end: number }

export function displayedFlows(records: FlowRecord[], anon: Anon | null): FlowRecord[] {
  return anon ? records.map(row => ({
    ...row, timestamp: anon.shiftTS(row.timestamp), device: row.device ? anon.fakeMAC(row.device) : undefined,
    device_ip: row.device_ip ? anon.fakeIP(row.device_ip) : undefined,
    peer: row.peer ? anon.fakeIP(row.peer) : undefined, peer_name: row.peer_name ? 'Peer hidden' : undefined,
    peer_device: row.peer_device ? anon.fakeMAC(row.peer_device) : undefined,
    protocol: row.protocol && ['tcp', 'udp', 'icmp', 'icmp6'].includes(row.protocol) ? row.protocol : row.protocol ? 'Hidden' : undefined,
    direction: row.direction && ['in', 'out', 'lo'].includes(row.direction) ? row.direction : row.direction ? 'Hidden' : undefined,
    rule: row.rule ? 'Rule hidden' : undefined, reason: row.reason ? 'Reason hidden' : undefined,
  })) : records
}

export function flowSampleTotals(records: FlowRecord[]) {
  const upload = records.filter(row => row.upload != null && Number.isFinite(row.upload))
  const download = records.filter(row => row.download != null && Number.isFinite(row.download))
  return {
    rows: records.length, blocked: records.filter(row => row.outcome === 'blocked').length,
    upload: upload.length ? upload.reduce((sum, row) => sum + row.upload!, 0) : undefined,
    download: download.length ? download.reduce((sum, row) => sum + row.download!, 0) : undefined,
    uploadRows: upload.length, downloadRows: download.length,
  }
}

export function flowHistogram(records: FlowRecord[]) {
  const bins = new Map<number, number>()
  for (const row of records) {
    const bucket = Math.floor(row.timestamp / 3600) * 3600
    if (Number.isFinite(bucket) && bucket > 0) bins.set(bucket, (bins.get(bucket) ?? 0) + 1)
  }
  return [...bins.entries()].sort(([a], [b]) => a - b).map(([timestamp, count]) => ({ timestamp, count }))
}
