import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { Anon } from '@/lib/anonymity'
import { ArchiveMembership } from './ArchiveMembership'
describe('archive membership privacy', () => {
  it('hides capture controls when anonymity is active', () => {
    const html = renderToStaticMarkup(<ArchiveMembership anon={{} as Anon} />)
    expect(html).toContain('hidden in anonymity mode')
    expect(html).not.toContain('Capture archive scores')
  })
})
