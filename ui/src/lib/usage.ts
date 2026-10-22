import type { Anon } from './anonymity'

export type UsagePoint = { timestamp: number; upload?: number; download?: number }
export type UsageWAN = { id: string; name?: string; begin?: number; end?: number; upload?: number; download?: number; points: UsagePoint[] }
export type UsageView = { wans: UsageWAN[]; timezone?: string; captured_at: number }
export type UsageHistoryWAN = { id: string; name?: string; cycles: UsageWAN[]; omitted?: number }
export type UsageHistoryView = { wans: UsageHistoryWAN[]; timezone?: string; captured_at: number }

export function displayedUsage(view: UsageView, anon: Anon | null): UsageView {
  return anon ? { ...view, captured_at: anon.shiftTS(view.captured_at), wans: view.wans.map(wan => ({
    ...wan, id: anon.fakeEID(wan.id), name: anon.fakeISP(wan.name || wan.id),
    begin: wan.begin ? anon.shiftTS(wan.begin) : undefined, end: wan.end ? anon.shiftTS(wan.end) : undefined,
    points: wan.points.map(point => ({ ...point, timestamp: anon.shiftTS(point.timestamp) })),
  })) } : view
}

export function usageCoverage(wan: UsageWAN) {
  const complete = wan.points.length > 0 && wan.points.every(point => point.upload != null && point.download != null)
  const sum = (direction: 'upload' | 'download') => wan.points.reduce((total, point) => total + (point[direction] ?? 0), 0)
  const mismatch = (['upload', 'download'] as const).some(direction => wan[direction] != null && wan.points.length > 0 && wan.points.every(point => point[direction] != null) && Math.abs(wan[direction]! - sum(direction)) > 0.5)
  return { average: complete ? (sum('upload') + sum('download')) / wan.points.length : undefined, mismatch }
}

function iso(timestamp?: number): string {
  if (!timestamp || !Number.isFinite(timestamp)) return ''
  try { return new Date(timestamp * 1000).toISOString() } catch { return '' }
}

// Spreadsheet readers must not evaluate user-supplied WAN labels as formulas.
function cell(value: string | number | undefined): string {
  let text = value == null ? '' : String(value)
  if (/^[\s]*[=+\-@]/.test(text)) text = `'${text}`
  return `"${text.replaceAll('"', '""')}"`
}

export function usageCSV(wan: UsageWAN, timezone: string, captured: number, historical = false): string {
  const metadata = [wan.name || wan.id, iso(wan.begin), iso(wan.end), timezone, iso(captured)]
  const rows: (string | number | undefined)[][] = [
    ['record', 'wan', 'period_start_utc', 'period_end_utc', 'timezone', 'captured_utc', 'bucket_start_utc', 'upload_bytes', 'download_bytes', 'coverage'],
    ['total', ...metadata, '', wan.upload, wan.download, historical ? 'Stored historical billing cycle; end not reported; coverage unknown' : 'Reported current billing cycle'],
    ...wan.points.map(point => ['bucket', ...metadata, iso(point.timestamp), point.upload, point.download, historical ? 'Stored historical day bucket; collection coverage unknown; source may zero-fill missing counters' : 'Reported day bucket; latest may be partial; source may zero-fill missing counters']),
  ]
  return rows.map(row => row.map(cell).join(',')).join('\r\n') + '\r\n'
}
