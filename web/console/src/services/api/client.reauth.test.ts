import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server, setupMswServer } from '@/test/msw'

/**
 * What the axios client does with a 401 (UIX-019, TST-022 case 11), driven
 * through real requests answered by MSW.
 *
 * Regression cover for the cold-start redirect loop: visiting the console
 * logged-out made the URL flicker between / and /login a dozen-plus times.
 * Bootstrap issues the tenant lookup (200) and the session probe (401) in
 * parallel, the interceptor acted on the 401 at once, and a parallel 200 wiped
 * the reload guard. The rules pinned here: nothing navigates until bootstrap has
 * settled; one re-authorization per page; a second 401 on the same page signs
 * the user out instead of reloading again.
 */
setupMswServer()

const GUARD = 'maintainerd.console.reauth-attempted'
const replace = vi.fn()
const reload = vi.fn()
let client: typeof import('./client')

function at(pathname: string) {
  vi.stubGlobal('location', {
    pathname,
    replace,
    reload,
    origin: 'https://console.test',
    href: `https://console.test${pathname}`,
  })
}

const answer = (path: string, status: number) =>
  server.use(http.get(`*/api/v1${path}`, () => HttpResponse.json({ success: status < 400 }, { status })))

// Each test gets a fresh client: its once-per-page and bootstrap flags are module state.
async function freshClient(pathname: string) {
  vi.resetModules()
  at(pathname)
  client = await import('./client')
}

const settle = (authenticated: boolean) => client.setBootstrapSettled(authenticated)
const request = (path: string) => client.get(path).catch(() => undefined)

describe('re-authentication on 401', () => {
  beforeEach(async () => {
    window.sessionStorage.clear()
    replace.mockClear()
    reload.mockClear()
    await freshClient('/dashboard')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('does not navigate while bootstrap is still deciding', async () => {
    answer('/users', 401)
    await request('/users')
    expect(reload).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
  })

  it('reloads once to re-authorize silently, however many requests 401 together', async () => {
    settle(false)
    answer('/users', 401)
    await Promise.all([request('/users'), request('/users'), request('/users')])
    expect(reload).toHaveBeenCalledTimes(1)
    expect(replace).not.toHaveBeenCalled()
    expect(window.sessionStorage.getItem(GUARD)).toBe('/dashboard')
  })

  it('leaves a 401 alone once signing out has started: a reload would cancel the SSO sign-out (UIX-325)', async () => {
    settle(true)
    answer('/users', 401)
    client.stopReauthentication()
    await request('/users')
    expect(reload).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
  })

  it('signs the user out instead of reloading again when the same page 401s after re-authorizing', async () => {
    window.sessionStorage.setItem(GUARD, '/dashboard')
    settle(false)
    answer('/users', 401)
    await request('/users')
    expect(replace).toHaveBeenCalledWith('/login')
    expect(reload).not.toHaveBeenCalled()
    expect(window.sessionStorage.getItem(GUARD)).toBeNull()
  })

  it.each(['/', '/login', '/logout', '/auth/callback', '/setup/tenant'])('stays put on the public route %s', async (route) => {
    await freshClient(route)
    settle(false)
    answer('/users', 401)
    await request('/users')
    expect(reload).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
  })

  it('matches the landing route exactly: a page under it still re-authenticates', async () => {
    await freshClient('/users')
    settle(false)
    answer('/users', 401)
    await request('/users')
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('takes a 401 from the session probe as the verdict, not an expired session', async () => {
    settle(false)
    answer('/account', 401)
    await request('/account')
    expect(reload).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
  })

  it('a successful response in parallel leaves the reload guard alone', async () => {
    window.sessionStorage.setItem(GUARD, '/dashboard')
    answer('/tenant', 200)
    await request('/tenant')
    expect(window.sessionStorage.getItem(GUARD)).toBe('/dashboard')
  })

  it('only an authenticated bootstrap clears the reload guard', () => {
    window.sessionStorage.setItem(GUARD, '/dashboard')
    settle(false)
    expect(window.sessionStorage.getItem(GUARD)).toBe('/dashboard')
    settle(true)
    expect(window.sessionStorage.getItem(GUARD)).toBeNull()
  })
})
