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

export function useNetworkServiceRead<T>(path: string) {
  const [view, setView] = useState<T | null>(null)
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
        if (response.status === 404) { if (!controller.signal.aborted) { setView(null); setUnsupported(true) }; return }
        if (!response.ok) throw new Error('unavailable')
        const next = await response.json() as T
        if (!controller.signal.aborted) setView(next)
      } catch { if (!controller.signal.aborted) setFailed(true) }
      finally { if (!controller.signal.aborted) setLoading(false) }
    })()
    return () => controller.abort()
  }, [path, revision])
  return { view, loading, failed, unsupported, reload: () => setRevision(value => value + 1) }
}

export function serviceState(value?: boolean): string { return value == null ? 'Unavailable' : value ? 'Enabled' : 'Disabled' }
export function globalServicePolicy(value?: boolean): string { return value == null ? 'Unavailable' : value ? 'Enabled globally' : 'Not enabled globally' }
export function ddnsFamily(view: DDNSView): string {
  if (view.ipv4_enabled == null || view.ipv6_enabled == null) return 'Unavailable'
  return view.ipv4_enabled ? view.ipv6_enabled ? 'IPv4 + IPv6' : 'IPv4' : view.ipv6_enabled ? 'IPv6' : 'No IP family enabled'
}
