import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { webcrypto } from 'node:crypto'
import { consumePendingOAuthFlow, pkceChallenge, savePendingOAuthFlow } from './oauthFlow'

// TST-022 cases 1-3.
const PENDING_KEY = 'maintainerd.auth.identity.oauth.pending'
const flow = { state: 'real-state', codeVerifier: 'v', clientId: 'c', redirectUri: 'https://id.test/callback', idpHint: 'idp' }

describe('consumePendingOAuthFlow', () => {
  beforeEach(() => window.sessionStorage.clear())

  it('returns the flow once for its own state', () => {
    savePendingOAuthFlow(flow)
    expect(consumePendingOAuthFlow('real-state')).toEqual(flow)
    expect(consumePendingOAuthFlow('real-state')).toBeNull()
  })

  it('a wrong state returns null and clears the stored flow', () => {
    savePendingOAuthFlow(flow)
    expect(consumePendingOAuthFlow('forged')).toBeNull()
    expect(window.sessionStorage.getItem(PENDING_KEY)).toBeNull()
    // The real callback arriving afterwards finds nothing to redeem.
    expect(consumePendingOAuthFlow('real-state')).toBeNull()
  })

  it('no stored flow is null', () => {
    expect(consumePendingOAuthFlow('real-state')).toBeNull()
  })

  it('a malformed stored flow is null and cleared', () => {
    window.sessionStorage.setItem(PENDING_KEY, '{not json')
    expect(consumePendingOAuthFlow('real-state')).toBeNull()
    expect(window.sessionStorage.getItem(PENDING_KEY)).toBeNull()
  })
})

describe('pkceChallenge with real WebCrypto', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('matches the RFC 7636 Appendix B vector', async () => {
    vi.stubGlobal('crypto', webcrypto)
    expect(await pkceChallenge('dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk')).toBe('E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM')
  })
})
