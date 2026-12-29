import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { RetainedAlarmCapture, RetainedAlarmCoverage } from './RetainedAlarmCapture'
import { createAnon } from '@/lib/anonymity'
import type { RetainedAlarms } from '@/lib/retained-alarms'

const captured: RetainedAlarms = { state: 'archived', alarms: [{ aid: 42 }], inventory_rows: 1, response_rows: 1, missing: 0, unexpected: 0, omitted: 0, complete: true, membership_changed: false, limit: 2000, read_at: '2026-10-26T12:00:00Z' }
describe('retained capture presentation', () => {
  it('offers acquisition explicitly and never calls an uncaptured source empty', () => {
    const html = renderToStaticMarkup(<RetainedAlarmCapture state="active" onCaptured={() => {}} anon={null} onOpen={() => {}} />)
    expect(html).toContain('Capture retained alarms')
    expect(html).toContain('No retained capture acquired')
    expect(html).not.toContain('No alarms in this retained inventory')
  })
  it('qualifies complete capture as retained membership, without historical or MSP parity', () => {
    const html = renderToStaticMarkup(<RetainedAlarmCoverage view={captured} anon={null} timeZone="UTC" />)
    expect(html).toContain('All inventoried retained alarms captured')
    expect(html).toContain('not an atomic snapshot or complete historical-period population')
    expect(html).toContain('MSP totals')
  })
  it('shows missing, changing and over-capacity coverage and masks acquisition time', () => {
    const html = renderToStaticMarkup(<RetainedAlarmCoverage view={{ ...captured, complete: false, membership_changed: true, inventory_rows: 2500, missing: 2500, omitted: 2500, alarms: [], response_rows: 0 }} anon={createAnon('synthetic-retained-coverage')} timeZone="UTC" />)
    expect(html).toContain('Incomplete retained capture')
    expect(html).toContain('membership changed')
    expect(html).toContain('No alarm summaries were acquired')
    expect(html).not.toContain('2026-10-26')
  })
})
