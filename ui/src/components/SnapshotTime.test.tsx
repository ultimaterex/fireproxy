import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import { SnapshotTime } from './SnapshotTime'
const at = '2026-10-25T01:00:00Z'
it('uses the explicit box calendar and names UTC fallback', () => {
  const box = renderToStaticMarkup(<SnapshotTime at={at} timeZone="America/Buenos_Aires" anonymous={false} />)
  expect(box).toContain('Oct 24, 2026')
  expect(box).toContain('America/Buenos_Aires')
  for (const timeZone of [undefined, 'invalid-zone']) {
    const html = renderToStaticMarkup(<SnapshotTime at={at} timeZone={timeZone} anonymous={false} />)
    expect(html).toContain('Oct 25, 2026')
    expect(html).toContain('UTC')
  }
})
it('does not leave private timestamps in anonymous text or attributes', () => {
  const html = renderToStaticMarkup(<SnapshotTime at={at} timeZone="America/Buenos_Aires" anonymous />)
  expect(html).toContain('Snapshot time hidden')
  expect(html).not.toContain(at)
  expect(html).not.toContain('datetime')
  expect(html).not.toContain('America/Buenos_Aires')
  expect(renderToStaticMarkup(<SnapshotTime at="invalid" anonymous={false} />)).toContain('Snapshot time unavailable')
})
