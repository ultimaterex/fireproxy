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

it('validates reported MSP fields without accepting identity or invalid states', () => {
  const msp_reported = { create: 0, ignore: 162, review: 103, fire_ai: true, alarm_apply: [{ id: 'default', state: 'ready' }] }
  expect(isProtectionEnvelope(envelope({ controls: [], msp_reported }))).toBe(true)
  for (const patch of [{ review: -1 }, { fire_ai: 'true' }, { token: 'secret' }, { alarm_apply: [{ id: 'default', state: 'unknown' }] }, { alarm_apply: [{ id: 'default', state: 'ready' }, { id: 'default', state: 'pending' }] }]) expect(isProtectionEnvelope(envelope({ controls: [], msp_reported: { ...msp_reported, ...patch } }))).toBe(false)
})

it('checks bounded retained block summaries', () => {
 const recent_block_stats = { omitted: 0, buckets: [{ timestamp: 1700000000, duration: 86400, entries: [{ kind: 'block::country', devices: 3, destinations: 0, sample_records: 5 }] }] }
 expect(isProtectionEnvelope(envelope({ controls: [], recent_block_stats }))).toBe(true)
 expect(isProtectionEnvelope(envelope({ controls: [], recent_block_stats: { ...recent_block_stats, buckets: [{ ...recent_block_stats.buckets[0], duration: 0 }] } }))).toBe(false)
 expect(isProtectionEnvelope(envelope({ controls: [], recent_block_stats: { ...recent_block_stats, buckets: [{ ...recent_block_stats.buckets[0], entries: [{ kind: 'unknown', sample_records: 1 }] }] } }))).toBe(false)
})

it('rejects inconsistent reported DAP event label counts', () => {
 const dap_state_events = { reported: 2, optimizing: 1, learning: 1, disabled: 0, not_applicable: 0, unknown: 0, omitted: 0 }
 expect(isProtectionEnvelope(envelope({ controls: [], dap_state_events }))).toBe(true)
 expect(isProtectionEnvelope(envelope({ controls: [], dap_state_events: { ...dap_state_events, reported: 3 } }))).toBe(false)
})

it('validates retained block examples and omission accounting', () => {
 const entry = { kind: 'block::country', sample_records: 1, samples_omitted: 0, samples: [{ device: '02:00:00:00:00:01', destination: 'example.test', count: 1 }] }
 const wrap = (e: unknown) => envelope({ controls: [], recent_block_stats: { omitted: 0, buckets: [{ timestamp: 1700000000, duration: 86400, entries: [e] }] } })
 expect(isProtectionEnvelope(wrap(entry))).toBe(true)
 expect(isProtectionEnvelope(wrap({ kind: 'block::country', sample_records: 1 }))).toBe(true)
 expect(isProtectionEnvelope(wrap({ kind: 'block::country', sample_records: 1, samples_omitted: 1 }))).toBe(true)
 for (const patch of [{ samples_omitted: 1 }, { samples: [{ device: 'SECRET', destination: 'example.test' }] }, { samples: [{ device: '02:00:00:00:00:01', destination: 'unsafe value' }] }]) expect(isProtectionEnvelope(wrap({ ...entry, ...patch }))).toBe(false)
})

it('keeps a reported false boot marker distinct from invalid strings',()=>{expect(isProtectionEnvelope(envelope({controls:[],boot_complete:false}))).toBe(true);expect(isProtectionEnvelope(envelope({controls:[],boot_complete:'false'}))).toBe(false)})
