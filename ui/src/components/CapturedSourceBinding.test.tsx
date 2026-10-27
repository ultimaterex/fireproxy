import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { isCaptureBinding, type CaptureBinding } from '@/lib/capture-binding'
import { CapturedSourceBinding } from './CapturedSourceBinding'
const match: CaptureBinding = { state: 'match', reason: 'captured-identifiers-equal', agent_generation: 1, controller_generation: 2, read_at: '2026-10-27T10:00:00Z' }
describe('atomic captured source identity', () => {
  it('rejects separate observations, impossible matches and private extra fields', () => {
    expect(isCaptureBinding(match)).toBe(true)
    for (const change of [{ reason: 'reported-identifiers-equal' }, { agent_generation: 0 }, { digest: 'private' }, { gid: 'private' }, { state: 'verified' }, { read_at: '' }]) expect(isCaptureBinding({ ...match, ...change })).toBe(false)
    expect(isCaptureBinding({ ...match, state: 'unknown', reason: 'agent-source-changed', agent_generation: 0 })).toBe(true)
  })
  it('distinguishes reported captured equality, mismatch and absent old-agent metadata', () => {
    const equal = renderToStaticMarkup(<CapturedSourceBinding binding={match} />)
    expect(equal).toContain('Captured source identifier matched')
    expect(equal).toContain('not physical attestation')
    expect(equal).toContain('A separate identity observation cannot bind this capture')
    const mismatch = renderToStaticMarkup(<CapturedSourceBinding binding={{ ...match, state: 'mismatch', reason: 'captured-identifiers-differ' }} />)
    expect(mismatch).toContain('may describe another router')
    expect(renderToStaticMarkup(<CapturedSourceBinding />)).toContain('Captured source identity is unknown')
  })
})
