import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { isACLMatchView } from '@/lib/acl-match'
import { ACLMatchQuery, ACLMatchResult } from './ACLMatchQuery'

const view = { source: 'router_acl_match' as const, coverage: 'bounded' as const, read_at: '2026-10-26T12:00:00Z', matched_rule: null, limitations: ['bounded'] }
describe('reported ACL match', () => {
  it('requires an explicit complete tuple and labels hypothetical non-probing behavior', () => {
    const html = renderToStaticMarkup(<ACLMatchQuery mac="02:00:00:00:00:01" />)
    for (const text of ['Device port', 'Destination port', 'Direction relative to device', 'Protocol', 'No traffic is sent', 'disabled']) expect(html).toContain(text)
    expect(html).not.toContain('02:00:00:00:00:01')
  })
  it('never interprets missing matches as permission and separates reported action from enforcement', () => {
    const html = renderToStaticMarkup(<ACLMatchResult view={view} timeZone="UTC" />)
    expect(html).toContain('does not mean the connection is allowed')
    expect(html).toContain('source read failures can omit matches')
    const matched = renderToStaticMarkup(<ACLMatchResult view={{ ...view, matched_rule: { id: '42', type: 'ip', action: 'allow' } }} />)
    expect(matched).toContain('configured action: allow')
    expect(matched).toContain('does not verify observed enforcement')
  })
  it('rejects missing/null-shape/unknown action responses instead of treating them as no-match', () => {
    expect(isACLMatchView(view)).toBe(true)
    for (const invalid of [{ ...view, matched_rule: undefined }, { ...view, read_at: 'bad' }, { ...view, coverage: 'complete' }, { ...view, matched_rule: { id: '42', type: 'ip', action: 'route' } }]) expect(isACLMatchView(invalid)).toBe(false)
  })
})
