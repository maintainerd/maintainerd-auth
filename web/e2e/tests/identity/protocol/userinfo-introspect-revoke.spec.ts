import { expect, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import { b64url, createClient, decodeJwt, expectNoStore, expectOAuthError, issueTokens, post, token } from './protocol'

// P-OAU-11 UserInfo, P-OAU-12 introspection, P-OAU-13 revocation
// (inventory §32 rows 7-10): OIDC Core §5.3, RFC 7662, RFC 7009, RFC 6750.

test.describe.configure({ timeout: 90_000 })

const INFO = '/api/v1/oauth/userinfo'
const INTROSPECT = '/api/v1/oauth/introspect'
const REVOKE = '/api/v1/oauth/revoke'
const bearer = (t: string) => ({ Authorization: `Bearer ${t}` })

test.describe('userinfo', () => {
  test('P-OAU-11 GET and POST answer the same claims for the token’s scope, and `sub` matches the ID token', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-ui' })
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, user, client, 'openid profile email')
    const get = await ctx.get(INFO, { headers: bearer(tokens.body.access_token) })
    const posted = await ctx.post(INFO, { headers: bearer(tokens.body.access_token) })
    expect(get.status()).toBe(200)
    expect(posted.status()).toBe(200)
    expect(get.headers()['content-type']).toContain('application/json')
    expect(get.headers()['cache-control']).toContain('no-store')
    const claims = await get.json()
    expect(await posted.json()).toEqual(claims)
    expect(claims).toMatchObject({ sub: decodeJwt(tokens.body.id_token).claims.sub, email: user.email, email_verified: true, preferred_username: user.username, given_name: 'qa-ui', family_name: 'Tester' })
    expect(claims, 'a bare OIDC claims object, not the API envelope').not.toHaveProperty('success')
    await ctx.dispose()
  })

  test('P-OAU-57 the scope limits the claims: openid alone is the subject only; profile and email add theirs', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-us' })
    const client = await createClient(operator)
    const minimal = (await issueTokens(ctx, user, client, 'openid')).tokens
    const bare = await (await ctx.get(INFO, { headers: bearer(minimal.body.access_token) })).json()
    expect(Object.keys(bare)).toEqual(['sub'])
    const email = (await issueTokens(ctx, user, client, 'openid email')).tokens
    const withEmail = await (await ctx.get(INFO, { headers: bearer(email.body.access_token) })).json()
    expect(withEmail).toMatchObject({ email: user.email })
    expect(withEmail).not.toHaveProperty('given_name')
    const profile = (await issueTokens(ctx, user, client, 'openid profile')).tokens
    const withProfile = await (await ctx.get(INFO, { headers: bearer(profile.body.access_token) })).json()
    expect(withProfile).toMatchObject({ given_name: 'qa-us' })
    expect(withProfile).not.toHaveProperty('email')
    await ctx.dispose()
  })

  test('P-OAU-58 errors follow RFC 6750: no token, a bad token, an ID token, a machine token, the wrong method', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { grants: ['authorization_code', 'refresh_token', 'client_credentials'] })
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-ue' }), client)
    const none = await ctx.get(INFO)
    expect(none.status()).toBe(401)
    expect(none.headers()['www-authenticate']).toMatch(/^Bearer/)
    expect(none.headers()['www-authenticate'], 'RFC 6750 §3.1: no error code when no credentials were sent').not.toContain('error=')
    for (const [label, value] of [
      ['garbage', 'not-a-token'],
      ['forged', `${b64url('{"alg":"none"}')}.${b64url('{"sub":"x"}')}.`],
      ['an ID token', tokens.body.id_token],
      ['a refresh token', tokens.body.refresh_token],
    ] as const) {
      const res = await ctx.get(INFO, { headers: bearer(value) })
      expect(res.status(), label).toBe(401)
      expect(res.headers()['www-authenticate'], label).toMatch(/Bearer.*error="invalid_token"/)
      expect(await res.text(), label).not.toContain('email')
    }
    const machine = await token(ctx, { grant_type: 'client_credentials', scope: 'openid' }, { basic: client })
    expect((await ctx.get(INFO, { headers: bearer(machine.body.access_token) })).status()).toBe(401)
    // The wrong scheme and the wrong methods.
    expect((await ctx.get(INFO, { headers: { Authorization: `Basic ${Buffer.from('a:b').toString('base64')}` } })).status()).toBe(401)
    for (const method of ['put', 'delete', 'patch'] as const) {
      expect([404, 405], method).toContain((await ctx[method](INFO, { headers: bearer(tokens.body.access_token) })).status())
    }
    await ctx.dispose()
  })

  test('P-OAU-59 a revoked access token and a token of a suspended user are refused on the very next request', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-ur' })
    const client = await createClient(operator)
    const a = (await issueTokens(ctx, user, client, 'openid')).tokens
    expect((await ctx.get(INFO, { headers: bearer(a.body.access_token) })).status()).toBe(200)
    expect((await post(ctx, REVOKE, { token: a.body.access_token }, { basic: client })).status).toBe(200)
    expect((await ctx.get(INFO, { headers: bearer(a.body.access_token) })).status()).toBe(401)

    const b = (await issueTokens(ctx, user, client, 'openid')).tokens
    expect((await ctx.get(INFO, { headers: bearer(b.body.access_token) })).status()).toBe(200)
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    expect((await ctx.get(INFO, { headers: bearer(b.body.access_token) })).status()).toBe(401)
    await ctx.dispose()
  })
})

