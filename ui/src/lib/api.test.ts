import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api, AUTH_EVENT } from './api'

describe('api', () => {
  beforeEach(() => {
    vi.stubGlobal('window', new EventTarget())
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('sends credentials: include', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response('ok', { status: 200 }))
    await api('/v1/health')
    expect(fetch).toHaveBeenCalledWith(
      '/v1/health',
      expect.objectContaining({ credentials: 'include' }),
    )
  })

  it('dispatches fireproxy-auth on 401', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response('no', { status: 401 }))
    const spy = vi.fn()
    window.addEventListener(AUTH_EVENT, spy)
    await api('/v1/devices')
    expect(spy).toHaveBeenCalledTimes(1)
    window.removeEventListener(AUTH_EVENT, spy)
  })

  it('does not dispatch for login 401', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response('no', { status: 401 }))
    const spy = vi.fn()
    window.addEventListener(AUTH_EVENT, spy)
    await api('/v1/auth/login', { method: 'POST' })
    expect(spy).not.toHaveBeenCalled()
    window.removeEventListener(AUTH_EVENT, spy)
  })

  it('does not dispatch for login-options 401', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response('no', { status: 401 }))
    const spy = vi.fn()
    window.addEventListener(AUTH_EVENT, spy)
    await api('/v1/auth/login-options')
    expect(spy).not.toHaveBeenCalled()
    window.removeEventListener(AUTH_EVENT, spy)
  })
})

afterEach(() => vi.unstubAllGlobals())

it('does not dispatch authentication for a superseded 401 even when fetch ignores abort', async () => {
  let release!: (response: Response) => void
  const dispatch = vi.fn()
  vi.stubGlobal('window', { dispatchEvent: dispatch })
  vi.stubGlobal('CustomEvent', class { type: string; constructor(type: string) { this.type = type } })
  vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(resolve => { release = resolve })))
  const controller = new AbortController()
  const pending = api('/v1/fw-app/access', { signal: controller.signal })
  controller.abort()
  release(new Response(null, { status: 401 }))
  expect((await pending).status).toBe(401)
  expect(dispatch).not.toHaveBeenCalled()
})

it('still dispatches for a current unauthorized response, except login', async () => {
  const dispatch = vi.fn()
  vi.stubGlobal('window', { dispatchEvent: dispatch })
  vi.stubGlobal('CustomEvent', class { type: string; constructor(type: string) { this.type = type } })
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 401 })))
  await api('/v1/fw-app/access', { signal: new AbortController().signal })
  expect(dispatch).toHaveBeenCalledTimes(1)
  expect(dispatch.mock.calls[0][0].type).toBe(AUTH_EVENT)
  await api('/v1/auth/login')
  expect(dispatch).toHaveBeenCalledTimes(1)
})
