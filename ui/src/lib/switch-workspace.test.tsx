import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { SwitchWorkspace } from '@/components/SwitchWorkspace'
import type { Switch } from './types'
import { workspaceClients, workspacePorts } from './switch-workspace'

const sample = (): Switch => ({ mac: '02:00:00:00:00:01', healthy: true, clients: ['02:00:00:00:00:AA', '02:00:00:00:00:aa', '02:00:00:00:00:BB'], ports: [{ id: '10', up: true, speed_mbps: 10000, clients: ['02:00:00:00:00:aa'] }, { id: '2', up: false, clients: [] }] })

describe('reported switch workspace', () => {
  it('uses actual port inventory and never infers uplink from speed', () => {
    const sw = sample()
    expect(workspacePorts(sw).map((p) => p.id)).toEqual(['2', '10'])
    expect(sw.ports![0].id).toBe('10')
    const html = renderToStaticMarkup(<SwitchWorkspace sw={sw} model="Synthetic switch" devices={[]} onPortDetails={() => {}} onOpenClients={() => {}} />)
    expect(html).toContain('Port 10, up')
    expect(html).not.toContain('Port 10, up, uplink')
    expect(html).not.toContain('Port 1,')
    expect(html).toContain('Unidentified device')
  })

  it('keeps inventory counts and per-port observations distinct', () => {
    const sw = sample()
    expect(workspaceClients(sw, '').rows).toHaveLength(2)
    expect(workspaceClients(sw, '10').rows).toHaveLength(1)
    expect(workspaceClients(sw, '2')).toMatchObject({ supported: true, rows: [] })
    delete sw.ports![1].clients
    expect(workspaceClients(sw, '2').supported).toBe(false)
    sw.capabilities = { clients: true, port_clients: false }
    expect(workspaceClients(sw, '10').supported).toBe(false)
    expect(workspaceClients(sw, '').supported).toBe(true)
  })

  it('bounds capacity bars while retaining over-capacity counts', () => {
    const sw = { ...sample(), acl: { used: 1585, max: 1024, control: 100, tracking: 1485 } }
    const html = renderToStaticMarkup(<SwitchWorkspace sw={sw} model="Synthetic switch" devices={[]} onPortDetails={() => {}} onOpenClients={() => {}} />)
    expect(html).toContain('1,585')
    expect(html).toContain('1,024')
    expect(html).toContain('Over reported ACL capacity')
    expect(html).toContain('width:100%')
  })
})
