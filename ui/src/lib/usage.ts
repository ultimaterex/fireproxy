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

const usageObject = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const usageStamp = (v: unknown) => Number.isSafeInteger(v) && (v as number) > 0 && (v as number) < 253402300800
const optionalUsageBytes = (v: Record<string, unknown>) => ['upload', 'download'].every(key => v[key] === undefined || typeof v[key] === 'number' && Number.isFinite(v[key]))
function validUsageWAN(value: unknown): value is UsageWAN {
  if (!usageObject(value) || typeof value.id !== 'string' || !value.id || value.name !== undefined && typeof value.name !== 'string' || !Array.isArray(value.points) || value.points.length > 128 || !optionalUsageBytes(value)) return false
  if (!['begin', 'end'].every(key => value[key] === undefined || usageStamp(value[key]))) return false
  if (value.begin !== undefined && value.end !== undefined && (value.end as number) <= (value.begin as number)) return false
  let previous = 0
  return value.points.every(point => {
    if (!usageObject(point) || !usageStamp(point.timestamp) || (point.timestamp as number) <= previous || !optionalUsageBytes(point)) return false
    previous = point.timestamp as number; return true
  })
}
function validUsageHeader(value: unknown): value is Record<string, unknown> & { wans: unknown[] } {
  return usageObject(value) && usageStamp(value.captured_at) && (value.timezone === undefined || typeof value.timezone === 'string') && Array.isArray(value.wans) && value.wans.length <= 64
}
export function isUsageView(value: unknown): value is UsageView {
  if (!validUsageHeader(value)) return false
  const ids = new Set<string>()
  return value.wans.every(wan => { if (!validUsageWAN(wan) || ids.has(wan.id)) return false; ids.add(wan.id); return true })
}
export function isUsageHistoryView(value: unknown): value is UsageHistoryView {
  if (!validUsageHeader(value)) return false
  const ids = new Set<string>()
  return value.wans.every(wan => {
    if (!usageObject(wan) || typeof wan.id !== 'string' || !wan.id || ids.has(wan.id) || wan.name !== undefined && typeof wan.name !== 'string' || !Array.isArray(wan.cycles) || wan.cycles.length > 12 || wan.omitted !== undefined && (!Number.isSafeInteger(wan.omitted) || (wan.omitted as number) < 0)) return false
    ids.add(wan.id); const starts = new Set<number>()
    return wan.cycles.every(cycle => {
      if (!validUsageWAN(cycle) || cycle.id !== wan.id || cycle.begin === undefined || cycle.end !== undefined || starts.has(cycle.begin)) return false
      starts.add(cycle.begin); return true
    })
  })
}
