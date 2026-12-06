import { describe, it, expect, beforeEach } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server, setupMswServer } from '@/test/msw'
import i18n from '@/i18n'
import { ApiError } from '../client'
import { getStoredOAuthSession, clearOAuthSession } from '../oauth-session'
import { exchangeAuthorizationCode } from './index'

/**
 * The authorization-code exchange runs on the protocol client (UIX-014) and
 * keeps its UIX-005 error contract: the RFC 6749 description when the token
 * endpoint sends one, the sign-in copy otherwise.
 */
setupMswServer()

const TOKEN = '*/public-api/api/v1/oauth/token'
const params = { clientId: 'console', code: 'c0de', redirectUri: 'https://console.test/auth/callback', codeVerifier: 'v' }

async function failure() {
  try {
    await exchangeAuthorizationCode(params)
  } catch (error) {
    return error as ApiError
  }
  throw new Error('expected the exchange to fail')
}

describe('exchangeAuthorizationCode', () => {
  beforeEach(() => clearOAuthSession())

  it('posts a form-encoded grant asking for cookie delivery, then stores only the client id', async () => {
    let body = ''
    let headers = new Headers()
    server.use(
      http.post(TOKEN, async ({ request }) => {
        body = await request.text()
        headers = request.headers
        return HttpResponse.json({ access_token: 'x', token_type: 'Bearer' })
      }),
    )
    await exchangeAuthorizationCode(params)
    const form = new URLSearchParams(body)
    expect(form.get('grant_type')).toBe('authorization_code')
    expect(form.get('code_verifier')).toBe('v')
    expect(headers.get('content-type')).toContain('application/x-www-form-urlencoded')
    expect(headers.get('x-token-delivery')).toBe('cookie')
    expect(getStoredOAuthSession()).toEqual({ clientId: 'console' })
  })

  it('surfaces the token endpoint error_description and code', async () => {
    server.use(
      http.post(TOKEN, () => HttpResponse.json({ error: 'invalid_grant', error_description: 'The code was already used.' }, { status: 400 })),
    )
    const error = await failure()
    expect(error).toBeInstanceOf(ApiError)
    expect(error.message).toBe('The code was already used.')
    expect(error.code).toBe('invalid_grant')
    expect(error.status).toBe(400)
    expect(getStoredOAuthSession()).toBeNull()
  })

  it('uses the sign-in copy when the server sends no description', async () => {
    server.use(http.post(TOKEN, () => new HttpResponse(null, { status: 502 })))
    const error = await failure()
    expect(error.message).toBe(i18n.t('components.services.signInIncomplete'))
    expect(error.status).toBe(502)
    expect(error.code).toBe('NETWORK_ERROR')
  })

  it('reports a network failure with the sign-in copy', async () => {
    server.use(http.post(TOKEN, () => HttpResponse.error()))
    const error = await failure()
    expect(error.message).toBe(i18n.t('components.services.signInIncomplete'))
    expect(error.status).toBe(0)
    expect(error.code).toBe('NETWORK_ERROR')
  })

  // TST-022 case 10: whatever the token endpoint returns in the body, no token
  // reaches script-readable storage; the only thing kept is the client marker.
  it('never writes token material to localStorage, sessionStorage or a script cookie', async () => {
    localStorage.clear()
    sessionStorage.clear()
    const secrets = { access_token: 'at-SECRET-1', refresh_token: 'rt-SECRET-2', id_token: 'eyJ.idt-SECRET-3.sig' } // gitleaks:allow (fake test value)
    server.use(http.post(TOKEN, () => HttpResponse.json({ ...secrets, token_type: 'Bearer', expires_in: 300 })))

    await exchangeAuthorizationCode(params)

    const written = (store: Storage) => Array.from({ length: store.length }, (_, i) => `${store.key(i)}=${store.getItem(store.key(i)!)}`).join('\n')
    const scriptVisible = `${written(localStorage)}\n${written(sessionStorage)}\n${document.cookie}`
    for (const value of [...Object.values(secrets), 'SECRET']) {
      expect(scriptVisible).not.toContain(value)
    }
    expect(localStorage.length).toBe(1)
    expect(getStoredOAuthSession()).toEqual({ clientId: 'console' })
  })
})
