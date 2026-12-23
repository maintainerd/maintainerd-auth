import { expect, knownBug, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import { createClient, decodeJwt, expectNoStore, expectOAuthError, post, token } from './protocol'

// P-OAU-07, P-OAU-45…47: grant client_credentials (inventory §32 row 6c), RFC 6749 §4.4.

test.describe.configure({ timeout: 90_000 })

const cc = (over: Record<string, string> = {}) => ({ grant_type: 'client_credentials', ...over })
const GRANTS = ['client_credentials']

test.describe('token: client_credentials', () => {
  test('P-OAU-48 unauthorized_client is answered 400, as RFC 6749 §5.2 lists it (only invalid_client is 401)', async ({ operator }) => {
    knownBug('OAU-044', 'unauthorized_client is answered with HTTP 401 instead of 400')
    const ctx = await api(IDENTITY_API)
    const codeOnly = await createClient(operator, { grants: ['authorization_code'] })
    const res = await token(ctx, cc(), { basic: codeOnly })
    expect(res.body.error).toBe('unauthorized_client')
    expect(res.status).toBe(400)
    await ctx.dispose()
  })

  test('P-OAU-07 success: an access token for the client itself, no refresh token, no ID token', async ({ operator }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'm2m', grants: GRANTS, scopes: ['read:data', 'write:data'] })
    for (const auth of [{ basic: client }, { post: client }]) {
      const res = await token(ctx, cc({ scope: 'read:data' }), auth)
      expect(res.status, JSON.stringify(res.body)).toBe(200)
      expectNoStore(res)
      expect(res.body).toMatchObject({ token_type: 'Bearer', scope: 'read:data' })
      expect(res.body.expires_in).toBeGreaterThan(0)
      // RFC 6749 §4.4.3: a refresh token SHOULD NOT be included; no user, so no ID token.
      expect(res.body).not.toHaveProperty('refresh_token')
      expect(res.body).not.toHaveProperty('id_token')
      const { claims } = decodeJwt(res.body.access_token)
      expect(claims).toMatchObject({ client_id: client.id, sub_type: 'client', scope: 'read:data' })
      expect(claims.sub).toBe(client.id)
    }
    // No scope asked: the client's allowed scopes.
    const all = await token(ctx, cc(), { basic: client })
    expect(all.status).toBe(200)
    expect((all.body.scope as string).split(' ').sort()).toEqual(['read:data', 'write:data'])
    await ctx.dispose()
  })

  test('P-OAU-45 scope: outside the allowlist is invalid_scope; the token answers introspection as active', async ({ operator }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'm2m', grants: GRANTS, scopes: ['read:data'] })
    expectOAuthError(await token(ctx, cc({ scope: 'read:data admin:all' }), { basic: client }), 400, 'invalid_scope')
    expectOAuthError(await token(ctx, cc({ scope: 'admin:all' }), { basic: client }), 400, 'invalid_scope')
    const ok = await token(ctx, cc({ scope: 'read:data' }), { basic: client })
    const introspected = await post(ctx, '/api/v1/oauth/introspect', { token: ok.body.access_token }, { basic: client })
    expect(introspected.body).toMatchObject({ active: true, client_id: client.id, scope: 'read:data' })
    await ctx.dispose()
  })

  test('P-OAU-46 client authentication is mandatory: no credential, a wrong secret, a public client, another client’s secret', async ({ operator }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'm2m', grants: GRANTS, scopes: ['read:data'] })
    const other = await createClient(operator, { type: 'm2m', grants: GRANTS, scopes: ['read:data'] })
    expectOAuthError(await token(ctx, cc()), 401, 'invalid_client')
    expectOAuthError(await token(ctx, cc(), { none: client.id }), 401, 'invalid_client')
    expectOAuthError(await token(ctx, cc(), { basic: { ...client, secret: 'wrong' } }), 401, 'invalid_client')
    expectOAuthError(await token(ctx, cc(), { basic: { ...client, secret: other.secret } }), 401, 'invalid_client')
    expectOAuthError(await token(ctx, cc(), { basic: { ...client, id: 'no-such-client' } }), 401, 'invalid_client')
    // A single-page app is public: it cannot use this grant even with its id alone.
    const spa = await createClient(operator, { type: 'spa' })
    const res = await token(ctx, cc(), { none: spa.id })
    expect([400, 401]).toContain(res.status)
    expect(['unauthorized_client', 'invalid_client']).toContain(res.body.error)
    expect(res.body).not.toHaveProperty('access_token')
    await ctx.dispose()
  })

  test('P-OAU-47 a client uses the grants it is registered for; its token is not a user session', async ({ operator }) => {
    const ctx = await api(IDENTITY_API)
    const codeOnly = await createClient(operator, { grants: ['authorization_code'] })
    const refused = await token(ctx, cc(), { basic: codeOnly })
    expect(refused.body.error).toBe('unauthorized_client')
    expect(refused.body).not.toHaveProperty('access_token')
    const client = await createClient(operator, { type: 'm2m', grants: GRANTS, scopes: ['read:data'] })
    const { body } = await token(ctx, cc(), { basic: client })
    // UserInfo is about a person: a machine token has none.
    const userinfo = await ctx.get('/api/v1/oauth/userinfo', { headers: { Authorization: `Bearer ${body.access_token}` } })
    expect(userinfo.status()).toBe(401)
    expect(await userinfo.text()).not.toContain('email')
    // It cannot refresh itself into anything else.
    const refresh = await token(ctx, { grant_type: 'refresh_token', refresh_token: body.access_token }, { basic: client })
    expect(refresh.body).not.toHaveProperty('access_token')
    expect(['unauthorized_client', 'invalid_grant']).toContain(refresh.body.error)
    await ctx.dispose()
  })
})
