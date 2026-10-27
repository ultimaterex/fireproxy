import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { StoredScanTaskCoverage, StoredScanTaskInventory } from './StoredScanTaskInventory'
import { createAnon } from '@/lib/anonymity'
import type { StoredScanSnapshot } from '@/lib/stored-scan-tasks'
const snapshot: StoredScanSnapshot = { source: 'agent_redis_stored_tasks', coverage: 'all_stored_task_metadata', captured_at: 1700000000000, exists: false, tasks_present: false, source_bytes: 0, overflow: false, tasks: [], invalid_tasks: 0, omitted: 0, tasks_complete: false, status_present: false, invalid_metadata: 0 }
describe('stored task source presentation', () => {
  it('does not acquire tasks automatically or offer operational controls', () => {
    const html = renderToStaticMarkup(<StoredScanTaskInventory anon={null} />)
    expect(html).toContain('No stored task capture requested')
    expect(html).toContain('Capture stored task metadata')
    expect(html).not.toContain('Stop all')
  })
  it('omits identities and capture controls in anonymity mode', () => {
    const html = renderToStaticMarkup(<StoredScanTaskInventory anon={createAnon('synthetic-stored-task')} />)
    expect(html).toContain('hidden in anonymity mode')
    expect(html).not.toContain('Capture stored task metadata')
  })
  it('qualifies missing and overflowing metadata without claiming no active jobs', () => {
    const missing = renderToStaticMarkup(<StoredScanTaskCoverage snapshot={snapshot} timeZone="UTC" />)
    expect(missing).toContain('missing data does not mean no tasks')
    const overflow = renderToStaticMarkup(<StoredScanTaskCoverage snapshot={{ ...snapshot, exists: true, tasks_present: true, overflow: true, source_bytes: 2097153 }} timeZone="UTC" />)
    expect(overflow).toContain('task inventory is unknown')
    for (const text of ['process liveness', 'complete task history', 'successful global cancellation', 'paired-controller identity']) expect(missing).toContain(text)
  })
})
