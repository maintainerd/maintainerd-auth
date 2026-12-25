import { expect, knownBug, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import { authorizeRaw, createClient, expectNoStore, expectOAuthError, pkce, post, REDIRECT, signIn, token } from './protocol'

// P-OAU-04, P-OAU-64…67: POST /api/v1/oauth/par (inventory §32 row 5), RFC 9126.

test.describe.configure({ timeout: 90_000 })

const PAR = '/api/v1/oauth/par'
const REQUEST_URI = /^urn:ietf:params:oauth:request-uri:[\w-]+$/

function parParams(over: Record<string, string> = {}) {
  const { verifier, challenge } = pkce()
  return { verifier, params: { response_type: 'code', redirect_uri: REDIRECT, scope: 'openid profile', state: 'par-state', nonce: 'par-nonce', code_challenge: challenge, code_challenge_method: 'S256', ...over } }
}

test.describe('pushed authorization requests', () => {
  test('P-OAU-04 push, then authorize by reference: the code is issued for the pushed parameters, and the reference works once', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { verifier, params } = parParams()
    const pushed = await post(ctx, PAR, params, { basic: client })
    expect(pushed.status, JSON.stringify(pushed.body)).toBeLessThan(300)
    expectNoStore(pushed)
    expect(pushed.body.request_uri).toMatch(REQUEST_URI)
    expect(pushed.body.expires_in).toBeGreaterThan(0)
    expect(pushed.body.expires_in).toBeLessThanOrEqual(600)

    const bearer = await signIn(ctx, await readyUser({ label: 'qa-par' }), client.id)
    // Only the reference travels through the browser: no scope, no state, no challenge of its own.
    const res = await authorizeRaw(ctx, bearer, { client_id: client.id, request_uri: pushed.body.request_uri, redirect_uri: undefined, scope: undefined, code_challenge: undefined, code_challenge_method: undefined, response_type: undefined })
    const body = (await res.json()) as { data?: { redirect_uri?: string }; error?: string }
    expect(res.status(), JSON.stringify(body)).toBe(200)
    const url = new URL(body.data!.redirect_uri!)
    expect(`${url.origin}${url.pathname}`).toBe(REDIRECT)
    expect(url.searchParams.get('state'), 'the pushed state').toBe('par-state')
    const code = url.searchParams.get('code')!
    const tokens = await token(ctx, { grant_type: 'authorization_code', code, redirect_uri: REDIRECT, code_verifier: verifier }, { basic: client })
    expect(tokens.status, JSON.stringify(tokens.body)).toBe(200)
    expect(tokens.body.scope).toBe('openid profile') // the pushed scope
    // A request_uri is one-time (RFC 9126 §4).
    const again = await authorizeRaw(ctx, bearer, { client_id: client.id, request_uri: pushed.body.request_uri, redirect_uri: undefined, scope: undefined, code_challenge: undefined, response_type: undefined })
    expect(again.status()).toBe(400)
    await ctx.dispose()
  })

  test('P-OAU-64 the response is 201 Created, as RFC 9126 §2.2 requires', async ({ operator }) => {
    knownBug('OAU-042', 'POST /oauth/par answers 200 instead of 201 Created')
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const pushed = await post(ctx, PAR, parParams().params, { basic: client })
    expect(pushed.status).toBe(201)
    await ctx.dispose()
  })

  test('P-OAU-65 the pushed request is validated like an authorize request: redirect_uri, PKCE, response_type, scope, length', async ({ operator }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { scopes: ['openid', 'profile'] })
    const auth = { basic: client }
    const cases: [string, Record<string, string>][] = [
      ['unregistered redirect_uri', { redirect_uri: 'https://evil.example/cb' }],
      ['redirect_uri with a trailing slash', { redirect_uri: `${REDIRECT}/` }],
      ['plain PKCE', { code_challenge_method: 'plain' }],
      ['short code_challenge', { code_challenge: 'short' }],
      ['response_type=token', { response_type: 'token' }],
      ['state of 513 characters', { state: 's'.repeat(513) }],
    ]
    for (const [label, over] of cases) {
      const res = await post(ctx, PAR, parParams(over).params, auth)
      expect(res.status, `${label}: ${JSON.stringify(res.body)}`).toBe(400)
      expect(res.body.error, label).toMatch(/^(invalid_request|invalid_request_object|request_not_supported)$/)
      expect(res.body, label).not.toHaveProperty('request_uri')
    }
    // Scope is judged when pushed or when authorized, but never turns into a code.
    const scope = await post(ctx, PAR, parParams({ scope: 'openid admin' }).params, auth)
    if (scope.status === 400) expect(scope.body.error).toBe('invalid_scope')
    await ctx.dispose()
  })

  test('P-OAU-68 a pushed request carrying request_uri or a request object is refused (RFC 9126 §2.1)', async ({ operator }) => {
    knownBug('OAU-043', 'PAR accepts a request_uri parameter inside the pushed request')
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    for (const over of [{ request_uri: 'urn:ietf:params:oauth:request-uri:abc' }, { request: 'eyJhbGciOiJub25lIn0.e30.' }] as Record<string, string>[]) {
      const res = await post(ctx, PAR, parParams(over).params, { basic: client })
      expect(res.status, JSON.stringify(over)).toBe(400)
      expect(res.body, JSON.stringify(over)).not.toHaveProperty('request_uri')
    }
    await ctx.dispose()
  })

  test('P-OAU-66 client authentication: a confidential client must authenticate; the reference is bound to the client that pushed it', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const other = await createClient(operator)
    const { params } = parParams()
    expectOAuthError(await post(ctx, PAR, params, { none: client.id }), 401, 'invalid_client')
    expectOAuthError(await post(ctx, PAR, params, { basic: { ...client, secret: 'wrong' } }), 401, 'invalid_client')
    expectOAuthError(await post(ctx, PAR, params), 400, 'invalid_request') // no client at all
    expect((await ctx.get(PAR)).status()).toBe(405)

    // Another client cannot redeem a reference it did not push.
    const pushed = await post(ctx, PAR, params, { basic: client })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-pb' }), other.id)
    const res = await authorizeRaw(ctx, bearer, { client_id: other.id, request_uri: pushed.body.request_uri, redirect_uri: undefined, scope: undefined, code_challenge: undefined, response_type: undefined })
    expect(res.status()).toBe(400)
    expect(await res.text()).not.toContain('code=')
    await ctx.dispose()
  })

  test('P-OAU-67 a public client pushes with its client_id; parameters of the authorize call cannot override the pushed ones', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa', redirectUris: [REDIRECT, `${REDIRECT}2`] })
    const { params } = parParams()
    const pushed = await post(ctx, PAR, params, { none: client.id })
    expect(pushed.status, JSON.stringify(pushed.body)).toBeLessThan(300)
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-po' }), client.id)
    // The browser tries to send the code somewhere else, even to another registered URI.
    const res = await authorizeRaw(ctx, bearer, { client_id: client.id, request_uri: pushed.body.request_uri, redirect_uri: `${REDIRECT}2`, state: 'other-state' })
    const body = (await res.json()) as { data?: { redirect_uri?: string } }
    if (res.status() === 200) {
      const url = new URL(body.data!.redirect_uri!)
      expect(`${url.origin}${url.pathname}`, 'the pushed redirect_uri wins').toBe(REDIRECT)
      expect(url.searchParams.get('state'), 'the pushed state wins').toBe('par-state')
    } else {
      expect(res.status()).toBe(400)
    }
    await ctx.dispose()
  })
})
