import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createAnon } from '@/lib/anonymity'
import { ScanPolicyControls } from './ScanPolicyControls'

describe('scan policy controls', () => {
  it('requires an explicit load before allowing a change', () => {
    const html = renderToStaticMarkup(<ScanPolicyControls anon={null} />)
    expect(html).toContain('Load scan policies')
    expect(html).not.toContain('Apply reviewed change')
    expect(html).toContain('Loading makes no changes')
  })
  it('removes controls in anonymity mode', () => {
    const html = renderToStaticMarkup(<ScanPolicyControls anon={createAnon('synthetic')} />)
    expect(html).toContain('unavailable in anonymity mode')
    expect(html).not.toContain('Load scan policies')
  })
})
