import { useEffect, useState } from 'react'
import { api } from '@/lib/api'

export type ServiceObservation = { feature_enabled?: boolean; global_policy?: boolean }
export type NetworkServicesView = {
  doh: ServiceObservation; unbound: ServiceObservation; ntp: ServiceObservation; radius: ServiceObservation
  selected_resolvers: string[] | null; available_resolvers: string[] | null
  withheld_resolver_labels?: number; custom_resolver_count?: number; doh_kill_switch?: boolean
  unbound_kill_switch?: boolean; unbound_vpn_client?: boolean; ntp_server_available?: boolean
  radius_client_entries?: number; radius_user_entries?: number
  ntp_networks?: { id: string; label: string; state: string }[] | null; ntp_networks_omitted?: number
}
export type DDNSView = { hostname?: string; enabled?: boolean; ipv4_enabled?: boolean; ipv6_enabled?: boolean; wan_binding?: { mode: 'automatic' | 'wan' | 'unreported'; wan?: { id: string; name: string }; address_override: boolean } }
export type ServicesResponse = { services: NetworkServicesView | null; refreshed_at?: string }
export type DDNSResponse = { ddns: DDNSView | null; refreshed_at?: string }

const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const booleans = (v: Record<string, unknown>, keys: string[]) => keys.every((key) => v[key] === undefined || typeof v[key] === 'boolean')
const counts = (v: Record<string, unknown>, keys: string[]) => keys.every((key) => v[key] === undefined || Number.isSafeInteger(v[key]) && (v[key] as number) >= 0)
const timestamp = (v: Record<string, unknown>) => v.refreshed_at === undefined || typeof v.refreshed_at === 'string' && Number.isFinite(Date.parse(v.refreshed_at))
export function isServicesResponse(value: unknown): value is ServicesResponse {
  if (!object(value) || !timestamp(value)) return false
  if (value.services === null) return true
  const s = value.services
  if (!object(s)) return false
  if (!['doh', 'unbound', 'ntp', 'radius'].every((key) => object(s[key]) && booleans(s[key] as Record<string, unknown>, ['feature_enabled', 'global_policy']))) return false
  if (!['selected_resolvers', 'available_resolvers'].every((key) => s[key] === null || Array.isArray(s[key]) && (s[key] as unknown[]).every((row) => typeof row === 'string'))) return false
  if (!booleans(s, ['doh_kill_switch', 'unbound_kill_switch', 'unbound_vpn_client', 'ntp_server_available']) || !counts(s, ['withheld_resolver_labels', 'custom_resolver_count', 'radius_client_entries', 'radius_user_entries', 'ntp_networks_omitted'])) return false
  return s.ntp_networks == null || Array.isArray(s.ntp_networks) && s.ntp_networks.every((row: unknown) => object(row) && ['id', 'label', 'state'].every((key) => typeof row[key] === 'string'))
}
export function isDDNSResponse(value: unknown): value is DDNSResponse {
  if (!object(value) || !timestamp(value)) return false
  if (value.ddns === null) return true
  const d = value.ddns
  if (!object(d) || d.hostname !== undefined && typeof d.hostname !== 'string' || !booleans(d, ['enabled', 'ipv4_enabled', 'ipv6_enabled'])) return false
  if (d.wan_binding === undefined) return true
  const binding = d.wan_binding
  if (!object(binding) || !['automatic', 'wan', 'unreported'].includes(binding.mode as string) || typeof binding.address_override !== 'boolean') return false
  return binding.wan === undefined ? binding.mode !== 'wan' : object(binding.wan) && typeof binding.wan.id === 'string' && typeof binding.wan.name === 'string'
}

export function useNetworkServiceRead<T>(path: string, valid: (value: unknown) => value is T) {
  const [observed, setObserved] = useState<{ path: string; value: T } | null>(null)
  const view = observed?.path === path ? observed.value : null
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)
  const [unsupported, setUnsupported] = useState(false)
  const [revision, setRevision] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    void (async () => {
      setLoading(true); setFailed(false); setUnsupported(false)
      try {
        const response = await api(path, { signal: controller.signal })
        if (response.status === 404) { if (!controller.signal.aborted) { setUnsupported(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next: unknown = await response.json()
        if (!valid(next)) throw new Error('invalid response')
        if (!controller.signal.aborted) setObserved({ path, value: next })
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setLoading(false) }
    })()
    return () => controller.abort()
  }, [path, revision, valid])
  return { view, loading, failed, unsupported, reload: () => setRevision(value => value + 1) }
}

export function serviceState(value?: boolean): string { return value == null ? 'Unavailable' : value ? 'Enabled' : 'Disabled' }
export function globalServicePolicy(value?: boolean): string { return value == null ? 'Unavailable' : value ? 'Enabled globally' : 'Not enabled globally' }
export function ddnsFamily(view: DDNSView): string {
  if (view.ipv4_enabled == null || view.ipv6_enabled == null) return 'Unavailable'
  return view.ipv4_enabled ? view.ipv6_enabled ? 'IPv4 + IPv6' : 'IPv4' : view.ipv6_enabled ? 'IPv6' : 'No IP family enabled'
}
