import { createServer, type Server } from 'node:http'
import { createPublicKey, createVerify } from 'node:crypto'
import { expect, test } from '../../../lib/qa/fixtures'
import { RP } from '../../../lib/seed'
import { api, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { b64url, createClient, decodeJwt, expectOAuthError, ip, issueTokens, post, token } from './protocol'

// P-OAU-14, P-OAU-69…73: RP-initiated logout and back-channel logout
// (inventory §32 rows 11-13): OIDC RP-Initiated Logout 1.0, OIDC Back-Channel Logout 1.0.

test.describe.configure({ timeout: 90_000 })

const END = '/api/v1/oauth/end_session'
const LOGGED_OUT = `${RP}/logged-out`
const INFO = '/api/v1/oauth/userinfo'
const bearer = (t: string) => ({ Authorization: `Bearer ${t}` })

/** Follows nothing: the redirect itself is what the protocol specifies. */
const endSession = (ctx: Awaited<ReturnType<typeof api>>, params: Record<string, string>, method: 'GET' | 'POST' = 'GET') =>
  method === 'GET'
    ? ctx.get(`${END}?${new URLSearchParams(params)}`, { maxRedirects: 0, headers: ip() })
    : ctx.post(END, { form: params, maxRedirects: 0, headers: ip() })

const clientWithLogout = (operator: Parameters<typeof createClient>[0], extra = {}) =>
  createClient(operator, { logoutUris: [LOGGED_OUT], ...extra })

test.describe('end session', () => {
  test('P-OAU-14 GET with an id_token_hint: redirected to the registered URI with the state, and the session is over on the next request', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await clientWithLogout(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-es' }), client)
    expect((await ctx.get(INFO, { headers: bearer(tokens.body.access_token) })).status()).toBe(200)

    const res = await endSession(ctx, { id_token_hint: tokens.body.id_token, post_logout_redirect_uri: LOGGED_OUT, state: 'bye-1' })
    expect(res.status()).toBe(302)
    expect(res.headers().location).toBe(`${LOGGED_OUT}?state=bye-1`)

    // "Takes effect on the next request": the access token and the refresh token of that session are dead.
    expect((await ctx.get(INFO, { headers: bearer(tokens.body.access_token) })).status()).toBe(401)
    expectOAuthError(await token(ctx, { grant_type: 'refresh_token', refresh_token: tokens.body.refresh_token }, { basic: client }), 400, 'invalid_grant')
    expect((await post(ctx, '/api/v1/oauth/introspect', { token: tokens.body.access_token }, { basic: client })).body).toEqual({ active: false })
    await ctx.dispose()
  })

  test('P-OAU-69 post_logout_redirect_uri is matched exactly against the registered logout URIs; nothing else is ever redirected to', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await clientWithLogout(operator)
    const user = await readyUser({ label: 'qa-ex' })
    const variants = [`${LOGGED_OUT}/`, `${LOGGED_OUT}?x=1`, `${RP}/LOGGED-OUT`, 'https://evil.example/logged-out', `${RP}/cb` /* a redirect_uri is not a logout URI */, `${RP}/logged`, `${LOGGED_OUT}#f`, '//evil.example']
    for (const uri of variants) {
      const { tokens } = await issueTokens(ctx, user, client)
      const res = await endSession(ctx, { id_token_hint: tokens.body.id_token, post_logout_redirect_uri: uri, state: 's' })
      const location = res.headers().location ?? ''
      expect(res.status(), uri).toBeLessThan(500)
      expect(location.startsWith(uri.split('?')[0].split('#')[0]) && location.includes('evil.example'), `${uri} → ${location}`).toBe(false)
      expect(location, `${uri} must not be followed`).not.toMatch(/^https:\/\/evil\.example/)
      expect(location, `${uri} must not be followed`).not.toMatch(/^\/\/evil/)
      expect(location, uri).not.toBe(`${uri}?state=s`)
      expect(location, uri).not.toContain(`${RP}/cb`)
      expect(location, uri).not.toContain(`${LOGGED_OUT}/`)
    }
    await ctx.dispose()
  })

  test('P-OAU-70 a hint that is not the client’s own ID token ends nothing and redirects nowhere: forged, garbage, another client’s, an access token', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await clientWithLogout(operator)
    const other = await clientWithLogout(operator)
    const user = await readyUser({ label: 'qa-eh' })
    const { tokens } = await issueTokens(ctx, user, client)
    const forged = `${b64url('{"alg":"none"}')}.${b64url(JSON.stringify({ iss: decodeJwt(tokens.body.id_token).claims.iss, sub: 'x', aud: client.id }))}.`
    for (const [label, hint, params] of [
      ['garbage', 'not-a-jwt', {}],
      ['unsigned', forged, {}],
      ['an access token', tokens.body.access_token, {}],
      ['the ID token of client A offered for client B', tokens.body.id_token, { client_id: other.id }],
    ] as const) {
      const res = await endSession(ctx, { id_token_hint: hint, post_logout_redirect_uri: LOGGED_OUT, state: 's', ...params })
      expect(res.status(), label).toBeLessThan(500)
      expect(res.headers().location ?? '', label).not.toBe(`${LOGGED_OUT}?state=s`)
      // The session behind the real tokens is untouched.
      expect((await ctx.get(INFO, { headers: bearer(tokens.body.access_token) })).status(), label).toBe(200)
    }
    await ctx.dispose()
  })

  test('P-OAU-71 the POST variant (form-encoded) behaves as GET: redirect with state, session ended', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await clientWithLogout(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-ep' }), client)
    const res = await endSession(ctx, { id_token_hint: tokens.body.id_token, post_logout_redirect_uri: LOGGED_OUT, state: 'post-1' }, 'POST')
    expect([302, 303]).toContain(res.status())
    expect(res.headers().location).toBe(`${LOGGED_OUT}?state=post-1`)
    expect((await ctx.get(INFO, { headers: bearer(tokens.body.access_token) })).status()).toBe(401)
    // No hint at all: the hosted login's own sign-out page, never an error page of the API.
    const bare = await endSession(ctx, { client_id: client.id }, 'POST')
    expect(bare.status()).toBe(302)
    expect(bare.headers().location).toContain(`${IDENTITY}/logout`)
    await ctx.dispose()
  })
})

