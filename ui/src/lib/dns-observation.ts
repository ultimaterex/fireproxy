export type DNSAnswerFamily = {
  addresses: string[]; status: 'answers' | 'no_records_or_name' | 'timeout' | 'failed'; observed_at: string; omitted: number; invalid?: number
}
export type DNSObservation = {
  hostname: string; resolver: 'fireproxy_server_system_resolver'; coverage: 'server_resolver_answer_observation'
  a: DNSAnswerFamily; aaaa: DNSAnswerFamily; limitations: string[]
}
function ipv6Address(address: string): boolean {
  if (address.length > 45 || !address.includes(':') || !/^[a-fA-F0-9:]+$/.test(address)) return false
  // URL's host parser validates IPv6 compression and group counts without
  // resolving the address or making a network request.
  try { return new URL(`http://[${address}]/`).hostname.startsWith('[') } catch { return false }
}
function family(value: unknown, ipv6: boolean): value is DNSAnswerFamily {
  if (!value || typeof value !== 'object') return false
  const row = value as DNSAnswerFamily
  return ['answers', 'no_records_or_name', 'timeout', 'failed'].includes(row.status)
    && typeof row.observed_at === 'string' && Number.isFinite(Date.parse(row.observed_at))
    && Number.isSafeInteger(row.omitted) && row.omitted >= 0
    && (row.invalid === undefined || Number.isSafeInteger(row.invalid) && row.invalid >= 0)
    && (!row.invalid || row.status === 'answers' || row.status === 'failed')
    && Array.isArray(row.addresses) && row.addresses.length <= 16
    && new Set(row.addresses).size === row.addresses.length
    && row.addresses.every(address => typeof address === 'string' && (ipv6 ? ipv6Address(address) : /^\d{1,3}(\.\d{1,3}){3}$/.test(address) && address.split('.').every(part => Number(part) <= 255)))
    && (row.status === 'answers' ? row.addresses.length > 0 : row.addresses.length === 0 && row.omitted === 0)
}
export function isDNSObservation(value: unknown): value is DNSObservation {
  if (!value || typeof value !== 'object') return false
  const view = value as DNSObservation
  return view.resolver === 'fireproxy_server_system_resolver' && view.coverage === 'server_resolver_answer_observation'
    && typeof view.hostname === 'string' && view.hostname.length <= 253 && view.hostname.includes('.')
    && view.hostname.split('.').every(label => /^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/.test(label))
    && family(view.a, false) && family(view.aaaa, true)
    && Array.isArray(view.limitations) && view.limitations.every(line => typeof line === 'string' && line.length <= 512)
}
