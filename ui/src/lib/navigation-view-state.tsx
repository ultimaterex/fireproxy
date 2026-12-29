import { createContext, useCallback, useContext, useRef, useState, type Dispatch, type SetStateAction } from 'react'

export type NavigationViewState = Map<string, unknown>
export const NavigationViewStateContext = createContext<NavigationViewState | null>(null)

function matchesInitial(key: string, value: unknown, initial: unknown): boolean {
  if (initial === null) return value === null || (key === 'topology.selectedGoldPort'
    ? typeof value === 'number' && Number.isInteger(value) && value > 0
    : typeof value === 'string')
  if (initial instanceof Set) return value instanceof Set && [...value].every((item) => typeof item === 'string')
  if (typeof initial !== 'object') return typeof value === typeof initial
  if (!value || typeof value !== 'object' || Array.isArray(value) || value instanceof Set || value instanceof Map) return false
  if ('key' in initial && 'dir' in initial) {
    const sort = value as { key?: unknown; dir?: unknown }
    return typeof sort.key === 'string' && (sort.dir === 'asc' || sort.dir === 'desc')
  }
  return Object.values(value).every((item) => typeof item === 'boolean')
}

// Keep view preferences while a detail replaces its originating list. Transient
// menus and mutation state deliberately continue to use ordinary component state.
export function useNavigationViewState<T>(key: string, initial: T | (() => T)): [T, Dispatch<SetStateAction<T>>] {
  const cache = useContext(NavigationViewStateContext)
  const [value, setValue] = useState<T>(() => {
    const fallback = typeof initial === 'function' ? (initial as () => T)() : initial
    const stored = cache?.get(key)
    return cache?.has(key) && matchesInitial(key, stored, fallback) ? stored as T : fallback
  })
  const current = useRef(value)
  const update: Dispatch<SetStateAction<T>> = useCallback((action) => {
    // Resolve outside React's updater so caching is not a render-time side effect.
    const previous = current.current
    const next = typeof action === 'function' ? (action as (value: T) => T)(previous) : action
    cache?.set(key, next)
    current.current = next
    setValue(next)
  }, [cache, key])
  return [value, update]
}
