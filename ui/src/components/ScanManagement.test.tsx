import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ScanManagement } from './ScanManagement'
import { createAnon } from '@/lib/anonymity'
describe('scan controls entry', () => {
  it('offers explicit loading and describes authentication attempts before any operation', () => {
    const html = renderToStaticMarkup(<ScanManagement anon={null} />)
    expect(html).toContain('Load scan controls')
    expect(html).toContain('attempt authentication with known credentials')
    expect(html).toContain('No scan controls loaded; no scan operation requested')
    expect(html).not.toContain('Start reviewed scan')
  })
  it('omits all target controls in anonymity mode', () => {
    const html = renderToStaticMarkup(<ScanManagement anon={createAnon('synthetic-scan-controls')} />)
    expect(html).toContain('unavailable in anonymity mode')
    expect(html).not.toContain('Load scan controls')
    expect(html).not.toContain('Scan target device')
  })
})
