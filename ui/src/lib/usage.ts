import type { Anon } from './anonymity'
import { alarmZone } from './alarm-summary'

export type UsagePoint = { timestamp: number; upload?: number; download?: number }
export type UsageWAN = { id: string; name?: string; begin?: number; end?: number; upload?: number; download?: number; points: UsagePoint[] }
export type UsageView = { wans: UsageWAN[]; timezone?: string; captured_at: number }
export type UsageHistoryWAN = { id: string; name?: string; cycles: UsageWAN[]; omitted?: number }
export type UsageHistoryView = { wans: UsageHistoryWAN[]; timezone?: string; captured_at: number }

export function usageBytes(value?: number): number | undefined {
  return value != null && Number.isFinite(value) && value >= 0 && value <= Number.MAX_SAFE_INTEGER ? value : undefined
}
export function usageSum(values: (number | undefined)[]): number | undefined {
  let total = 0
  for (const value of values) {
    const known = usageBytes(value)
    if (known == null || total > Number.MAX_SAFE_INTEGER - known) return undefined
    total += known
  }
  return total
}
export function normalizedUsageWAN(wan: UsageWAN): UsageWAN {
  return { ...wan, upload: usageBytes(wan.upload), download: usageBytes(wan.download), points: wan.points.map(point => ({ ...point, upload: usageBytes(point.upload), download: usageBytes(point.download) })) }
}

export function displayedUsage(view: UsageView, anon: Anon | null): UsageView {
  const normalized = { ...view, wans: view.wans.map(normalizedUsageWAN) }
  return anon ? { ...normalized, captured_at: anon.shiftTS(view.captured_at), wans: normalized.wans.map(wan => ({
    ...wan, id: anon.fakeEID(wan.id), name: anon.fakeISP(wan.name || wan.id),
    begin: wan.begin ? anon.shiftTS(wan.begin) : undefined, end: wan.end ? anon.shiftTS(wan.end) : undefined,
    points: wan.points.map(point => ({ ...point, timestamp: anon.shiftTS(point.timestamp) })),
  })) } : normalized
}

export function usageCoverage(wan: UsageWAN) {
  const complete = wan.points.length > 0 && wan.points.every(point => usageBytes(point.upload) != null && usageBytes(point.download) != null)
  const sums = { upload: usageSum(wan.points.map(point => point.upload)), download: usageSum(wan.points.map(point => point.download)) }
  const combined = usageSum([sums.upload, sums.download])
  const mismatch = (['upload', 'download'] as const).some(direction => usageBytes(wan[direction]) != null && wan.points.length > 0 && sums[direction] != null && Math.abs(wan[direction]! - sums[direction]!) > 0.5)
  const unsafe = [wan.upload, wan.download, ...wan.points.flatMap(point => [point.upload, point.download])].some(value => value != null && usageBytes(value) == null)
    || complete && combined == null || wan.upload != null && wan.download != null && usageSum([wan.upload, wan.download]) == null
  return { average: complete && combined != null ? combined / wan.points.length : undefined, mismatch, ...(unsafe ? { precisionUnavailable: true } : {}) }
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

export function usageCSV(input: UsageWAN, timezone: string, captured: number, historical = false): string {
  const wan = normalizedUsageWAN(input)
  const metadata = [wan.name || wan.id, iso(wan.begin), iso(wan.end), alarmZone(timezone), iso(captured)]
  const rows: (string | number | undefined)[][] = [
    ['record', 'wan', 'period_start_utc', 'period_end_utc', 'timezone', 'captured_utc', 'bucket_start_utc', 'upload_bytes', 'download_bytes', 'coverage'],
    ['total', ...metadata, '', wan.upload, wan.download, historical ? 'Stored historical billing cycle; end not reported; coverage unknown' : 'Reported current billing cycle'],
    ...wan.points.map(point => ['bucket', ...metadata, iso(point.timestamp), point.upload, point.download, historical ? 'Stored historical day bucket; collection coverage unknown; source may zero-fill missing counters' : 'Reported day bucket; latest may be partial; source may zero-fill missing counters']),
  ]
  return rows.map(row => row.map(cell).join(',')).join('\r\n') + '\r\n'
}

// Calendar ordinals keep adjacent local dates one slot apart across 23/25-hour
// days. Missing dates occupy blank space, never synthetic zero-valued buckets.
export function usageDayLayout(points: UsagePoint[], timezone: string): { slots: number; offsets: number[]; missing: number } | null {
  if (!points.length) return null
  const formatter = new Intl.DateTimeFormat('en-US', { timeZone: alarmZone(timezone), year: 'numeric', month: '2-digit', day: '2-digit' })
  const days: number[] = []
  for (const point of points) {
    if (!Number.isFinite(point.timestamp) || point.timestamp <= 0 || !Number.isFinite(new Date(point.timestamp * 1000).getTime())) return null
    const parts = formatter.formatToParts(new Date(point.timestamp * 1000))
    const get = (kind: string) => Number(parts.find(part => part.type === kind)?.value)
    days.push(Date.UTC(get('year'), get('month') - 1, get('day')) / 86400000)
  }
  if (new Set(days).size !== days.length || days.some(day => !Number.isSafeInteger(day))) return null
  const first = Math.min(...days), slots = Math.max(...days) - first + 1
  return { slots, offsets: days.map(day => day - first), missing: slots - days.length }
}
