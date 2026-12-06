import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  buildConsoleAuthorizeUrl,
  consumePendingOAuthFlow,
  discardPendingOAuthFlow,
  PENDING_FLOW_MAX_AGE_MS,
} from './oauthFlow'

const PENDING_KEY = 'maintainerd.auth.console.oauth.pending'

describe('console OAuth flow', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('builds a prompt=none PKCE request and stores the matching verifier', async () => {
    const authorizeURL = await buildConsoleAuthorizeUrl({
      clientId: 'console-client',
      tenantId: 'tenant-a',
      returnTo: '/tenant-a/dashboard',
      prompt: 'none',
    })

    const url = new URL(authorizeURL)
    expect(url.searchParams.get('prompt')).toBe('none')
    expect(url.searchParams.get('code_challenge_method')).toBe('S256')
    const state = url.searchParams.get('state')!
    const pending = consumePendingOAuthFlow(state)
    expect(pending).toMatchObject({
      state,
      clientId: 'console-client',
      tenantId: 'tenant-a',
      returnTo: '/tenant-a/dashboard',
    })
    expect(pending?.codeVerifier).toBeTruthy()
  })

  it('uses the per-tenant identity origin when one is provided', async () => {
    const authorizeURL = await buildConsoleAuthorizeUrl({
      clientId: 'console-client',
      tenantId: 'acme',
      returnTo: '',
      identityBaseUrl: 'https://acme.auth.maintainerd.local/',
    })

    const url = new URL(authorizeURL)
    expect(url.origin).toBe('https://acme.auth.maintainerd.local')
    expect(url.pathname).toBe('/authorize')
  })

  it('a callback with the wrong state gets nothing and spends the stored flow (TST-022)', async () => {
    const authorizeURL = await buildConsoleAuthorizeUrl({ clientId: 'console-client', tenantId: 'tenant-a', returnTo: '' })
    const state = new URL(authorizeURL).searchParams.get('state')!

    expect(consumePendingOAuthFlow('forged')).toBeNull()
    // The real callback arriving afterwards finds nothing left to redeem.
    expect(consumePendingOAuthFlow(state)).toBeNull()
  })

  it('only discards the pending request for the matching state', async () => {
    const authorizeURL = await buildConsoleAuthorizeUrl({
      clientId: 'console-client',
      tenantId: 'tenant-a',
      returnTo: '',
    })
    const state = new URL(authorizeURL).searchParams.get('state')!

    discardPendingOAuthFlow('different-state')
    expect(consumePendingOAuthFlow(state)).not.toBeNull()

    const nextURL = await buildConsoleAuthorizeUrl({
      clientId: 'console-client',
      tenantId: 'tenant-a',
      returnTo: '',
    })
    const nextState = new URL(nextURL).searchParams.get('state')!
    discardPendingOAuthFlow(nextState)
    expect(consumePendingOAuthFlow(nextState)).toBeNull()
  })

  // TST-022 case 2.
  describe('missing, malformed or stale storage', () => {
    afterEach(() => vi.useRealTimers())

    it('nothing stored is null', () => {
      expect(consumePendingOAuthFlow('s')).toBeNull()
    })

    it('malformed JSON is null and cleared', () => {
      sessionStorage.setItem(PENDING_KEY, '{not json')
      expect(consumePendingOAuthFlow('s')).toBeNull()
      expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
    })

    it('a flow is accepted up to the age limit and refused, and cleared, one millisecond past it', async () => {
      vi.useFakeTimers({ now: new Date('2026-12-06T10:00:00Z'), toFake: ['Date'] })
      const first = new URL(await buildConsoleAuthorizeUrl({ clientId: 'c', tenantId: 't', returnTo: '' })).searchParams.get('state')!
      vi.setSystemTime(Date.now() + PENDING_FLOW_MAX_AGE_MS)
      expect(consumePendingOAuthFlow(first)).not.toBeNull()

      const second = new URL(await buildConsoleAuthorizeUrl({ clientId: 'c', tenantId: 't', returnTo: '' })).searchParams.get('state')!
      vi.setSystemTime(Date.now() + PENDING_FLOW_MAX_AGE_MS + 1)
      expect(consumePendingOAuthFlow(second)).toBeNull()
      expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
    })

    it('a flow with no timestamp is refused', () => {
      sessionStorage.setItem(PENDING_KEY, JSON.stringify({ state: 's', codeVerifier: 'v', clientId: 'c', tenantId: 't', returnTo: '', redirectUri: 'r' }))
      expect(consumePendingOAuthFlow('s')).toBeNull()
    })
  })

  it('discarding returns the flow it dropped, and nothing for another state', async () => {
    const state = new URL(await buildConsoleAuthorizeUrl({ clientId: 'c', tenantId: 't', returnTo: '/t/users' })).searchParams.get('state')!
    expect(discardPendingOAuthFlow('other')).toBeNull()
    expect(discardPendingOAuthFlow(state)).toMatchObject({ state, returnTo: '/t/users' })
    expect(discardPendingOAuthFlow(state)).toBeNull()
  })

  it('discarding malformed storage clears it', () => {
    sessionStorage.setItem(PENDING_KEY, '{not json')
    expect(discardPendingOAuthFlow('s')).toBeNull()
    expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
  })
})
