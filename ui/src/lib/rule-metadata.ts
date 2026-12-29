import type { FwAppRule } from './types'

export function ruleScheduleLabel(rule: FwAppRule): string {
  if (rule.cronTime) return `Cron ${rule.cronTime} · ${rule.scheduleTimezone || 'Timezone unavailable'}`
  if (rule.expireSeconds != null) return `Expiry interval ${rule.expireSeconds.toLocaleString()} s from activation`
  return 'Schedule not reported'
}
export function ruleDirectionLabel(rule: FwAppRule): string {
  const direction = (rule.direction || rule.trafficDirection || '').toLowerCase()
  if (direction === 'outbound' || direction === 'out') return 'Outbound only'
  if (direction === 'inbound' || direction === 'in') return 'Inbound only'
  if (direction === 'bidirection' || direction === 'both') return 'Both directions'
  return 'Direction not reported'
}
export function qosRuleFacts(rule: FwAppRule): [string, string][] {
  const priority = rule.priority == null ? 'Unknown' : ({ 2: 'High (2)', 4: 'Regular (4)', 6: 'Low (6)' }[rule.priority] || `Reported code ${rule.priority}`)
  const rate = rule.rateLimitMbps == null ? 'Unknown' : rule.rateLimitMbps > 0 && rule.rateLimitMbps <= 10240 ? `${rule.rateLimitMbps.toLocaleString()} Mbps` : `${rule.rateLimitMbps.toLocaleString()} Mbps reported; outside supported cap range`
  const direction = rule.trafficDirection === 'upload' ? 'Upload' : rule.trafficDirection === 'download' ? 'Download' : 'Unknown'
  const discipline = rule.qdisc ? ({ fq_codel: 'FQ-CoDel', cake: 'CAKE', netem: 'Netem' }[rule.qdisc] || `Reported: ${rule.qdisc}`) : 'Unknown'
  return [['Configured priority', priority], ['Configured rate cap', rate], ['Shaping direction', direction], ['Queue discipline', discipline]]
}
