export type ACLMatchView = {
  source: 'router_acl_match'; coverage: 'bounded'; read_at: string
  matched_rule: { id: string; type: string; action?: 'allow' | 'block' | 'app_block' | 'match_group' } | null
  limitations: string[]
}

export function isACLMatchView(value: unknown): value is ACLMatchView {
  if (!value || typeof value !== 'object') return false
  const view = value as Record<string, unknown>
  if (view.source !== 'router_acl_match' || view.coverage !== 'bounded' || typeof view.read_at !== 'string' || !Number.isFinite(Date.parse(view.read_at)) || !Array.isArray(view.limitations) || !view.limitations.every(line => typeof line === 'string' && line.length <= 512)) return false
  if (view.matched_rule === null) return true
  if (!view.matched_rule || typeof view.matched_rule !== 'object') return false
  const rule = view.matched_rule as Record<string, unknown>
  return typeof rule.id === 'string' && /^[1-9][0-9]{0,18}$/.test(rule.id)
    && typeof rule.type === 'string' && /^[a-zA-Z0-9_]{1,64}$/.test(rule.type)
    && (rule.action === undefined || ['allow', 'block', 'app_block', 'match_group'].includes(rule.action as string))
}
