import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { SwitchWorkspace } from './SwitchWorkspace'
import { NavigationViewStateContext } from '@/lib/navigation-view-state'
import type { Switch } from '@/lib/types'

const base: Switch = { mac: '02:00:00:00:00:20', name: 'Synthetic switch', healthy: true, ports: [{ id: '1', up: true }] }
function render(sw: Switch, port = '') {
  return renderToStaticMarkup(<NavigationViewStateContext.Provider value={new Map([[`switch.${sw.mac}.port`, port]])}><SwitchWorkspace sw={sw} model="Synthetic model" devices={[]} onPortDetails={() => {}} onOpenClients={() => {}} /></NavigationViewStateContext.Provider>)
}
describe('reported switch client coverage', () => {
  it('does not infer active or down links from association-only identities', () => {
    const html = render({ ...base, ports: [{ id: '9', up: true, link_unknown: true, association_only: true }] }, '9')
    expect(html).toContain('Port 9, link unknown')
    expect(html).toContain('Link unknown')
    expect(html).toContain('physical inventory and link state are unverified')
    expect(html).not.toContain('Port 9, up')
    expect(html).not.toContain('Port 9, down')
  })
  it('distinguishes unknown node observations from a reported empty association list', () => {
    const unknown = render({ ...base, clients: null })
    expect(unknown).toContain('Client inventory unavailable.')
    expect(unknown).not.toContain('No clients reported.')
    const empty = render({ ...base, clients: [] })
    expect(empty).toContain('No clients reported.')
    expect(empty).not.toContain('Client inventory unavailable.')
    expect(empty).toContain('does not establish direct attachment')
  })
  it('does not substitute a node list for an unavailable selected-port observation', () => {
    const unknown = render({ ...base, clients: ['02:00:00:00:00:01'], ports: [{ id: '1', up: true, clients: null }] }, '1')
    expect(unknown).toContain('Client inventory unavailable.')
    expect(unknown).not.toContain('02:00:00:00:00:01')
    const empty = render({ ...base, clients: ['02:00:00:00:00:01'], ports: [{ id: '1', up: true, clients: [] }] }, '1')
    expect(empty).toContain('No clients reported.')
    expect(empty).not.toContain('02:00:00:00:00:01')
  })
})
