import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ScanScheduleEditor } from './ScanScheduleEditor'
import { createAnon } from '@/lib/anonymity'
describe('scan schedule entry', () => {
  it('offers explicit loading without activating the runtime or editing absent observations', () => {
    const html = renderToStaticMarkup(<ScanScheduleEditor anon={null} />)
    expect(html).toContain('Load scan schedule')
    expect(html).toContain('issues no manual scan command or setting change')
    expect(html).toContain('Scheduled scans may run when due')
    expect(html).toContain('attempt authentication with known credentials')
    expect(html).not.toContain('Apply weekly scan schedule')
  })
  it('unmounts schedule controls in anonymity mode', () => {
    const html = renderToStaticMarkup(<ScanScheduleEditor anon={createAnon('synthetic-scan-schedule')} />)
    expect(html).toContain('unavailable in anonymity mode')
    expect(html).not.toContain('Load scan schedule')
  })
})
