import type { FwAppHostPolicy } from './types'

export type HostPolicyPatch = { monitor?: boolean; isolation?: boolean; emergency?: boolean; adblock?: boolean; family?: boolean; note?: string; tags?: string[] }

// The API omits empty tag arrays; known.tags distinguishes empty from unknown.
export function hostPolicyGroup(policy: FwAppHostPolicy | null, catalogTags?: string[]): string {
  return policy?.known?.tags === true ? policy.tags?.[0] ?? '' : catalogTags?.[0] ?? ''
}

export function isHostPolicy(value: unknown, mac: string): value is FwAppHostPolicy {
  if (!value || typeof value !== 'object') return false
  const p = value as FwAppHostPolicy
  return typeof p.mac === 'string' && p.mac.toUpperCase() === mac.toUpperCase()
    && typeof p.monitor === 'boolean' && typeof p.isolated === 'boolean'
    && ['emergency', 'adblock', 'family'].every((key) => p[key as keyof FwAppHostPolicy] === undefined || typeof p[key as keyof FwAppHostPolicy] === 'boolean')
    && ['emergency', 'adblock', 'family'].every((key) => p.known?.[key] !== true || typeof p[key as keyof FwAppHostPolicy] === 'boolean')
    && (p.note === undefined || typeof p.note === 'string')
    && (p.tags === undefined || Array.isArray(p.tags) && p.tags.every((tag) => typeof tag === 'string'))
    && (p.known == null || typeof p.known === 'object' && !Array.isArray(p.known) && Object.values(p.known).every((v) => typeof v === 'boolean'))
}

export function confirmsHostPolicy(value: unknown, mac: string, patch: HostPolicyPatch): value is FwAppHostPolicy {
  if (!isHostPolicy(value, mac)) return false
  const p = value
  if (Object.keys(patch).some((key) => p.known?.[key] !== true)) return false
  for (const key of ['monitor', 'emergency', 'adblock', 'family'] as const) {
    if (patch[key] != null && p[key] !== patch[key]) return false
  }
  if (patch.isolation != null && p.isolated !== patch.isolation) return false
  if (patch.emergency === true && patch.monitor == null && (p.known?.monitor !== true || p.monitor !== false)) return false
  if (patch.monitor === true && patch.emergency == null && (p.known?.emergency !== true || p.emergency !== false)) return false
  if (patch.note != null && (p.note ?? '') !== patch.note) return false
  if (patch.tags != null && JSON.stringify([...(p.tags ?? [])].sort()) !== JSON.stringify([...patch.tags].sort())) return false
  return true
}
