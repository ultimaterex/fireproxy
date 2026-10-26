import type { Tab } from '@/lib/types'
import type { FlowSelection } from '@/lib/flows'
import type { ProtectionScopeSelection, ProtectionService } from '@/lib/protection-scopes'

export type WirelessMode = 'radios' | 'networks' | 'clients'

export type NavFrame =
  | { kind: 'tab'; tab: Tab }
  | { kind: 'settings-module'; module: 'unifi-sync'; label: string }
  | { kind: 'alarm'; aid: number; label: string; source?: 'retained' }
  | { kind: 'alarm-archive'; label: string }
  | { kind: 'archived-alarm'; aid: number; label: string; source?: 'retained' }
  | { kind: 'scan-result'; id: string; label: string }
  | { kind: 'usage'; label: string }
  | { kind: 'usage-plan'; label: string }
  | { kind: 'queue-create'; label: string }
  | { kind: 'queue-rule'; id: string; label: string }
  | { kind: 'dns-create'; label: string }
  | { kind: 'dns-record'; id: string; label: string }
  | { kind: 'protection-scopes'; service: ProtectionService; label: string }
  | { kind: 'region-controls'; label: string }
  | { kind: 'category-controls'; label: string }
  | { kind: 'app-block-create'; label: string }
  | { kind: 'category-rule'; id: string; label: string }
  | { kind: 'category-config'; id: string; label: string }
  | ({ kind: 'protection-scope'; label: string } & ProtectionScopeSelection)
  | { kind: 'network-detail'; section: 'services' | 'ddns' | 'queue' | 'doh-resolvers' | 'queue-editor' | 'safe-search-editor' | 'adblock-editor' | 'ddns-editor' | 'dns-records'; label: string }
  | { kind: 'upstream-event'; id: string; source: 'system' | 'activity'; begin: number; end: number; label: string }
  | ({ kind: 'flow'; label: string } & FlowSelection)
  | { kind: 'lan'; uuid: string; label: string }
  | { kind: 'group'; id: string; label: string; tagType?: 'group' | 'user' | 'device' }
  | { kind: 'ports'; macs: string[]; label: string }
  | { kind: 'ap'; mac: string; label: string }
  | { kind: 'ssid'; key: string; label: string }
  | { kind: 'device'; mac: string; label: string }
  | { kind: 'device-flows'; mac: string; label: string }
  | { kind: 'region'; cc: string; label: string }
  | { kind: 'topo-switch'; mac: string; label: string }
  | { kind: 'topo-port'; mac: string; port: string; label: string }
  | { kind: 'topo-box'; label: string }
  | { kind: 'topo-gold'; n: number; label: string }

export function tabOf(stack: NavFrame[]): Tab {
  const root = stack[0]
  return root?.kind === 'tab' ? root.tab : 'metrics'
}

export function pushFrame(stack: NavFrame[], frame: NavFrame): NavFrame[] {
  return [...stack, frame]
}

export function popTo(stack: NavFrame[], index: number): NavFrame[] {
  if (index < 0) return stack.slice(0, 1)
  return stack.slice(0, index + 1)
}

export function resetTab(tab: Tab): NavFrame[] {
  return [{ kind: 'tab', tab }]
}

export function findLast<T extends NavFrame['kind']>(
  stack: NavFrame[],
  kind: T,
): Extract<NavFrame, { kind: T }> | undefined {
  for (let i = stack.length - 1; i >= 0; i--) {
    const f = stack[i]
    if (f.kind === kind) return f as Extract<NavFrame, { kind: T }>
  }
  return undefined
}

export function crumbLabel(f: NavFrame, tabLabel: (t: Tab) => string): string {
  switch (f.kind) {
    case 'tab':
      return tabLabel(f.tab)
    case 'alarm':
    case 'alarm-archive':
    case 'archived-alarm':
    case 'scan-result':
    case 'usage':
    case 'usage-plan':
    case 'queue-create':
    case 'queue-rule':
    case 'dns-create':
    case 'dns-record':
    case 'protection-scopes':
    case 'region-controls':
    case 'app-block-create':
    case 'category-controls':
    case 'category-config':
    case 'category-rule':
    case 'protection-scope':
    case 'network-detail':
    case 'upstream-event':
    case 'flow':
    case 'settings-module':
    case 'lan':
    case 'group':
    case 'ports':
    case 'ap':
    case 'ssid':
    case 'device':
    case 'device-flows':
    case 'region':
    case 'topo-switch':
    case 'topo-port':
    case 'topo-box':
    case 'topo-gold':
      return f.label
  }
}
