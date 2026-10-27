export type CaptureBinding = { state: 'match' | 'mismatch' | 'unknown'; reason: string; agent_generation: number; controller_generation: number; read_at: string }
const reasons = { match: ['captured-identifiers-equal'], mismatch: ['captured-identifiers-differ'], unknown: ['agent-source-changed', 'controller-unavailable', 'controller-unpaired', 'controller-identity-unavailable', 'controller-changed', 'capture-identity-unavailable', 'agent-identity-invalid', 'agent-identity-missing', 'agent-identity-overflow'] }
export function isCaptureBinding(value: unknown): value is CaptureBinding {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return false
  const v = value as CaptureBinding
  return Object.keys(value).every(k => ['state', 'reason', 'agent_generation', 'controller_generation', 'read_at'].includes(k)) && ['match', 'mismatch', 'unknown'].includes(v.state) && reasons[v.state].includes(v.reason) && Number.isSafeInteger(v.agent_generation) && v.agent_generation >= (v.state === 'unknown' ? 0 : 1) && Number.isSafeInteger(v.controller_generation) && v.controller_generation >= 0 && typeof v.read_at === 'string' && Number.isFinite(Date.parse(v.read_at))
}
