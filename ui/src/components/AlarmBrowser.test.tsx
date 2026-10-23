import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { AlarmBrowser } from './AlarmBrowser'
import { NavigationViewStateContext } from '@/lib/navigation-view-state'

const alarms = Array.from({ length: 45 }, (_, aid) => ({ aid, type: aid === 0 ? 'MALWARE' : 'NEW_DEVICE', timestamp: (Date.parse('2026-01-01T12:00:00Z') + aid * 86400000) / 1000 }))
function render(day = '') {
  return renderToStaticMarkup(<NavigationViewStateContext value={new Map([['alarms.day', day]])}><AlarmBrowser alarms={[...alarms, { aid: 99 }]} activeCount={46} onOpen={() => {}} timeZone="UTC" /></NavigationViewStateContext>)
}
describe('alarm summary and list counts', () => {
  it('renders all loaded dates in an internally scrolling chart and accounts for undated alarms', () => {
    const html = render()
    expect(html.match(/loaded alarms" title=/g)).toHaveLength(45)
    expect(html).toContain('overflow-x-auto')
    expect(html).toContain('data-alarm-total="">46</span>')
    expect(html).toContain('1 without a recorded date')
    expect(html).toContain('included in the total and list, outside the chart')
  })
  it('makes headline, type breakdown and paginated list follow the selected day', () => {
    const html = render('2026-01-01')
    expect(html).toContain('data-alarm-total="">1</span>')
    expect(html).toContain('of 1</span>')
    expect(html).toContain('Security activity <span')
    expect(html).not.toContain('New device <span')
    expect(html).not.toContain('without a recorded date')
    expect(html).toContain('aria-pressed="true"')
  })
})
