import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { ContentSkeleton } from '@/components/Skeleton'
import { ArrowLeft } from 'lucide-react'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { Button } from '@/components/ui/button'
import { useNavigationViewState } from '@/lib/navigation-view-state'
import { api } from '@/lib/api'

const SECTION_HEADER = 'px-6 pt-6 pb-4'
const SECTION_TITLE = 'text-xl font-normal leading-8 text-muted-foreground'
const FEATURE_LABELS = new Map([['adblock', 'Ad block'], ['safe_search', 'Safe search'], ['family_protect', 'Family protect'], ['unbound', 'Unbound'], ['doh', 'DNS over HTTPS']])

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

const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value)

export function isFeaturesResponse(value: unknown): value is FeaturesResponse {
  if (!object(value) || !object(value.status) || typeof value.status.state !== 'string' || !value.status.state.trim() || !Array.isArray(value.features) || !object(value.dns)) return false
  const ids = new Set<string>()
  for (const row of value.features) {
    if (!object(row) || typeof row.id !== 'string' || !row.id.trim() || ids.has(row.id) || typeof row.label !== 'string' || !row.label.trim() || !['enabled', 'known', 'writable', 'confirm'].every(key => typeof row[key] === 'boolean') || row.source !== undefined && typeof row.source !== 'string') return false
    ids.add(row.id)
  }
  const dns = value.dns
  if (!['doh_known', 'unbound_known', 'config_writable'].every(key => typeof dns[key] === 'boolean')) return false
  if (dns.doh_enabled !== undefined && typeof dns.doh_enabled !== 'boolean' || dns.doh_known && typeof dns.doh_enabled !== 'boolean') return false
  if (dns.unbound_summary !== undefined && typeof dns.unbound_summary !== 'string' || dns.unbound_known && typeof dns.unbound_summary !== 'string') return false
  for (const key of ['doh_selected', 'doh_all']) {
    if (dns[key] != null && (!Array.isArray(dns[key]) || !dns[key].every(item => typeof item === 'string'))) return false
  }
  return true
}

function responseError(body: unknown, fallback: string): string {
  return object(body) && typeof body.error === 'string' && body.error ? body.error : fallback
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

export function FeaturesDNSSettingsPage({ onBack, anonymous = false }: { onBack: () => void; anonymous?: boolean }) {
  const [view, setView] = useState<FeaturesView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const applying = useRef(false)
  const [needsReload, setNeedsReload] = useNavigationViewState('features.needsReload', false)

  const load = useCallback(async (explicit = false) => {
    setLoading(true)
    setError(null)
    try {
      const r = await api(`/v1/fw-app/features${explicit ? '?refresh=1' : ''}`)
      const body: unknown = await r.json().catch(() => null)
      if (!r.ok) throw new Error(responseError(body, `Features unavailable (${r.status}). Previous observations retained.`))
      if (!isFeaturesResponse(body)) throw new Error('Feature observations could not be validated. Previous observations retained; reload features to try again.')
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
    if (anonymous || applying.current || busy || loading || error || needsReload || !feature.known || view?.status.state !== 'lan-ok' || !feature.writable) return
    if (feature.confirm && !window.confirm(`${enabled ? 'Enable' : 'Disable'} ${feature.label}?`)) {
      return
    }

    applying.current = true
    setBusy(true)
    setNeedsReload(true)
    setError(null)
    try {
      const r = await api(`/v1/fw-app/features/${encodeURIComponent(feature.id)}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled, baseline: feature.enabled }),
      })
      const body: unknown = await r.json().catch(() => null)
      if (!r.ok) throw new Error(responseError(body, `Feature change could not be confirmed (${r.status}). Reload features before another action.`))
      if (!isFeaturesResponse(body)) throw new Error('Feature change could not be confirmed. Reload features before another action.')
      const next = normalizeFeaturesView(body)
      if (!next.features.some(row => row.id === feature.id && row.known && row.enabled === enabled)) throw new Error('Feature change could not be confirmed. Reload features before another action.')
      setView(next)
      setNeedsReload(false)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'save failed')
    } finally {
      applying.current = false
      setBusy(false)
    }
  }

  const lanOK = view?.status.state === 'lan-ok'
  const dohServers = view?.dns.doh_selected?.length ? view.dns.doh_selected.map((label, i) => anonymous ? `Resolver ${i + 1}` : label).join(', ') : '—'
  const featureLabel = (feature: Feature, index: number) => anonymous ? (FEATURE_LABELS.get(feature.id) ?? `Feature ${index + 1}`) : feature.label
  const unboundSummary = view?.dns.unbound_summary
  const safeUnboundSummary = anonymous && unboundSummary && !/^(on|off|unknown)( · vpnClient (on|off|unknown))?$/i.test(unboundSummary) ? 'Reported' : unboundSummary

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

      {error ? <p role="status" className="text-sm text-destructive">{anonymous ? 'Feature request failed. Previous observations retained; reload features to try again.' : error}</p> : null}
      {anonymous ? <p className="text-sm text-muted-foreground">Feature changes are disabled in anonymity mode.</p> : null}
      {needsReload ? <p className="text-sm text-muted-foreground">A feature change was attempted. Reload features explicitly before another action; the previous state is retained.</p> : null}
      {view && !lanOK ? (
        <p className="rounded-md border px-3 py-2 text-sm text-muted-foreground">
          {anonymous && !['lan-down', 'error', 'unpaired'].includes(view.status.state) ? 'Control unavailable' : statusLabel(view.status.state)}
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
            (view?.features ?? []).map((feature, index) => (
              <div
                key={feature.id}
                className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-4 px-6 py-3 text-sm"
              >
                <div>{featureLabel(feature, index)}{feature.known && feature.source === 'dynamic' ? <p className="text-xs text-muted-foreground">Cached dynamic override; runtime flag unavailable</p> : null}</div>
                {!feature.known ? <span className="text-xs text-muted-foreground">Unknown</span> : <Switch
                  checked={feature.enabled}
                  disabled={anonymous || busy || loading || !!error || needsReload || !lanOK || !feature.writable}
                  aria-label={featureLabel(feature, index)}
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
          <Meta label="Unbound" value={safeUnboundSummary?.replace(/\bvpnClient\b/g, 'VPN client') || '—'} />
          <Meta label="DoH" value={view?.dns.doh_enabled == null ? 'Unknown' : view.dns.doh_enabled ? 'On' : 'Off'} />
          <Meta label="Servers" value={dohServers} />
          <Meta label="Config" value="Coming soon" />
        </CardContent>
      </Card>
    </div>
  )
}