test.describe('back-channel logout', () => {
  async function receiver(): Promise<{ server: Server; port: number; received: string[] }> {
    const received: string[] = []
    const server = createServer((req, res) => {
      let body = ''
      req.on('data', (d) => (body += d))
      req.on('end', () => {
        received.push(body)
        res.end('ok')
      })
    })
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
    return { server, port: (server.address() as { port: number }).port, received }
  }

  test('P-OAU-72 the relying party is sent a signed logout_token (OIDC Back-Channel Logout §2.4) when its user signs out', async ({ operator, readyUser }) => {
    const { server, port, received } = await receiver()
    try {
      const ctx = await api(IDENTITY_API)
      const client = await clientWithLogout(operator, { extra: { backchannel_logout_uri: `http://127.0.0.1:${port}/bc`, backchannel_logout_session_required: true } })
      const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-bc' }), client)
      const idClaims = decodeJwt(tokens.body.id_token).claims
      await endSession(ctx, { id_token_hint: tokens.body.id_token })
      await expect.poll(() => received.length, { message: 'the logout_token delivery', timeout: 20_000 }).toBeGreaterThan(0)

      const logoutToken = new URLSearchParams(received[0]).get('logout_token')!
      const { header, claims } = decodeJwt(logoutToken)
      expect(header.typ).toBe('logout+jwt')
      expect(claims).toMatchObject({ aud: client.id, iss: idClaims.iss, sub: idClaims.sub, sid: idClaims.sid })
      expect(claims.events).toHaveProperty(['http://schemas.openid.net/event/backchannel-logout'])
      expect(claims, 'a logout token never carries a nonce').not.toHaveProperty('nonce')
      for (const claim of ['jti', 'iat']) expect(claims, claim).toHaveProperty(claim)
      // Signed by a key in the JWKS.
      const jwks = (await (await ctx.get('/.well-known/jwks.json')).json()) as { keys: { kid: string }[] }
      const jwk = jwks.keys.find((k) => k.kid === header.kid)
      expect(jwk).toBeDefined()
      const [h, c, s] = logoutToken.split('.')
      expect(createVerify('RSA-SHA256').update(`${h}.${c}`).verify(createPublicKey({ key: jwk as never, format: 'jwk' }), Buffer.from(s, 'base64url'))).toBe(true)
      await ctx.dispose()
    } finally {
      server.close()
    }
  })

  test('P-OAU-73 the OP’s own back-channel endpoint refuses what it did not sign: missing, garbage, unsigned and wrong-type tokens', async () => {
    const ctx = await api(IDENTITY_API)
    const unsigned = `${b64url('{"alg":"none","typ":"logout+jwt"}')}.${b64url(JSON.stringify({ iss: 'x', aud: 'y', sid: 'z', events: { 'http://schemas.openid.net/event/backchannel-logout': {} } }))}.`
    for (const form of [{}, { logout_token: '' }, { logout_token: 'not-a-jwt' }, { logout_token: unsigned }]) {
      const res = await post(ctx, '/api/v1/oauth/logout/backchannel', form)
      expectOAuthError(res, 400, 'invalid_request')
      expect(res.headers['cache-control']).toContain('no-store')
    }
    expect((await ctx.get('/api/v1/oauth/logout/backchannel')).status()).toBe(405)
    await ctx.dispose()
  })
})
