import type { DAP, Device } from './types'

const countKeys = ['trusted', 'learned', 'blocked'] as const
export function reportedDAPCounts(dap: DAP) {
  return countKeys.map(key => ({ key, value: dap.count_coverage?.[key] === true && Number.isSafeInteger(dap[key]) && dap[key] >= 0 ? dap[key] : undefined }))
}
export function dapCatalogSummary(devices: Device[]) {
  const states = new Map<string | null, number>()
  const totals = countKeys.map(key => ({ key, value: undefined as number | undefined, contributing: 0 }))
  for (const device of devices) {
    const state = device.dap?.status?.trim() || null
    states.set(state, (states.get(state) ?? 0) + 1)
    if (!device.dap) continue
    const counts = reportedDAPCounts(device.dap)
    for (const total of totals) {
      const count = counts.find(count => count.key === total.key)?.value
      if (count != null) { total.value = (total.value ?? 0) + count; total.contributing++ }
    }
  }
  for (const total of totals) if (total.value != null && !Number.isSafeInteger(total.value)) total.value = undefined
  return { states: [...states].map(([state, count]) => ({ state, count })).sort((a, b) => (a.state || '').localeCompare(b.state || '')), totals }
}
