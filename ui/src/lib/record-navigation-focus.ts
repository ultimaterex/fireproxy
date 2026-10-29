import { useEffect, useRef } from 'react'
import { useNavigationViewState } from './navigation-view-state'

// A detail replaces its list. Remember the originating row without storing DOM
// nodes in the persistent session, and avoid stealing focus if the reader moves
// elsewhere while a list read is pending.
export function useRecordReturnFocus<T extends HTMLElement>(key: string, enabled: boolean, ready: boolean) {
  const container = useRef<T>(null)
  const [record, remember] = useNavigationViewState(key, '')
  useEffect(() => {
    if (!enabled || !ready || !record) return
    const row = [...(container.current?.querySelectorAll<HTMLButtonElement>('button[data-record-focus]') ?? [])].find(button => button.dataset.recordFocus === record)
    if (row && (document.activeElement === document.body || document.activeElement === document.documentElement)) row.focus({ preventScroll: true })
    remember('')
  }, [enabled, ready, record, remember])
  return { container, remember, record }
}

export function useRecordHeadingFocus(record: string | undefined) {
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    if (record && (document.activeElement === document.body || document.activeElement === document.documentElement)) heading.current?.focus({ preventScroll: true })
  }, [record])
  return heading
}