test.describe('introspection', () => {
  test('P-OAU-12 an active token: the RFC 7662 members; an unknown or garbage token is just {active:false}', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-in' })
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, user, client, 'openid profile offline_access')
    const res = await post(ctx, INTROSPECT, { token: tokens.body.access_token, token_type_hint: 'access_token' }, { basic: client })
    expect(res.status).toBe(200)
    expectNoStore(res)
    const claims = decodeJwt(tokens.body.access_token).claims
    expect(res.body).toMatchObject({ active: true, scope: 'openid profile offline_access', client_id: client.id, token_type: 'Bearer', sub: claims.sub, iss: claims.iss, exp: claims.exp, iat: claims.iat, jti: claims.jti })
    // The refresh token is introspectable as such.
    const rt = await post(ctx, INTROSPECT, { token: tokens.body.refresh_token, token_type_hint: 'refresh_token' }, { basic: client })
    expect(rt.body.active, JSON.stringify(rt.body)).toBe(true)
    // A wrong hint is only a hint (RFC 7662 §2.1).
    expect((await post(ctx, INTROSPECT, { token: tokens.body.access_token, token_type_hint: 'refresh_token' }, { basic: client })).body.active).toBe(true)
    // Nothing is said about a token that is not valid: no reason, no claims (§2.2).
    for (const value of ['unknown', 'x'.repeat(4000), `${b64url('{"alg":"none"}')}.${b64url('{"sub":"x"}')}.`, tokens.body.id_token]) {
      const inactive = await post(ctx, INTROSPECT, { token: value }, { basic: client })
      expect(inactive.status, value.slice(0, 20)).toBe(200)
      expect(inactive.body, value.slice(0, 20)).toEqual({ active: false })
    }
    await ctx.dispose()
  })

  test('P-OAU-60 only an authenticated confidential client may introspect: none, a public client, a wrong secret, a user’s bearer, no token', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-ia' })
    const client = await createClient(operator)
    const { tokens, bearer: session } = await issueTokens(ctx, user, client)
    const t = { token: tokens.body.access_token }
    expect((await post(ctx, INTROSPECT, t)).status).toBe(401)
    for (const auth of [{ none: client.id }, { basic: { ...client, secret: 'wrong' } }, { post: { ...client, secret: 'wrong' } }]) {
      const res = await post(ctx, INTROSPECT, t, auth)
      expectOAuthError(res, 401, 'invalid_client')
      expect(res.body).not.toHaveProperty('active')
    }
    const spa = await createClient(operator, { type: 'spa' })
    expect((await post(ctx, INTROSPECT, t, { none: spa.id })).status).toBe(401)
    // A signed-in user's session is not a client credential.
    const viaSession = await post(ctx, INTROSPECT, t, undefined, bearer(session))
    expect(viaSession.status).toBe(401)
    expect(viaSession.body).not.toHaveProperty('active')
    // `token` is required.
    expectOAuthError(await post(ctx, INTROSPECT, {}, { basic: client }), 400, 'invalid_request')
    expect((await ctx.get(INTROSPECT)).status()).toBe(405)
    await ctx.dispose()
  })

  test('P-OAU-61 revocation and suspension show: the token turns inactive on the next introspection', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-iv' })
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, user, client)
    const active = () => post(ctx, INTROSPECT, { token: tokens.body.access_token }, { basic: client }).then((r) => r.body.active)
    expect(await active()).toBe(true)
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    expect(await active(), 'the user was suspended').toBe(false)
    await ctx.dispose()
  })
})

