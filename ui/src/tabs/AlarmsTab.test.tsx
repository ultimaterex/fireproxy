import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { AlarmReadStatus } from './AlarmsTab'

describe('alarm acquisition state', () => {
  it('keeps unavailable and failed reads distinct from zero alarms', () => {
    for (const state of [{ failed: true, unsupported: false }, { failed: false, unsupported: true }]) {
      const html = renderToStaticMarkup(<AlarmReadStatus busy={false} hasView={false} {...state} />)
      expect(html).toContain('active alarm count is unknown')
      expect(html).not.toContain('No alarms')
      expect(html).toContain('role="status"')
    }
  })
  it('identifies retained data during refresh, failure and loss of support', () => {
    for (const state of [{ busy: true, failed: false, unsupported: false }, { busy: false, failed: true, unsupported: false }, { busy: false, failed: false, unsupported: true }]) {
      expect(renderToStaticMarkup(<AlarmReadStatus hasView {...state} />).toLowerCase()).toContain('showing the previous response')
    }
  })
  it('adds no error to a successful read or initial pending state', () => {
    expect(renderToStaticMarkup(<AlarmReadStatus hasView busy={false} failed={false} unsupported={false} />)).toBe('')
    expect(renderToStaticMarkup(<AlarmReadStatus hasView={false} busy failed={false} unsupported={false} />)).toBe('')
  })
})
