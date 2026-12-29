import { useLayoutEffect, useRef } from 'react'
import type { NavFrame } from './nav'

export function navigationKey(stack: NavFrame[]): string {
  // Display names can change without changing the destination.
  return JSON.stringify(stack.map(({ label: _label, ...identity }: NavFrame & { label?: string }) => identity))
}

export function isNavigationReturn(previous: NavFrame[], next: NavFrame[]): boolean {
  return next.length < previous.length && navigationKey(previous.slice(0, next.length)) === navigationKey(next)
}

type Position = { x: number; y: number; contentX: number; contentY: number }
const top: Position = { x: 0, y: 0, contentX: 0, contentY: 0 }
const STORAGE_KEY = 'fp-navigation-scroll-v1'
const SCROLL_KEYS = ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'PageUp', 'PageDown', 'Home', 'End', ' ']

function loadPositions(): Map<string, Position> {
  try {
    const data: unknown = JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? '[]')
    if (!Array.isArray(data)) return new Map()
    return new Map(data.filter((entry): entry is [string, Position] => {
      if (!Array.isArray(entry) || entry.length !== 2 || typeof entry[0] !== 'string') return false
      const value = entry[1] as Partial<Position> | null
      return !!value && ['x', 'y', 'contentX', 'contentY'].every((field) => {
        const number = value[field as keyof Position]
        return typeof number === 'number' && Number.isFinite(number) && number >= 0
      })
    }))
  } catch {
    return new Map()
  }
}

export function useNavigationScroll(stack: NavFrame[], enabled: boolean) {
  const contentRef = useRef<HTMLDivElement>(null)
  const previous = useRef(stack)
  const position = useRef<Position>({ ...top })
  const positions = useRef<Map<string, Position> | null>(null)
  const initialized = useRef(false)
  const initialRestoreCancelled = useRef(false)
  const pendingRestore = useRef<{ key: string; target: Position } | null>(null)
  const key = navigationKey(stack)

  useLayoutEffect(() => {
    if (enabled) return
    const cancelInitialRestore = () => {
      initialRestoreCancelled.current = true
      pendingRestore.current = null
    }
    const cancelForKey = (event: KeyboardEvent) => {
      if (SCROLL_KEYS.includes(event.key)) cancelInitialRestore()
    }
    window.addEventListener('wheel', cancelInitialRestore, { passive: true, capture: true })
    window.addEventListener('touchstart', cancelInitialRestore, { passive: true, capture: true })
    document.addEventListener('pointerdown', cancelInitialRestore, true)
    document.addEventListener('keydown', cancelForKey, true)
    return () => {
      window.removeEventListener('wheel', cancelInitialRestore, true)
      window.removeEventListener('touchstart', cancelInitialRestore, true)
      document.removeEventListener('pointerdown', cancelInitialRestore, true)
      document.removeEventListener('keydown', cancelForKey, true)
    }
  }, [enabled])

  useLayoutEffect(() => {
    if (!enabled) return
    const saved = positions.current ?? loadPositions()
    positions.current = saved
    const content = contentRef.current
    const read = (): Position => ({
      x: window.scrollX,
      y: window.scrollY,
      contentX: content?.scrollLeft ?? 0,
      contentY: content?.scrollTop ?? 0,
    })
    const persist = () => {
      saved.set(key, { ...position.current })
      try { sessionStorage.setItem(STORAGE_KEY, JSON.stringify([...saved])) } catch { /* storage unavailable */ }
    }

    const old = previous.current
    const oldKey = navigationKey(old)
    let target: Position | undefined
    if (!initialized.current) {
      initialized.current = true
      target = initialRestoreCancelled.current ? undefined : saved.get(key)
      position.current = { ...(target ?? read()) }
    } else if (oldKey !== key || (old !== stack && stack.length === 1)) {
      saved.set(oldKey, { ...position.current })
      const returning = isNavigationReturn(old, stack)
      target = returning ? saved.get(key) ?? top : top
      // A new root is a fresh visit, including reselecting the current tab.
      if (stack.length === 1 && !returning) saved.clear()
      position.current = { ...target }
    }
    if (!target && pendingRestore.current?.key === key) target = pendingRestore.current.target
    if (target) pendingRestore.current = { key, target }
    previous.current = stack

    let restoring = !!target
    let frame = 0
    let attempts = 0
    let deadline: ReturnType<typeof setTimeout> | undefined
    let observer: ResizeObserver | undefined
    const stopRestoring = () => {
      restoring = false
      cancelAnimationFrame(frame)
      clearTimeout(deadline)
      observer?.disconnect()
    }
    const capture = () => {
      // A short/loading document must not overwrite the intended reload position.
      if (!restoring) position.current = read()
    }
    const restore = () => {
      if (!restoring || !target) return
      window.scrollTo({ left: target.x, top: target.y, behavior: 'instant' })
      content?.scrollTo({ left: target.contentX, top: target.contentY, behavior: 'instant' })
      const actual = read()
      if ((Object.keys(target) as (keyof Position)[]).every((field) => Math.abs(actual[field] - target![field]) <= 1)) {
        stopRestoring()
        pendingRestore.current = null
        position.current = actual
      }
    }
    const scheduleRestore = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        restore()
        if (restoring && ++attempts < 12) scheduleRestore()
      })
    }
    if (restoring) {
      restore()
      if (restoring) {
        // Details can arrive after the shell. Observe their size instead of
        // repeatedly scrolling on the application's background data refreshes.
        observer = new ResizeObserver(scheduleRestore)
        observer.observe(document.body)
        if (content) {
          observer.observe(content)
          for (const child of content.children) observer.observe(child)
        }
        scheduleRestore()
        deadline = setTimeout(() => {
          stopRestoring()
          pendingRestore.current = null
          position.current = read()
        }, 8000)
      }
    }
    const cancelForUser = () => {
      pendingRestore.current = null
      stopRestoring()
      position.current = read()
    }
    const beforeClick = () => {
      // Capture before React removes the outgoing view and clamps its scroll.
      if (!restoring) position.current = read()
    }
    const beforeKey = (event: KeyboardEvent) => {
      if (SCROLL_KEYS.includes(event.key)) cancelForUser()
      else beforeClick()
    }
    const oldRestoration = window.history.scrollRestoration
    window.history.scrollRestoration = 'manual'
    window.addEventListener('scroll', capture, { passive: true })
    content?.addEventListener('scroll', capture, { passive: true })
    window.addEventListener('wheel', cancelForUser, { passive: true, capture: true })
    window.addEventListener('touchstart', cancelForUser, { passive: true, capture: true })
    document.addEventListener('pointerdown', cancelForUser, true)
    document.addEventListener('click', beforeClick, true)
    document.addEventListener('keydown', beforeKey, true)
    window.addEventListener('pagehide', persist)
    return () => {
      // Persist the last captured value, not a potentially clamped outgoing DOM.
      persist()
      stopRestoring()
      window.history.scrollRestoration = oldRestoration
      window.removeEventListener('scroll', capture)
      content?.removeEventListener('scroll', capture)
      window.removeEventListener('wheel', cancelForUser, true)
      window.removeEventListener('touchstart', cancelForUser, true)
      document.removeEventListener('pointerdown', cancelForUser, true)
      document.removeEventListener('click', beforeClick, true)
      document.removeEventListener('keydown', beforeKey, true)
      window.removeEventListener('pagehide', persist)
    }
  }, [stack, key, enabled])

  return { contentRef, key }
}
