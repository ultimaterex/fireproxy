import { useEffect, useState } from 'react'
import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { ContentSkeleton } from '@/components/Skeleton'
import { api } from '@/lib/api'
import type { Anon } from '@/lib/anonymity'
import { devicePolicyInputs, isPolicyInputsView, policyInputMAC, policyInputServices, type DevicePolicyMembership } from '@/lib/device-policy-inputs'
import { protectionOverrideLabel, protectionServiceLabel, type ProtectionScopesView, type ProtectionScopeSelection, type ProtectionService } from '@/lib/protection-scopes'
import { eventDate } from '@/lib/upstream-events'
import { alarmZone } from '@/lib/alarm-summary'
import { ACLMatchQuery } from '@/components/ACLMatchQuery'

type Props = { device: DevicePolicyMembership; anon: Anon | null; timeZone?: string; catalogStale?: boolean; onOpenScope?: (selection: ProtectionScopeSelection) => void }
type Resource = { view?: ProtectionScopesView; readAt?: number; loading: boolean; failed?: boolean; unsupported?: boolean }
const initial: Record<ProtectionService, Resource> = { adblock: { loading: true }, safe_search: { loading: true } }

export function DevicePolicyInputs(props: Props) {
  if (props.anon) return <p className="text-xs text-muted-foreground">Policy input identities are hidden in anonymity mode.</p>
  if (!policyInputMAC(props.device.mac)) return <p className="text-xs text-muted-foreground">Policy inputs require a reported device identity.</p>
  return <PolicyInputsLoader key={props.device.mac.toUpperCase()} {...props} />
}

function PolicyInputsLoader({ device, timeZone, catalogStale = false, onOpenScope }: Props) {
  const [resources, setResources] = useState(initial)
  const [revision, setRevision] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    void Promise.allSettled(policyInputServices.map(async service => {
      try {
        const response = await api(`/v1/fw-app/protection/scopes?service=${service}`, { signal: controller.signal })
        if (response.status === 404) {
          if (!controller.signal.aborted) setResources(current => ({ ...current, [service]: { loading: false, unsupported: true } }))
          return
        }
        if (!response.ok) throw new Error('unavailable')
        const view = await response.json() as unknown
        if (!isPolicyInputsView(view, service)) throw new Error('unavailable')
        if (!controller.signal.aborted) setResources(current => ({ ...current, [service]: { view, readAt: Date.now() / 1000, loading: false } }))
      } catch {
        if (!controller.signal.aborted) setResources(current => ({ ...current, [service]: { ...current[service], loading: false, failed: true } }))
      }
    }))
    return () => controller.abort()
  }, [revision])
  const busy = policyInputServices.some(service => resources[service].loading)
  const reload = () => {
    setResources(current => ({ adblock: { ...current.adblock, loading: true, failed: false, unsupported: false }, safe_search: { ...current.safe_search, loading: true, failed: false, unsupported: false } }))
    setRevision(value => value + 1)
  }
  return <Card className="min-w-0 gap-0 py-0"><CardContent className="space-y-3 px-4 py-3">
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="text-sm font-medium">Reported policy inputs</h2><Button size="sm" variant="ghost" disabled={busy} onClick={reload}>Reload policy inputs</Button></div>
    <p className="text-xs text-muted-foreground">Stored settings joined to this device’s reported memberships. These candidate inputs do not establish matching precedence or effective enforcement.{catalogStale ? ' Device membership uses the previous catalog response.' : ''}</p>
    {policyInputServices.map(service => {
      const resource = resources[service]
      return <section key={service} className="space-y-2 border-t pt-3" aria-label={`${protectionServiceLabel(service)} policy inputs`}>
        <h3 className="text-sm font-medium">{protectionServiceLabel(service)}</h3>
        {resource.failed ? <p role="status" className="text-xs text-destructive">Policy inputs could not be refreshed{resource.view ? '; showing the previous response.' : '.'}</p> : null}
        {resource.loading && !resource.view ? <ContentSkeleton label={`Loading ${protectionServiceLabel(service)} policy inputs`} rows={2} /> : resource.unsupported ? <p className="text-xs text-muted-foreground">Policy input reads are unavailable on this server.</p> : resource.view ? <DevicePolicyInputRows device={device} view={resource.view} readAt={resource.readAt} timeZone={timeZone} onOpenScope={onOpenScope} /> : !resource.failed ? <p className="text-xs text-muted-foreground">Policy inputs are unavailable.</p> : null}
      </section>
    })}
    <details className="text-xs text-muted-foreground"><summary className="min-h-6 cursor-pointer">Membership and enforcement limits</summary><p className="pt-2">Membership comes from the device catalog and may have a different capture time from these policy reads. Missing scopes, omitted inventories, SSID membership and nested-group matching can affect other inputs. Runtime flags and stored overrides do not verify DNS/TLS enforcement, current routing or DAP target outcomes.</p></details>
    <ACLMatchQuery mac={device.mac} timeZone={timeZone} />
  </CardContent></Card>
}

export function DevicePolicyInputRows({ device, view, readAt, timeZone, onOpenScope }: { device: DevicePolicyMembership; view: ProtectionScopesView; readAt?: number; timeZone?: string; onOpenScope?: (selection: ProtectionScopeSelection) => void }) {
  const inputs = devicePolicyInputs(device, view)
  return <div className="space-y-2">
    <p className="text-xs text-muted-foreground">Reported global service: {view.runtime_enabled == null ? 'Unknown' : view.runtime_enabled ? 'On' : 'Off'} · effective enforcement unknown{readAt ? ` · read ${eventDate(readAt, alarmZone(timeZone))}` : ''}</p>
    <ul className="divide-y">{inputs.rows.map(row => <li key={row.key} className="space-y-1 py-2 text-sm"><div className="flex flex-wrap items-start justify-between gap-2"><div className="min-w-0 flex-1"><p className="[overflow-wrap:anywhere]">{row.relation} · {row.label}</p><p className="text-xs text-muted-foreground">{row.state == null ? 'Scope not in the returned policy inventory' : protectionOverrideLabel(row.state)}</p></div>{row.selection && onOpenScope ? <Button size="sm" variant="ghost" aria-label={`Open scope: ${protectionServiceLabel(view.service)} · ${row.relation} · ${row.label}`} onClick={() => onOpenScope(row.selection!)}>Open scope</Button> : null}</div></li>)}</ul>
    {inputs.unknownMemberships.length || inputs.invalidMemberships || inputs.omittedMemberships || view.omitted || view.missing_inventories?.length ? <details className="text-xs text-muted-foreground"><summary className="min-h-6 cursor-pointer">Input coverage is incomplete</summary><p className="pt-2">{inputs.unknownMemberships.length ? `Membership not supplied: ${inputs.unknownMemberships.join(', ')}. ` : ''}{inputs.invalidMemberships ? `${inputs.invalidMemberships} invalid membership identifiers excluded. ` : ''}{inputs.omittedMemberships ? `${inputs.omittedMemberships} membership selectors omitted by the display limit. ` : ''}{view.omitted ? `${view.omitted} policy scopes omitted by the source limit. ` : ''}{view.missing_inventories?.length ? 'Some source scope inventories were not supplied. ' : ''}Absent inputs are not evidence that no overrides exist.</p></details> : null}
  </div>
}
