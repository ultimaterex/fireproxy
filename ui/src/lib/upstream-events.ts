import type { Anon } from './anonymity'

export type UpstreamEvent = {
  id: string; timestamp?: number; kind: string; target?: string; actor?: string
  value?: number; previous?: number; success?: boolean
}
export type UpstreamEventsView = {
  source: 'system' | 'activity'; begin: number; end: number; limit: number
  events: UpstreamEvent[]; omitted?: number; coverage: 'bounded'
  response_rows?: number; response_limit_reached?: boolean; rows_omitted?: number; read_at?: string
}

// Unknown event types/targets may contain private identifiers. Avoid free-text substitutions.
export function displayedEvents(events: UpstreamEvent[], anon: Anon | null): UpstreamEvent[] {
  return anon ? events.map(event => ({
    ...event, timestamp: event.timestamp ? anon.shiftTS(event.timestamp) : undefined,
    kind: 'Upstream event', target: event.target ? 'Object hidden' : undefined,
    actor: event.actor ? 'Actor hidden' : undefined,
  })) : events
}

export function eventDate(timestamp?: number, timeZone?: string): string {
  if (!timestamp || !Number.isFinite(timestamp)) return 'Unknown time'
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium', timeZone: timeZone || 'UTC' }).format(new Date(timestamp * 1000))
  } catch {
    try { return new Date(timestamp * 1000).toISOString() } catch { return 'Unknown time' }
  }
}

export function eventOutcome(event: UpstreamEvent): string {
  if (event.success != null) return event.success ? 'Succeeded' : 'Failed'
  if (event.value != null) return event.previous == null ? String(event.value) : `${event.previous} → ${event.value}`
  return '—'
}


export const EVENT_WINDOW_RANGES = [
  { value: '1h', label: '1 hour', milliseconds: 3600000 },
  { value: '6h', label: '6 hours', milliseconds: 21600000 },
  { value: '1', label: '24 hours', milliseconds: 86400000 },
  { value: '7', label: '7 days', milliseconds: 7 * 86400000 },
  { value: '30', label: '30 days', milliseconds: 30 * 86400000 },
] as const

export function eventWindowRange(value: string) {
  return EVENT_WINDOW_RANGES.find(range => range.value === value) ?? EVENT_WINDOW_RANGES[3]
}

// Navigate bounded time windows, not a claim of exhaustive cursor pagination.
export function adjacentEventWindowEnd(end: number, duration: number, direction: 'earlier' | 'later', nowMs: number): number | null {
  if (!Number.isSafeInteger(end) || !Number.isSafeInteger(duration) || duration <= 0 || !Number.isSafeInteger(nowMs)) return null
  const next = direction === 'earlier' ? end - duration : Math.min(end + duration, nowMs)
  return next > duration && next !== end ? next : null
}
