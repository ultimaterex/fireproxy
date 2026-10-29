import { useHostPolicySafety } from '@/lib/host-policy-safety'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { ArrowLeft, MonitorSmartphone, Tag as TagIcon, User } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { preferredName } from '@/lib/format'
import type { Device, Tag } from '@/lib/types'
import { cn } from '@/lib/utils'

type TagKind = 'group' | 'user' | 'device'

type GroupRow = Tag & {
  count: number
  kind?: TagKind
  type?: string
}

type TypeFilter = 'all' | TagKind

const TYPE_FILTERS: { id: TypeFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'group', label: 'Group' },
  { id: 'user', label: 'User' },
  { id: 'device', label: 'Device' },
]

function tagKind(g: GroupRow): TagKind {
  if (g.kind === 'user' || g.kind === 'device' || g.kind === 'group') return g.kind
  const typ = g.type || 'group'
  if (typ === 'user' || typ === 'device') return typ
  return 'group'
}

/** Namespace used for membership / nav — not display kind (affiliated groups stay type group). */
function tagTypeOf(g: GroupRow): TagKind {
  const typ = g.type || 'group'
  if (typ === 'user' || typ === 'device') return typ
  return 'group'
}

function membersOf(devices: Device[], id: string, typ: TagKind): Device[] {
  return devices.filter((d) => {
    if (typ === 'device') return (d.device_tag_ids ?? []).includes(id)
    if (typ === 'user') return (d.user_tag_ids ?? []).includes(id)
    return (d.tag_ids ?? []).includes(id)
  })
}

function KindIcon({ kind, className }: { kind: TagKind; className?: string }) {
  if (kind === 'user') return <User className={className} />
  if (kind === 'device') return <MonitorSmartphone className={className} />
  return <TagIcon className={className} />
}

