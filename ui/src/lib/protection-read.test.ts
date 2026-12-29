import { expect, it } from 'vitest'
import { isProtectionEnvelope } from './protection-read'
const envelope = (snapshot: unknown) => ({ status: { paired: true }, snapshot })
it('accepts unavailable snapshots and explicit false/zero/empty observations', () => {
  expect(isProtectionEnvelope({ status: { paired: false } })).toBe(true)
  expect(isProtectionEnvelope(envelope({ controls: [], queue: { enabled: false, upload_mbps: 0, wans: [] }, active_protect_rules: 0, adblock_stats: { total_hits: 0, daily: [] }, external_scan: { wans: [] }, scan: { latest: { result_rows: [], truncated: false } } }))).toBe(true)
})
it('rejects malformed envelopes and control flags rather than rendering false assurances', () => {
  for (const value of [null, {}, { status: { paired: 'true' } }, envelope(null), envelope({ controls: null }), envelope({ controls: [null] }), envelope({ controls: [{ id: 'adblock', label: 'Ad Block', runtime_enabled: 'false' }] })]) expect(isProtectionEnvelope(value)).toBe(false)
})
it('checks all nested queue, protection input, adblock and scan render contracts', () => {
  for (const patch of [
    { queue: { wans: [null] } }, { queue: { enabled: 'false' } }, { protect_inputs: { dns_strict_policy: 'true' } },
    { adblock_stats: { daily: [{ timestamp: 1700000000, hits: -1 }] } }, { active_protect_rules: Number.MAX_SAFE_INTEGER + 1 },
    { external_scan: { wans: [{ id: 'wan', reports: [{ index: 0, ports: [70000] }] }] } },
    { scan: { latest: { result_rows: [{ id: 'host', groups: null }] } } }, { scan: { last_completed: 'yesterday' } },
    { safe_search: [null] }, { country_rules: [{ country: {} }] },
  ]) expect(isProtectionEnvelope(envelope({ controls: [], ...patch }))).toBe(false)
  expect(isProtectionEnvelope(envelope({ controls: [], queue: { upload_mbps: 1.5 }, scan: { latest: { started: 1700000000.5, result_rows: [{ id: 'host', groups: [{ port: 22, protocol: 'tcp', records: 1 }] }] } } }))).toBe(true)
})
