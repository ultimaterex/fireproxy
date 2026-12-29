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
  // The generic anonymizers preserve unrecognized input; source fields can
  // contain arbitrary strings, so never display an unchanged identifier here.
  const mask = (value: string | undefined, rewrite: (value: string) => string) => {
    if (!value) return undefined
    const result = rewrite(value)
    return result.trim().toLowerCase() === value.trim().toLowerCase() ? 'Hidden' : result
  }
  return anon ? records.map(row => ({
    ...row, timestamp: anon.shiftTS(row.timestamp), device: mask(row.device, anon.fakeMAC),
    device_ip: mask(row.device_ip, anon.fakeIP),
    peer: mask(row.peer, anon.fakeIP), peer_name: row.peer_name ? 'Peer hidden' : undefined,
    peer_device: mask(row.peer_device, anon.fakeMAC),
    protocol: row.protocol && ['tcp', 'udp', 'icmp', 'icmp6'].includes(row.protocol) ? row.protocol : row.protocol ? 'Hidden' : undefined,
    direction: row.direction && ['in', 'out', 'lo'].includes(row.direction) ? row.direction : row.direction ? 'Hidden' : undefined,
    rule: row.rule ? 'Rule hidden' : undefined, reason: row.reason ? 'Reason hidden' : undefined,
  })) : records
}

export function flowSampleTotals(records: FlowRecord[]) {
  const upload = records.filter(row => row.upload != null && Number.isFinite(row.upload) && row.upload >= 0)
  const download = records.filter(row => row.download != null && Number.isFinite(row.download) && row.download >= 0)
  const uploadSum = upload.reduce((sum, row) => sum + row.upload!, 0)
  const downloadSum = download.reduce((sum, row) => sum + row.download!, 0)
  const uploadOverflow = !Number.isFinite(uploadSum) || uploadSum > Number.MAX_SAFE_INTEGER
  const downloadOverflow = !Number.isFinite(downloadSum) || downloadSum > Number.MAX_SAFE_INTEGER
  return {
    rows: records.length, blocked: records.filter(row => row.outcome === 'blocked').length,
    upload: upload.length && !uploadOverflow ? uploadSum : undefined,
    download: download.length && !downloadOverflow ? downloadSum : undefined,
    uploadRows: upload.length, downloadRows: download.length,
    ...(uploadOverflow ? { uploadOverflow: true } : {}), ...(downloadOverflow ? { downloadOverflow: true } : {}),
  }
}

export type FlowBucket = { timestamp: number; count: number; upload?: number; download?: number; upload_rows?: number; download_rows?: number; upload_overflow?: boolean; download_overflow?: boolean }
export function flowHistogram(records: FlowRecord[]): FlowBucket[] {
  const bins = new Map<number, FlowRecord[]>()
  for (const row of records) {
    const bucket = Math.floor(row.timestamp / 3600) * 3600
    if (Number.isFinite(bucket) && bucket > 0) {
      const rows = bins.get(bucket) ?? []
      rows.push(row); bins.set(bucket, rows)
    }
  }
  return [...bins.entries()].sort(([a], [b]) => a - b).map(([timestamp, rows]) => {
    const totals = flowSampleTotals(rows)
    return { timestamp, count: rows.length, upload: totals.upload, download: totals.download, upload_rows: totals.uploadRows, download_rows: totals.downloadRows,
      upload_overflow: totals.uploadOverflow || undefined, download_overflow: totals.downloadOverflow || undefined }
  })
}

// Response identity must match the requested source/window before it can replace
// a previous observation. Malformed success is a failed read, never an empty feed.
export function isFlowView(value: unknown, query: Pick<FlowSelection, 'scope' | 'outcome' | 'device' | 'begin' | 'end'>): value is FlowView {
  if (!value || typeof value !== 'object') return false
  const v = value as FlowView
  if (v.scope !== query.scope || v.outcome !== query.outcome || (v.device ?? '') !== query.device || v.begin !== query.begin || v.end !== query.end || v.coverage !== 'returned-records') return false
  if (!Number.isSafeInteger(v.limit) || v.limit <= 0 || v.limit > 500 || !Array.isArray(v.records) || v.records.length > v.limit) return false
  if (v.omitted !== undefined && (!Number.isSafeInteger(v.omitted) || v.omitted < 0)) return false
  const ids = new Set<string>()
  return v.records.every((row) => {
    if (!row || typeof row !== 'object' || typeof row.id !== 'string' || !/^[a-f0-9]{64}$/.test(row.id) || ids.has(row.id)) return false
    ids.add(row.id)
    if (typeof row.timestamp !== 'number' || !Number.isFinite(row.timestamp) || row.timestamp * 1000 < v.begin || row.timestamp * 1000 > v.end || !['observed', 'blocked', 'unknown'].includes(row.outcome)) return false
    if (query.outcome !== 'all' && row.outcome !== query.outcome || query.device && row.device !== query.device) return false
    if (!['device', 'device_ip', 'peer', 'peer_name', 'peer_device', 'protocol', 'direction', 'rule', 'reason'].every((key) => row[key as keyof FlowRecord] === undefined || typeof row[key as keyof FlowRecord] === 'string')) return false
    if (!['upload', 'download', 'count', 'duration', 'device_port', 'peer_port'].every((key) => {
      const n = row[key as keyof FlowRecord]
      return n === undefined || typeof n === 'number' && Number.isFinite(n) && n >= 0 && n <= Number.MAX_SAFE_INTEGER
    })) return false
    return ['device_port', 'peer_port'].every((key) => { const n = row[key as 'device_port' | 'peer_port']; return n === undefined || Number.isInteger(n) && n <= 65535 })
  })
}
