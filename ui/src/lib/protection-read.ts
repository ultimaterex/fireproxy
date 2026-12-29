import type { ProtectionEnvelope } from '@/tabs/ProtectionWorkspace'
type Check = (value: unknown) => boolean
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const text: Check = (v) => typeof v === 'string'
const flag: Check = (v) => typeof v === 'boolean'
const count: Check = (v) => Number.isSafeInteger(v) && (v as number) >= 0
const number: Check = (v) => typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= Number.MAX_SAFE_INTEGER
const time: Check = (v) => number(v) && (v as number) < 253402300800
const list = (check: Check): Check => (v) => Array.isArray(v) && v.every(check)
const shape = (required: Record<string, Check>, optional: Record<string, Check> = {}): Check => (v) => object(v)
  && Object.entries(required).every(([key, check]) => check(v[key]))
  && Object.entries(optional).every(([key, check]) => v[key] === undefined || check(v[key]))
const wan = shape({ id: text }, { upload_enabled: flag, download_enabled: flag, upload_mbps: number, download_mbps: number })
const finding = shape({ records: count }, { port: (v) => count(v) && (v as number) <= 65535, protocol: text, service: text })
const host = shape({ id: text, groups: list(finding) }, { device: text, observed_at: time, finding_records: count, findings_omitted: count })
const task = shape({}, { state: text, started: time, ended: time, reported_hosts: count, pending_hosts: count, findings: count, truncated: flag, result_rows: list(host), results_omitted: count })
const report = shape({ index: count }, { reported_entries: count, ports: list((v) => count(v) && (v as number) <= 65535), entries_omitted: count, invalid_entries: count })
const externalWAN = shape({ id: text }, { state: (v) => v === 'idle' || v === 'scanning', started: time, ended: time, reported_batches: count, reports: list(report), reports_omitted: count, invalid_reports: count })
const snapshot = shape({ controls: list(shape({ id: text, label: text }, { runtime_enabled: flag, system_policy: flag })) }, {
  boot_complete: flag,
  dap_state_events: (v) => object(v) && shape({ reported: count, optimizing: count, learning: count, disabled: count, not_applicable: count, unknown: count, omitted: count })(v) && Number(v.reported) === Number(v.optimizing) + Number(v.learning) + Number(v.disabled) + Number(v.not_applicable) + Number(v.unknown),
  router_bridge_stp: shape({ omitted: count, ports: (v) => Array.isArray(v) && v.length <= 32 && v.every(shape({ interface: (v) => typeof v === 'string' && /^[A-Za-z0-9_.-]{1,15}$/.test(v) }, { role: (v) => ['root', 'designated', 'backup'].includes(String(v)), state: (v) => ['forwarding', 'discarding'].includes(String(v)) })) && new Set(v.map(port => port.interface)).size === v.length }),
  recent_block_stats: shape({ omitted: count, buckets: (v) => Array.isArray(v) && v.length <= 32 && v.every(shape({ timestamp: time, duration: (v) => count(v) && (v as number) > 0 && (v as number) <= 31536000, entries: (v) => Array.isArray(v) && v.length <= 2 && v.every(shape({ kind: (v) => v === 'block::country' || v === 'block::default_c', sample_records: (v) => count(v) && (v as number) <= 5 }, { devices: count, destinations: count, targets: count, samples_omitted: count, samples: (rows) => Array.isArray(rows) && rows.length <= 5 && rows.every(shape({ device: (v) => typeof v === 'string' && /^(?:[A-F0-9]{2}:){5}[A-F0-9]{2}$/.test(v), destination: (v) => typeof v === 'string' && /^[A-Za-z0-9:._-]{1,253}$/.test(v) }, { target: (v) => typeof v === 'string' && /^[A-Za-z0-9_.-]{1,64}$/.test(v), direction: (v) => v === 'in' || v === 'out', count })) })) && v.every(row => row.samples === undefined && row.samples_omitted === undefined || (row.samples?.length ?? 0) + Number(row.samples_omitted ?? 0) === row.sample_records) && new Set(v.map(row => row.kind)).size === v.length })) }),
  msp_reported: (v) => object(v) && Object.keys(v).every(k => ['create', 'ignore', 'review', 'fire_ai', 'alarm_apply'].includes(k)) && shape({ alarm_apply: list((row) => object(row) && Object.keys(row).every(k => ['id', 'state'].includes(k)) && ['default', 'large_upload', 'intel', 'bro_notice', 'suricata_notice'].includes(String(row.id)) && (row.state === 'ready' || row.state === 'pending')) }, { create: count, ignore: count, review: count, fire_ai: flag })(v) && new Set((v.alarm_apply as { id: string }[]).map(row => row.id)).size === (v.alarm_apply as unknown[]).length,
  dap_runtime_enabled: flag,
  protect_inputs: shape({}, { dns_runtime_enabled: flag, dns_strict_policy: flag, msp_association_reported: flag }),
  queue: shape({}, { enabled: flag, mode: text, discipline: text, default_rules: flag, dscp_override: flag, upload_mbps: number, download_mbps: number, reported_rules: count, wans: list(wan), wans_omitted: count }),
  safe_search: list(shape({ id: text }, { mode: text })), adblock_mode: text, family_mode: text, active_protect_rules: count,
  country_rules: list(shape({ country: text }, { rule_id: text })),
  adblock_stats: shape({}, { total_24h: count, total_7d: count, total_hits: count, last_reset: time, last_hit: time, daily: list(shape({ timestamp: time, hits: count })), daily_omitted: count }),
  external_scan: shape({ wans: list(externalWAN) }, { wans_omitted: count, invalid_wans: count }),
  scan: shape({}, { last_completed: time, latest: task }),
})
const envelope = shape({ status: shape({ paired: flag }) }, { snapshot, refreshed_at: (v) => typeof v === 'string' && Number.isFinite(Date.parse(v)) })
export function isProtectionEnvelope(value: unknown): value is ProtectionEnvelope { return envelope(value) }
