import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { MSPAlarmCapture } from './MSPAlarmCapture'
describe('MSP source disclosure', () => {
  it('offers only explicit bounded capture and does not claim retention or review coverage', () => {
    const html = renderToStaticMarkup(<MSPAlarmCapture />)
    for (const text of ['Capture MSP alarms', 'No request runs until you capture', 'currently paired box', 'not an immutable snapshot', 'Review status', '10,000 rows']) expect(html).toContain(text)
    expect(html).not.toContain('Ignore all')
    expect(html).not.toContain('No alarms found')
  })
})
