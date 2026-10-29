import { DeviceIcon } from '@/components/DeviceIcon'
import { Flag } from '@/components/Flag'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { fmtBytes } from '@/lib/format'
import { useRecordHeadingFocus, useRecordReturnFocus } from '@/lib/record-navigation-focus'
import type { RankedFlow } from '@/lib/types'

export function RegionDetail({
  region,
  onSelectDevice,
}: {
  region: RankedFlow
  onSelectDevice?: (mac: string, label: string) => void
}) {
  const { container, remember } = useRecordReturnFocus<HTMLDivElement>('region.deviceReturnFocus', true, true)
  const heading = useRecordHeadingFocus(region.country || region.id || region.name)
  const devices = region.devices ?? []
  const targets = region.targets ?? []
  return (
    <div ref={container} className="min-w-0 space-y-3">
      <Card className="gap-2 py-4">
        <CardHeader className="px-5">
          <CardTitle ref={heading} tabIndex={-1} className="flex items-center gap-2 text-sm">
            <Flag cc={region.country || region.id} />
            {region.name}
          </CardTitle>
          <CardDescription>Last 24 hours</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-8 px-5">
          <div>
            <p className="font-mono text-2xl tabular-nums">{fmtBytes(region.upload)}</p>
            <p className="text-[11px] text-muted-foreground">Upload</p>
          </div>
          <div>
            <p className="font-mono text-2xl tabular-nums">{fmtBytes(region.download)}</p>
            <p className="text-[11px] text-muted-foreground">Download</p>
          </div>
        </CardContent>
      </Card>

      <div className="grid gap-3 lg:grid-cols-2">
        <Card className="min-w-0 gap-0 py-0">
          <CardHeader className="border-b py-3">
            <CardTitle className="text-sm">Devices</CardTitle>
          </CardHeader>
          <CardContent className="px-0">
            {!devices.length ? (
              <p className="px-6 py-6 text-sm text-muted-foreground">No devices in sample</p>
            ) : (
              <Table className="table-fixed">
                <TableHeader>
                  <TableRow>
                    <TableHead>Device</TableHead>
                    <TableHead className="w-16 text-right text-[10px] sm:w-24 sm:text-sm">Upload</TableHead>
                    <TableHead className="w-16 text-right text-[10px] sm:w-24 sm:text-sm">Download</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {devices.map((d) => {
                    const clickable = !!d.id && !!onSelectDevice
                    return (
                      <TableRow
                        key={d.id || d.name}
                        className={clickable ? 'cursor-pointer hover:bg-accent/40' : undefined}
                        onClick={
                          clickable
                            ? () => { remember(d.id!.toUpperCase()); onSelectDevice?.(d.id!.toUpperCase(), d.name) }
                            : undefined
                        }
                      >
                        <TableCell className="whitespace-normal font-medium [overflow-wrap:anywhere]">
                          <span className="inline-flex min-w-0 items-center gap-2">
                            <DeviceIcon type={d.type} className="size-4 shrink-0" />
                            {clickable ? <button type="button" data-record-focus={d.id!.toUpperCase()} className="min-w-0 text-left [overflow-wrap:anywhere] hover:underline focus-visible:outline-2 focus-visible:outline-ring" onClick={(event) => { event.stopPropagation(); remember(d.id!.toUpperCase()); onSelectDevice?.(d.id!.toUpperCase(), d.name) }}>{d.name}</button> : d.name}
                          </span>
                        </TableCell>
                        <TableCell className="text-right font-mono text-[10px] tabular-nums sm:text-sm">
                          {fmtBytes(d.upload)}
                        </TableCell>
                        <TableCell className="text-right font-mono text-[10px] tabular-nums sm:text-sm">
                          {fmtBytes(d.download)}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <Card className="min-w-0 gap-0 py-0">
          <CardHeader className="border-b py-3">
            <CardTitle className="text-sm">Targets</CardTitle>
          </CardHeader>
          <CardContent className="px-0">
            {!targets.length ? (
              <p className="px-6 py-6 text-sm text-muted-foreground">No targets in sample</p>
            ) : (
              <Table className="table-fixed">
                <TableHeader>
                  <TableRow>
                    <TableHead>Destination</TableHead>
                    <TableHead className="w-16 text-right text-[10px] sm:w-24 sm:text-sm">Upload</TableHead>
                    <TableHead className="w-16 text-right text-[10px] sm:w-24 sm:text-sm">Download</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {targets.map((t) => (
                    <TableRow key={t.id || t.name}>
                      <TableCell className="whitespace-normal font-mono [overflow-wrap:anywhere]">
                        <span className="inline-flex min-w-0 items-center gap-2">
                          <Flag cc={t.country || region.country || region.id} />
                          {t.name}
                        </span>
                      </TableCell>
                      <TableCell className="text-right font-mono text-[10px] tabular-nums sm:text-sm">
                        {fmtBytes(t.upload)}
                      </TableCell>
                      <TableCell className="text-right font-mono text-[10px] tabular-nums sm:text-sm">
                        {fmtBytes(t.download)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
