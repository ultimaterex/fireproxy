export type AuthorityFamily = { status: string; authoritative: boolean; records: { address: string; ttl: number }[]; alias?: string; omitted: number; observed_at: string }
export type DNSAuthorityView = { hostname: string; zone?: string; discovery: string; authorities: { name: string; endpoint?: string; a: AuthorityFamily; aaaa: AuthorityFamily }[]; authorities_omitted: number; dnssec_validated: false; read_at: string }
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const count = (v: unknown) => Number.isSafeInteger(v) && (v as number) >= 0
const name = (v: unknown): v is string => typeof v === 'string' && v.length <= 253 && v.length > 0 && v.split('.').every(label => /^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/.test(label))
function address(v: unknown, ipv6?: boolean): v is string {
  if (typeof v !== 'string' || v.length > 45) return false
  if (v.includes(':')) { if (ipv6 === false || !/^[0-9a-fA-F:.]+$/.test(v)) return false; try { return new URL(`http://[${v}]/`).hostname.startsWith('[') } catch { return false } }
  return ipv6 !== true && /^\d{1,3}(\.\d{1,3}){3}$/.test(v) && v.split('.').every(part => Number(part) <= 255)
}
function family(v: unknown, ipv6: boolean): v is AuthorityFamily {
  if (!object(v) || typeof v.status !== 'string' || typeof v.authoritative !== 'boolean' || !count(v.omitted) || typeof v.observed_at !== 'string' || !Number.isFinite(Date.parse(v.observed_at)) || !Array.isArray(v.records) || v.records.length > 16) return false
  if (!v.records.every(row => object(row) && address(row.address, ipv6) && count(row.ttl) && (row.ttl as number) <= 4294967295)) return false
  if (new Set(v.records.map(row => row.address)).size !== v.records.length) return false
  if (v.status === 'records') return v.authoritative && v.records.length > 0 && v.alias === undefined
  if (v.records.length || v.omitted) return false
  if (v.status === 'alias') return v.authoritative && name(v.alias)
  if (v.alias !== undefined) return false
  if (['name_error', 'no_data', 'unverified_empty', 'server_error'].includes(v.status)) return v.authoritative
  return ['invalid', 'non_authoritative', 'timeout', 'failed', 'no_public_endpoint'].includes(v.status) && !v.authoritative
}
export function isDNSAuthorityView(v: unknown): v is DNSAuthorityView {
  if (!object(v) || !name(v.hostname) || !v.hostname.includes('.') || v.dnssec_validated !== false || !count(v.authorities_omitted) || typeof v.read_at !== 'string' || !Number.isFinite(Date.parse(v.read_at))) return false
  if (!['failed', 'timeout', 'not_found', 'system_resolver_ns_records'].includes(v.discovery as string) || !Array.isArray(v.authorities) || v.authorities.length > 4) return false
  if (v.zone !== undefined && (!name(v.zone) || v.hostname !== v.zone && !v.hostname.endsWith(`.${v.zone}`))) return false
  if (v.discovery !== 'system_resolver_ns_records') return v.authorities.length === 0 && v.authorities_omitted === 0 && v.zone === undefined
  return v.authorities.every(row => object(row) && name(row.name) && (row.endpoint === undefined || address(row.endpoint)) && family(row.a, false) && family(row.aaaa, true)
      && (row.endpoint !== undefined || ['failed', 'timeout', 'no_public_endpoint'].includes(row.a.status) && ['failed', 'timeout', 'no_public_endpoint'].includes(row.aaaa.status)))
    && new Set(v.authorities.map(row => row.name)).size === v.authorities.length
    && (v.discovery !== 'system_resolver_ns_records' || name(v.zone) && v.authorities.length > 0)
}
