import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { Card, CardHeader, CardTitle, CardContent } from './card'

describe('card section semantics', () => {
  it('exposes visible section titles as headings while retaining styling and anchors', () => {
    const html = renderToStaticMarkup(<Card><CardHeader><CardTitle id="dns-section" className="text-sm">DNS</CardTitle></CardHeader><CardContent aria-labelledby="dns-section">Reported settings</CardContent></Card>)
    expect(html).toContain('<h2 data-slot="card-title"')
    expect(html).toContain('id="dns-section"')
    expect(html).toContain('font-semibold text-sm')
    expect(html).toContain('aria-labelledby="dns-section"')
    expect(html).toContain('>DNS</h2>')
  })
})
