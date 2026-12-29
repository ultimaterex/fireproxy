import { alarmZone } from '@/lib/alarm-summary'
import { eventDate } from '@/lib/upstream-events'

export function SnapshotTime({ at, timeZone, anonymous }: { at: string; timeZone?: string; anonymous: boolean }) {
  if (anonymous) return <p className="text-xs text-muted-foreground">Snapshot time hidden</p>
  const seconds = Date.parse(at) / 1000
  if (!Number.isFinite(seconds)) return <p className="text-xs text-muted-foreground">Snapshot time unavailable</p>
  const zone = alarmZone(timeZone)
  return <p className="text-xs text-muted-foreground">Snapshot <time dateTime={at}>{eventDate(seconds, zone)}</time> · {zone}</p>
}