export function GroupsTab({
  groups,
  devices,
  canEditGroupMembers = false,
  canCreateTag = false,
  canRenameTag = false,
  canDeleteTag = false,
  onSetHostTags,
  onReloadHostPolicy,
  onViewInDevices,
}: {
  groups: GroupRow[]
  devices: Device[]
  canEditGroupMembers?: boolean
  canCreateTag?: boolean
  canRenameTag?: boolean
  canDeleteTag?: boolean
  onSetHostTags?: (mac: string, groupId: string, member: boolean) => Promise<void>
  onReloadHostPolicy?: (mac: string) => Promise<void>
  onViewInDevices: (id: string, tagType: TagKind) => void
}) {
  const [typeFilter, setTypeFilter] = useNavigationViewState<TypeFilter>('groups.typeFilter', 'all')
  const [selectedKey, setSelectedKey] = useNavigationViewState<string | null>('groups.selectedKey', null)
  const [policyLocks, setPolicyLocks] = useHostPolicySafety()
  const [busyMac, setBusyMac] = useState<string | null>(null)
  const [addKey, setAddKey] = useState(0)
  const focusPolicy = useRef<{ mac: string; recover: boolean } | null>(null)
  const groupFocus = useRef<{ kind: 'open' | 'back'; key: string } | null>(null)
  const [mutationError, setMutationError] = useState<string | null>(null)

  const filtered = useMemo(() => {
    if (typeFilter === 'all') return groups
    return groups.filter((g) => tagKind(g) === typeFilter)
  }, [groups, typeFilter])

  const selected = useMemo(
    () =>
      selectedKey
        ? filtered.find((g) => `${tagTypeOf(g)}:${g.id}` === selectedKey)
        : undefined,
    [selectedKey, filtered],
  )

  const selectedType = selected ? tagTypeOf(selected) : null
  useEffect(() => {
    const pending = groupFocus.current
    if (!pending) return
    groupFocus.current = null
    // The desktop list remains visible; only the narrow layout replaces it.
    if (window.matchMedia('(min-width: 1024px)').matches) return
    if (document.activeElement !== document.body && document.activeElement !== document.documentElement) return
    const selector = pending.kind === 'open' ? '[data-group-detail-heading]' : '[data-group-key]'
    const target = Array.from(document.querySelectorAll<HTMLElement>(selector)).find(element =>
      element.getClientRects().length > 0 && (pending.kind === 'open' || element.dataset.groupKey === pending.key),
    )
    target?.focus()
  }, [selectedKey])

  const openGroup = (key: string) => { groupFocus.current = { kind: 'open', key }; setSelectedKey(key) }
  const closeGroup = () => {
    if (selectedKey) groupFocus.current = { kind: 'back', key: selectedKey }
    setSelectedKey(null)
  }
  const writable =
    !!selected && selectedType === 'group' && canEditGroupMembers && !!onSetHostTags

  const members = useMemo(() => {
    if (!selected || !selectedType) return []
    return membersOf(devices, selected.id, selectedType)
  }, [devices, selected, selectedType])

  const candidates = useMemo(() => {
    if (!writable || !selected) return []
    const inGroup = new Set(members.map((d) => d.mac.toUpperCase()))
    return devices
      .filter((d) => !inGroup.has(d.mac.toUpperCase()))
      .slice()
      .sort((a, b) => preferredName(a).localeCompare(preferredName(b)))
  }, [writable, selected, members, devices])

  useEffect(() => {
    const pending = focusPolicy.current
    if (!pending || busyMac) return
    const visible = (selector: string) => Array.from(document.querySelectorAll<HTMLElement>(selector)).find((element) => element.getClientRects().length > 0 && (!element.dataset.policyMac || element.dataset.policyMac === pending.mac) && !element.matches(':disabled'))
    const target = pending.recover ? visible('[data-policy-recover]')
      : visible('[data-policy-remove]') ?? visible('[data-policy-add]') ?? visible('[data-group-detail-heading]')
    if (target) { target.focus(); focusPolicy.current = null }
  }, [busyMac, policyLocks, members])

  async function setMembership(device: Device, member: boolean) {
    if (!onSetHostTags || !selected || busyMac || policyLocks[device.mac]) return
    setBusyMac(device.mac)
    setMutationError(null)
    try {
      await onSetHostTags(device.mac, selected.id, member)
    } catch (err) {
      focusPolicy.current = { mac: device.mac, recover: true }
      setPolicyLocks((prev) => ({ ...prev, [device.mac]: true }))
      setMutationError(err instanceof Error ? err.message : 'Group update failed')
    } finally {
      setBusyMac(null)
    }
  }

  async function assign(mac: string) {
    if (!selected || !writable) return
    const device = devices.find((d) => d.mac.toUpperCase() === mac.toUpperCase())
    if (!device) return
    await setMembership(device, true)
    setAddKey((k) => k + 1)
  }

  async function unassign(device: Device) {
    if (!selected || !writable) return
    await setMembership(device, false)
  }

  async function reloadMembership(mac: string) {
    if (!onReloadHostPolicy || busyMac) return
    setBusyMac(mac)
    try {
      await onReloadHostPolicy(mac)
      focusPolicy.current = { mac, recover: false }
      setPolicyLocks((prev) => ({ ...prev, [mac]: false }))
      setMutationError(null)
    } catch { focusPolicy.current = { mac, recover: true }; setMutationError('Policy could not be reloaded. Further edits remain locked.') }
    finally { setBusyMac(null) }
  }

  const list = (
    <Card data-group-list="" className="min-w-0 gap-0 py-0 lg:h-full lg:min-h-0 lg:overflow-hidden">
      <CardHeader className="sticky top-0 z-10 border-b bg-card px-4 py-3 sm:px-6">
        <div className="flex flex-wrap items-center gap-2">
          <CardTitle className="text-sm">Groups</CardTitle>
          <span className="font-mono text-xs tabular-nums text-muted-foreground">{filtered.length}</span>
          <Button type="button" size="xs" variant="outline" disabled={!canCreateTag}>
            New
          </Button>
          <div className="ml-auto flex flex-wrap gap-1">
            {TYPE_FILTERS.map((f) => (
              <Button
                key={f.id}
                type="button"
                size="xs"
                variant={typeFilter === f.id ? 'default' : 'outline'}
                onClick={() => {
                  setTypeFilter(f.id)
                  if (selected && f.id !== 'all' && tagKind(selected) !== f.id) setSelectedKey(null)
                }}
              >
                {f.label}
              </Button>
            ))}
          </div>
        </div>
      </CardHeader>
      <CardContent className="px-0 lg:min-h-0 lg:flex-1 lg:overflow-auto lg:overscroll-contain">
        {filtered.length === 0 ? (
          <p className="px-4 py-8 text-sm text-muted-foreground">{typeFilter === 'all' ? 'No groups' : <>No matching groups. <button type="button" className="underline underline-offset-4" onClick={() => setTypeFilter('all')}>Show all</button></>}</p>
        ) : (
          <Table className="table-fixed">
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead className="w-16">Type</TableHead>
                <TableHead className="w-16 text-right">Devices</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((g) => {
                const kind = tagKind(g)
                const key = `${tagTypeOf(g)}:${g.id}`
                const active = selectedKey === key
                return (
                  <TableRow
                    key={key}
                    className={cn('cursor-pointer', active && 'bg-accent/50')}
                    onClick={() => openGroup(key)}
                  >
                    <TableCell className="whitespace-normal">
                      <button type="button" data-group-key={key} className="flex min-h-11 w-full min-w-0 items-center gap-1.5 text-left focus-visible:outline-2 focus-visible:outline-ring" aria-pressed={active} onClick={(event) => { event.stopPropagation(); openGroup(key) }}>
                        <KindIcon kind={kind} className="size-3.5 shrink-0 text-muted-foreground" />
                        <span className="[overflow-wrap:anywhere]">{g.name}</span>
                      </button>
                    </TableCell>
                    <TableCell className="capitalize text-muted-foreground">{kind}</TableCell>
                    <TableCell className="text-right font-mono tabular-nums">{g.count}</TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )

  const detail = selected ? (
    <Card key={selectedKey} data-group-detail="" className="min-w-0 gap-0 py-0 lg:h-full lg:min-h-0 lg:overflow-hidden">
      <CardHeader className="border-b px-4 py-3 sm:px-6">
        <div className="flex flex-wrap items-start gap-2">
          <Button
            type="button"
            size="xs"
            variant="ghost"
            className="lg:hidden"
            onClick={closeGroup}
          >
            <ArrowLeft className="size-4" />
            Back
          </Button>
          <div className="min-w-0 flex-1 basis-40">
            <CardTitle data-group-detail-heading="" tabIndex={-1} className="flex min-w-0 items-center gap-1.5 text-base">
              <KindIcon kind={tagKind(selected)} className="size-4 shrink-0 text-muted-foreground" />
              <span className="[overflow-wrap:anywhere]">{selected.name}</span>
            </CardTitle>
            <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
              <span className="capitalize">{tagKind(selected)}</span>
              <span className="font-mono [overflow-wrap:anywhere]">{selected.id}</span>
            </div>
          </div>
          <div className="flex max-w-full shrink-0 flex-wrap items-center gap-1">
            <Button type="button" size="sm" variant="outline" disabled={!canRenameTag}>
              Rename
            </Button>
            <Button type="button" size="sm" variant="outline" disabled={!canDeleteTag}>
              Delete
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => onViewInDevices(selected.id, tagTypeOf(selected))}
            >
              View in Devices
            </Button>
          </div>
        </div>
      </CardHeader>
      <CardContent className="px-0 lg:min-h-0 lg:flex-1 lg:overflow-auto lg:overscroll-contain">
        {writable ? Object.entries(policyLocks).filter(([, locked]) => locked).map(([mac]) => <div key={mac} className="flex flex-wrap items-center justify-between gap-2 border-b px-6 py-3">
          <p role="status" className="min-w-0 text-sm [overflow-wrap:anywhere]">{devices.find((d) => d.mac === mac)?.name || 'Device'}: policy requires a fresh read before editing.</p>
          <Button data-policy-recover="" data-policy-mac={mac} aria-label={`Reload policy for ${preferredName(devices.find((d) => d.mac === mac) ?? { mac, name: "Device" })} (${mac})`} size="sm" variant="secondary" disabled={!!busyMac || !onReloadHostPolicy} onClick={() => void reloadMembership(mac)}>Reload policy</Button>
        </div>) : null}
        {mutationError ? <p role="alert" className="px-6 py-3 text-sm text-destructive">{mutationError}</p> : null}
        {writable ? (
          <div className="flex items-center gap-2 border-b px-6 py-3">
            <Select
              key={addKey}
              disabled={!!busyMac || candidates.length === 0}
              onValueChange={(mac) => void assign(mac)}
            >
              <SelectTrigger data-policy-add="" aria-label="Add device to group" size="sm" className="w-full max-w-xs">
                <SelectValue placeholder="Add device" />
              </SelectTrigger>
              <SelectContent position="popper">
                {candidates.map((d) => (
                  <SelectItem key={d.mac} value={d.mac} disabled={!!policyLocks[d.mac]}>
                    {preferredName(d)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        ) : null}
        {members.length === 0 ? (
          <p className="px-6 py-8 text-sm text-muted-foreground">No devices</p>
        ) : (
          <Table className="table-fixed">
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>MAC</TableHead>
                {writable ? <TableHead className="w-[1%] text-right" /> : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {members.map((d) => (
                <TableRow key={d.mac}>
                  <TableCell className="whitespace-normal [overflow-wrap:anywhere]">{preferredName(d)}</TableCell>
                  <TableCell className="whitespace-normal font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]">{d.mac}</TableCell>
                  {writable ? (
                    <TableCell className="text-right">
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        data-policy-remove=""
                        data-policy-mac={d.mac}
                        aria-label={`Remove ${preferredName(d)} from group`}
                        disabled={!!busyMac || !!policyLocks[d.mac]}
                        onClick={() => void unassign(d)}
                      >
                        Remove
                      </Button>
                    </TableCell>
                  ) : null}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  ) : (
    <Card className="hidden min-w-0 gap-0 py-0 lg:block">
      <CardContent className="px-6 py-8">
        <p className="text-sm text-muted-foreground">Select a group</p>
      </CardContent>
    </Card>
  )

  return (
    <>
      {/* Wide: list | detail */}
      <div className="hidden gap-4 lg:grid lg:h-[calc(100dvh-8rem)] lg:min-h-80 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
        {list}
        {detail}
      </div>
      {/* Narrow: list or detail */}
      <div className="lg:hidden">{selected ? detail : list}</div>
    </>
  )
}