test.describe('revocation', () => {
  test('P-OAU-13 revoking an access token ends it; the answer is an empty 200', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rv' }), client)
    const res = await post(ctx, REVOKE, { token: tokens.body.access_token, token_type_hint: 'access_token' }, { basic: client })
    expect(res.status).toBe(200)
    expect(res.body).toEqual({ raw: '' })
    expect((await post(ctx, INTROSPECT, { token: tokens.body.access_token }, { basic: client })).body).toEqual({ active: false })
    // Revoking it twice is still 200 (RFC 7009 §2.2).
    expect((await post(ctx, REVOKE, { token: tokens.body.access_token }, { basic: client })).status).toBe(200)
    await ctx.dispose()
  })

  test('P-OAU-62 revoking a refresh token ends the refresh grant', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rr' }), client)
    expect((await post(ctx, REVOKE, { token: tokens.body.refresh_token, token_type_hint: 'refresh_token' }, { basic: client })).status).toBe(200)
    expectOAuthError(await token(ctx, { grant_type: 'refresh_token', refresh_token: tokens.body.refresh_token }, { basic: client }), 400, 'invalid_grant')
    expect((await post(ctx, INTROSPECT, { token: tokens.body.refresh_token }, { basic: client })).body.active).toBe(false)
    await ctx.dispose()
  })

  test('P-OAU-63 an unknown token is 200; a client cannot revoke another client’s token; authentication and parameters are checked', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const owner = await createClient(operator)
    const other = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rx' }), owner)
    expect((await post(ctx, REVOKE, { token: 'unknown-token' }, { basic: owner })).status).toBe(200)
    expect((await post(ctx, REVOKE, { token: 'y'.repeat(5000) }, { basic: owner })).status).toBeLessThan(500)
    // RFC 7009 §2.1: the token must have been issued to the authenticated client; the other's attempt revokes nothing.
    const attempt = await post(ctx, REVOKE, { token: tokens.body.access_token }, { basic: other })
    expect([200, 400]).toContain(attempt.status)
    expect((await post(ctx, INTROSPECT, { token: tokens.body.access_token }, { basic: owner })).body.active, 'still active').toBe(true)
    // Client authentication, the missing token, the hint, the method.
    expectOAuthError(await post(ctx, REVOKE, { token: tokens.body.access_token }), 401, 'invalid_client')
    expectOAuthError(await post(ctx, REVOKE, { token: tokens.body.access_token }, { basic: { ...owner, secret: 'bad' } }), 401, 'invalid_client')
    expectOAuthError(await post(ctx, REVOKE, {}, { basic: owner }), 400, 'invalid_request')
    const hint = await post(ctx, REVOKE, { token: tokens.body.access_token, token_type_hint: 'bogus' }, { basic: owner })
    // RFC 7009 §2.1 lets the server ignore a hint it does not know; refusing it must use a protocol error.
    expect([200, 400]).toContain(hint.status)
    if (hint.status === 400) expect(['invalid_request', 'unsupported_token_type']).toContain(hint.body.error)
    expect((await ctx.get(REVOKE)).status()).toBe(405)
    // A public client revokes with its client_id alone.
    const spa = await createClient(operator, { type: 'spa' })
    const s = (await issueTokens(ctx, await readyUser({ label: 'qa-ry' }), spa)).tokens
    expect((await post(ctx, REVOKE, { token: s.body.refresh_token }, { none: spa.id })).status).toBe(200)
    expectOAuthError(await token(ctx, { grant_type: 'refresh_token', refresh_token: s.body.refresh_token }, { none: spa.id }), 400, 'invalid_grant')
    await ctx.dispose()
  })
})
