import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { ContentSkeleton } from '@/components/Skeleton'
import { ArrowLeft } from 'lucide-react'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { Button } from '@/components/ui/button'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { api } from '@/lib/api'

const SECTION_HEADER = 'px-6 pt-6 pb-4'
const SECTION_TITLE = 'text-xl font-normal leading-8 text-muted-foreground'

type Feature = {
  id: string
  label: string
  enabled: boolean
  known: boolean
  source?: string
  writable: boolean
  confirm: boolean
}

type FeaturesView = {
  status: {
    state: string
  }
  features: Feature[]
  dns: {
    unbound_summary: string
    doh_enabled: boolean | null
    doh_known: boolean
    unbound_known: boolean
    doh_selected: string[]
    config_writable: boolean
  }
}

type FeaturesResponse = {
  status?: Partial<FeaturesView['status']>
  features?: Feature[] | null
  dns?: Partial<FeaturesView['dns']> | null
  error?: string
}

export function normalizeFeaturesView(body: FeaturesResponse): FeaturesView {
  return {
    status: {
      state: typeof body.status?.state === 'string' ? body.status.state : '',
    },
    features: Array.isArray(body.features) ? body.features.filter(feature => feature && typeof feature.id === 'string' && typeof feature.label === 'string').map(feature => ({ ...feature, known: feature.known === true && typeof feature.enabled === 'boolean', enabled: feature.enabled === true, writable: feature.writable === true && feature.known === true && typeof feature.enabled === 'boolean' })) : [],
    dns: {
      unbound_summary:
        body.dns?.unbound_known === true && typeof body.dns?.unbound_summary === 'string' ? body.dns.unbound_summary : 'Unknown',
      doh_enabled: body.dns?.doh_known === true && typeof body.dns.doh_enabled === 'boolean' ? body.dns.doh_enabled : null,
      doh_known: body.dns?.doh_known === true,
      unbound_known: body.dns?.unbound_known === true,
      doh_selected: Array.isArray(body.dns?.doh_selected) ? body.dns.doh_selected : [],
      config_writable: body.dns?.config_writable === true,
    },
  }
}

function Meta({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-center gap-4 px-6 py-3 text-sm">
      <div className="text-muted-foreground">{label}</div>
      <div className="min-w-0 break-all text-right font-medium">{value}</div>
    </div>
  )
}

function statusLabel(state: string): string {
  switch (state) {
    case 'lan-down':
      return 'LAN down'
    case 'error':
      return 'Control error'
    case 'unpaired':
      return 'Not paired'
    default:
      return state || 'Control unavailable'
  }
}

export function FeaturesDNSSettingsPage({ onBack }: { onBack: () => void }) {
  const [view, setView] = useState<FeaturesView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [needsReload, setNeedsReload] = useNavigationViewState('features.needsReload', false)

  const load = useCallback(async (explicit = false) => {
    setLoading(true)
    setError(null)
    try {
      const r = await api(`/v1/fw-app/features${explicit ? '?refresh=1' : ''}`)
      const body = (await r.json().catch(() => ({}))) as FeaturesResponse
      if (!r.ok) {
        if (body.status) {
          const status = normalizeFeaturesView({ status: body.status }).status
          setView((current) =>
            current ? { ...current, status } : normalizeFeaturesView({ status }),
          )
        }
        throw new Error(body.error || `features ${r.status}`)
      }
      setView(normalizeFeaturesView(body))
      if (explicit) setNeedsReload(false)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'load failed')
    } finally {
      setLoading(false)
    }
  }, [setNeedsReload])

  useEffect(() => {
    void load()
  }, [load])

  async function toggle(feature: Feature, enabled: boolean) {
    if (busy || loading || error || needsReload || !feature.known || view?.status.state !== 'lan-ok' || !feature.writable) return
    if (feature.confirm && !window.confirm(`${enabled ? 'Enable' : 'Disable'} ${feature.label}?`)) {
      return
    }

    setBusy(true)
    setNeedsReload(true)
    setError(null)
    try {
      const r = await api(`/v1/fw-app/features/${encodeURIComponent(feature.id)}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled }),
      })
      const body = (await r.json().catch(() => ({}))) as FeaturesResponse
      if (!r.ok) {
        if (body.status) {
          const status = normalizeFeaturesView({ status: body.status }).status
          setView((current) =>
            current ? { ...current, status } : normalizeFeaturesView({ status }),
          )
        }
        throw new Error(body.error || `save ${r.status}`)
      }
      const next = normalizeFeaturesView(body)
      if (!next.features.some(row => row.id === feature.id && row.known && row.enabled === enabled)) throw new Error('Feature change could not be confirmed. Reload features before another action.')
      setView(next)
      setNeedsReload(false)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'save failed')
    } finally {
      setBusy(false)
    }
  }

  const lanOK = view?.status.state === 'lan-ok'
  const dohServers = view?.dns.doh_selected?.length ? view.dns.doh_selected.join(', ') : '—'

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          className="inline-flex min-h-6 items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
          onClick={onBack}
        >
          <ArrowLeft className="size-4" />
          Back
        </button>
        <h1 className="text-lg font-semibold tracking-tight">Features & DNS</h1>
        <Button size="sm" variant="secondary" disabled={loading || busy} onClick={() => void load(true)}>Reload features</Button>
      </div>

      {error ? <p role="status" className="text-sm text-destructive">{error}</p> : null}
      {needsReload ? <p className="text-sm text-muted-foreground">A feature change was attempted. Reload features explicitly before another action; the previous state is retained.</p> : null}
      {view && !lanOK ? (
        <p className="rounded-md border px-3 py-2 text-sm text-muted-foreground">
          {statusLabel(view.status.state)}
        </p>
      ) : null}

      <Card className="gap-0 py-0">
        <CardHeader className={SECTION_HEADER}>
          <CardTitle className={SECTION_TITLE}>Global features</CardTitle>
        </CardHeader>
        <CardContent className="divide-y px-0">
          {loading && !view ? (
            <ContentSkeleton label="Loading features and DNS" />
          ) : (
            (view?.features ?? []).map((feature) => (
              <div
                key={feature.id}
                className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-4 px-6 py-3 text-sm"
              >
                <div>{feature.label}{feature.known && feature.source === 'dynamic' ? <p className="text-xs text-muted-foreground">Cached dynamic override; runtime flag unavailable</p> : null}</div>
                {!feature.known ? <span className="text-xs text-muted-foreground">Unknown</span> : <Switch
                  checked={feature.enabled}
                  disabled={busy || loading || !!error || needsReload || !lanOK || !feature.writable}
                  aria-label={feature.label}
                  onCheckedChange={(enabled) => void toggle(feature, enabled)}
                />}
              </div>
            ))
          )}
        </CardContent>
      </Card>

      <Card className="gap-0 py-0">
        <CardHeader className={SECTION_HEADER}>
          <CardTitle className={SECTION_TITLE}>DNS</CardTitle>
        </CardHeader>
        <CardContent className="divide-y px-0">
          <Meta label="Unbound" value={view?.dns.unbound_summary.replace(/\bvpnClient\b/g, 'VPN client') || '—'} />
          <Meta label="DoH" value={view?.dns.doh_enabled == null ? 'Unknown' : view.dns.doh_enabled ? 'On' : 'Off'} />
          <Meta label="Servers" value={dohServers} />
          <Meta label="Config" value="Coming soon" />
        </CardContent>
      </Card>
    </div>
  )
}
