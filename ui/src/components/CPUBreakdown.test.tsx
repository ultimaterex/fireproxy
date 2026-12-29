import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import { CPUBreakdown } from './CPUBreakdown'
import type { CPU } from '@/lib/types'
it('shows reported agent categories and keeps invalid values unknown', () => {
 const html = renderToStaticMarkup(<CPUBreakdown source="agent" cpu={{ user: 10, sys: 20, idle: 65, softirq: 5 }} />)
 expect(html).toContain('Software interrupt')
 expect(html).toContain('5.0%')
 expect(html).toContain('may not sum to 100%')
 const partial = renderToStaticMarkup(<CPUBreakdown source="agent" cpu={{ user: 10, sys: -1, idle: NaN, softirq: 5 } as CPU} />)
 expect(partial).toContain('Unknown')
 expect(partial).not.toContain('-1.0%')
})
it('does not infer missing control-init fields or old-server provenance', () => {
 expect(renderToStaticMarkup(<CPUBreakdown source="fw-app-init" cpu={{ user: 1, sys: 1, idle: 98, softirq: 0 }} />)).toBe('')
 expect(renderToStaticMarkup(<CPUBreakdown cpu={{ user: 1, sys: 1, idle: 98, softirq: 0 }} />)).toBe('')
})
