import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { DAPCatalogSummary } from './DAPCatalogSummary'

describe('DAP catalog coverage display', () => {
  it('keeps unavailable catalog separate from an observed empty catalog', () => {
    const absent = renderToStaticMarkup(<DAPCatalogSummary devices={[]} available={false} anon={null} />)
    expect(absent).toContain('catalog unavailable')
    expect(absent).not.toContain('0 catalog devices')
    const empty = renderToStaticMarkup(<DAPCatalogSummary devices={[]} available anon={null} />)
    expect(empty).toContain('0 catalog devices')
    expect(empty).toContain('>— ')
    expect(empty).toContain('0 contributing devices')
    expect(empty).not.toContain('All devices protected')
  })
})
