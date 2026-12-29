import type { CPU } from '@/lib/types'

// The agent reports these four fields on its own CPU sample. Control-init
// fallback can synthesize missing fields as zero, so it is not shown here.
export function CPUBreakdown({ cpu, source }: { cpu?: CPU; source?: string }) {
  if (source !== 'agent' || !cpu) return null
  const fields = [['User', cpu.user], ['System', cpu.sys], ['Idle', cpu.idle], ['Software interrupt', cpu.softirq]] as const
  const valid = (n: number) => typeof n === 'number' && Number.isFinite(n) && n >= 0 && n <= 100
  if (!fields.some(([, value]) => valid(value))) return null
  return <details className="max-w-full text-xs"><summary className="cursor-pointer py-1">CPU breakdown</summary><dl className="space-y-1 pt-1">{fields.map(([name, value]) => <div key={name} className="flex gap-3"><dt>{name}</dt><dd>{valid(value) ? `${value.toFixed(1)}%` : 'Unknown'}</dd></div>)}</dl><p className="pt-1 text-muted-foreground">Agent CPU sample. Other CPU time categories are not shown; values may not sum to 100%.</p></details>
}
