import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { ScanScopeEditor } from './ScanScopeEditor'
describe('explicit scan selection controls', () => {
  it('requires loading and does not imply disabling all scans or fixed recipients', () => {
    const html = renderToStaticMarkup(<ScanScopeEditor anon={null} />)
    expect(html).toContain('Load scan selection'); expect(html).toContain('No scan selection observations loaded')
    expect(html).toContain('Scheduled scans may run when due')
    expect(html).not.toContain('Apply scan selection')
  })
  it('unmounts selection controls in anonymity mode', () => {
    const html = renderToStaticMarkup(<ScanScopeEditor anon={createAnon('synthetic-scope')} />)
    expect(html).toContain('unavailable in anonymity mode'); expect(html).not.toContain('Load scan selection')
  })
})
