import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'

const post = vi.fn()
const ensureCsrfToken = vi.fn()
const stopReauthentication = vi.fn()
vi.mock('../client', () => ({
  protocolClient: { post: (...a: unknown[]) => post(...a) },
  get: vi.fn(),
  ensureCsrfToken: () => ensureCsrfToken(),
  stopReauthentication: () => stopReauthentication(),
}))

import { logout, LOGOUT_INCOMPLETE_KEY } from './index'
import { storeOAuthSession, getStoredOAuthSession } from '../oauth/session'

describe('logout (UIX-001)', () => {
  const replace = vi.fn()

  beforeEach(() => {
    post.mockReset()
    ensureCsrfToken.mockReset().mockResolvedValue(undefined)
    replace.mockReset()
    window.sessionStorage.clear()
    vi.stubGlobal('location', { origin: 'https://acme.console.test', replace })
    storeOAuthSession({ clientId: 'console-client' })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('posts /logout on the public plane with a CSRF cookie in place, then ends the SSO session', async () => {
    post.mockResolvedValue({ success: true })
    await logout('https://acme.identity.test/')

    expect(ensureCsrfToken).toHaveBeenCalledBefore(post)
    // Before the session ends: a late 401 must not reload the page (UIX-325).
    expect(stopReauthentication).toHaveBeenCalledBefore(post)
    expect(post).toHaveBeenCalledWith('/logout', {})
    expect(getStoredOAuthSession()).toBeNull()
    const url = new URL(replace.mock.calls[0][0])
    expect(url.origin + url.pathname).toBe('https://acme.identity.test/oauth/end_session')
    expect(url.searchParams.get('client_id')).toBe('console-client')
    expect(url.searchParams.get('post_logout_redirect_uri')).toBe('https://acme.console.test/logout')
    expect(window.sessionStorage.getItem(LOGOUT_INCOMPLETE_KEY)).toBeNull()
  })

  it('records a failed POST for the /logout page and still ends the SSO session', async () => {
    post.mockRejectedValue(Object.assign(new Error('CSRF validation failed'), { status: 403 }))
    await logout('https://acme.identity.test')

    expect(window.sessionStorage.getItem(LOGOUT_INCOMPLETE_KEY)).toBe('1')
    expect(replace).toHaveBeenCalledTimes(1)
    expect(replace.mock.calls[0][0]).toContain('https://acme.identity.test/oauth/end_session?')
  })
})
