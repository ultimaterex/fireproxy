import { describe, expect, it } from 'vitest'
import { qosRuleFacts, ruleDirectionLabel, ruleScheduleLabel } from './rule-metadata'
import type { FwAppRule } from './types'
const base: FwAppRule = { id: 'synthetic', section: 'other', action: 'qos', type: 'ip', target: '192.0.2.1', disabled: false, hitCount: 0 }
describe('reported rule metadata', () => {
  it('uses reported cron and box timezone without interpreting activation as schedule', () => {
    expect(ruleScheduleLabel({ ...base, activatedTime: '1700000000' })).toBe('Schedule not reported')
    expect(ruleScheduleLabel({ ...base, activatedTime: 'arbitrary note' })).toBe('Schedule not reported')
    expect(ruleScheduleLabel({ ...base, cronTime: '0 9 * * 1-5', scheduleTimezone: 'America/New_York' })).toBe('Cron 0 9 * * 1-5 · America/New_York')
    expect(ruleScheduleLabel({ ...base, cronTime: '0 9 * * *' })).toContain('Timezone unavailable')
    expect(ruleScheduleLabel({ ...base, expireSeconds: 60 })).toBe('Expiry interval 60 s from activation')
  })
  it('separates shaping direction from connection direction', () => {
    expect(ruleDirectionLabel({ ...base, direction: 'outbound', trafficDirection: 'download' })).toBe('Outbound only')
    expect(qosRuleFacts({ ...base, direction: 'outbound', trafficDirection: 'download' })).toContainEqual(['Shaping direction', 'Download'])
    expect(ruleDirectionLabel({ ...base, trafficDirection: 'upload' })).toBe('Direction not reported')
  })
  it('maps only verified priority codes and retains unknown caps and disciplines', () => {
    const rows = qosRuleFacts({ ...base, priority: 2, rateLimitMbps: 12.5, qdisc: 'cake' })
    expect(rows).toContainEqual(['Configured priority', 'High (2)'])
    expect(rows).toContainEqual(['Configured rate cap', '12.5 Mbps'])
    expect(qosRuleFacts({ ...base, priority: 3 })).toContainEqual(['Configured priority', 'Reported code 3'])
    expect(qosRuleFacts(base)).toContainEqual(['Configured rate cap', 'Unknown'])
    expect(qosRuleFacts({ ...base, rateLimitMbps: 0 })).toContainEqual(['Configured rate cap', '0 Mbps reported; outside supported cap range'])
    expect(qosRuleFacts({ ...base, qdisc: 'future' })).toContainEqual(['Queue discipline', 'Reported: future'])
  })
})
