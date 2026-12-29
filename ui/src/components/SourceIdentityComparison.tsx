import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'

type Comparison = { state: 'match' | 'mismatch' | 'unknown'; reason: string; read_at: string; agent_generation: number; controller_generation: number }
function valid(value: unknown): value is Comparison {
  if (!value || typeof value !== 'object') return false
  const v = value as Record<string, unknown>
  const reasons: Record<string, string[]> = {
    match: ['reported-identifiers-equal'], mismatch: ['reported-identifiers-differ'],
    unknown: ['agent-unavailable', 'agent-offline', 'agent-upgrade-required', 'controller-unavailable', 'controller-unpaired', 'controller-identity-unavailable', 'controller-changed', 'agent-source-changed', 'agent-identity-invalid', 'agent-identity-missing', 'agent-identity-overflow'],
  }
  return typeof v.state === 'string' && typeof v.reason === 'string' && !!reasons[v.state]?.includes(v.reason) && typeof v.read_at === 'string' && Number.isFinite(Date.parse(v.read_at)) && Number.isSafeInteger(v.agent_generation) && (v.agent_generation as number) >= (v.state === 'unknown' ? 0 : 1) && Number.isSafeInteger(v.controller_generation) && (v.controller_generation as number) >= 0
}

export function SourceIdentityComparison() {
  const [result, setResult] = useState<Comparison | null>(null)
  const [error, setError] = useState(false)
  const [busy, setBusy] = useState(false)
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  const compare = async () => {
    if (request.current) return
    const controller = new AbortController(); request.current = controller
    setBusy(true); setError(false); setResult(null)
    try {
      const response = await api('/v1/agent/source-identity', { signal: controller.signal })
      const value: unknown = await response.json()
      if (!response.ok || !valid(value)) throw Error('invalid')
      if (!controller.signal.aborted) setResult(value)
    } catch { if (!controller.signal.aborted) setError(true) }
    finally { if (request.current === controller) { request.current = null; if (!controller.signal.aborted) setBusy(false) } }
  }
  return <div className="space-y-2 rounded border p-3 text-xs text-muted-foreground">
    <p>Compare the agent's reported source identifier with the paired controller.</p>
    <Button size="sm" variant="outline" disabled={busy} onClick={() => void compare()}>{busy ? 'Comparing source identity…' : 'Compare reported source identity'}</Button>
    {error ? <p role="status">Source identity comparison could not be verified.</p> : result ? <p role="status">{result.state === 'match' ? 'Reported identifiers matched' : result.state === 'mismatch' ? 'Reported identifiers differed' : 'Reported identity comparison is unknown'} · {new Date(result.read_at).toLocaleString()}.</p> : null}
    <p>This is a separate point-in-time observation. It is not hardware attestation and does not bind an earlier capture or prove scan ownership.</p>
  </div>
}
