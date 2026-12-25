import { expect, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import { createClient, decodeJwt, expectNoStore, expectOAuthError, issueTokens, post, signIn, token } from './protocol'

// P-OAU-06, P-OAU-40…44: grant refresh_token (inventory §32 row 6b):
// RFC 6749 §6, rotation and reuse detection (OAuth 2.0 Security BCP §4.14).

test.describe.configure({ timeout: 90_000 })

const refresh = (refresh_token: string, over: Record<string, string> = {}) => ({ grant_type: 'refresh_token', refresh_token, ...over })

test.describe('token: refresh_token', () => {
  test('P-OAU-06 rotation: a refresh answers a new access and refresh token, and the old refresh token is spent', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rt' }), client)
    const first = tokens.body.refresh_token as string

    const next = await token(ctx, refresh(first), { basic: client })
    expect(next.status, JSON.stringify(next.body)).toBe(200)
    expectNoStore(next)
    expect(next.body).toMatchObject({ token_type: 'Bearer', scope: tokens.body.scope })
    expect(next.body.access_token).not.toBe(tokens.body.access_token)
    expect(next.body.refresh_token, 'rotation: a new refresh token').toBeTruthy()
    expect(next.body.refresh_token).not.toBe(first)
    // The subject and the session survive the refresh.
    expect(decodeJwt(next.body.access_token).claims).toMatchObject({ sub: decodeJwt(tokens.body.access_token).claims.sub, sid: decodeJwt(tokens.body.access_token).claims.sid })

    // The spent token is refused, with the protocol's own error.
    const reused = await token(ctx, refresh(first), { basic: client })
    expectOAuthError(reused, 400, 'invalid_grant')
    expectNoStore(reused)
    await ctx.dispose()
  })

  test('P-OAU-40 reuse: inside the tenant grace interval a replay is refused harmlessly; after it, the replay revokes the whole family', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rd' }), client)
    const second = await token(ctx, refresh(tokens.body.refresh_token), { basic: client })
    expect(second.status).toBe(200)
    // The default grace interval (refresh_token_reuse_interval_seconds = 10) tolerates a client that lost the answer to its refresh:
    // the replay is refused, and the newest token is left alone.
    const early = await token(ctx, refresh(tokens.body.refresh_token), { basic: client })
    expectOAuthError(early, 400, 'invalid_grant')
    // Past the interval the same replay is theft: the whole family is revoked, the newest token included.
    await expect
      .poll(async () => (await token(ctx, refresh(tokens.body.refresh_token), { basic: client })).body.error_description, {
        message: 'a replay past the grace interval revokes the family',
        timeout: 30_000,
        intervals: [1_000],
      })
      .toMatch(/has been revoked/)
    expectOAuthError(await token(ctx, refresh(second.body.refresh_token), { basic: client }), 400, 'invalid_grant')
    await ctx.dispose()
  })

  test('P-OAU-41 simultaneous refreshes of one token: exactly one succeeds (no forked token family)', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rc' }), client)
    const results = await Promise.all([1, 2, 3].map(() => token(ctx, refresh(tokens.body.refresh_token), { basic: client })))
    expect(results.filter((r) => r.status === 200), JSON.stringify(results.map((r) => r.body.error ?? 'ok'))).toHaveLength(1)
    await ctx.dispose()
  })

  test('P-OAU-42 scope: a refresh may narrow the scope, never widen it', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rs' }), client, 'openid profile offline_access')
    const wider = await token(ctx, refresh(tokens.body.refresh_token, { scope: 'openid profile email offline_access' }), { basic: client })
    expectOAuthError(wider, 400, 'invalid_scope')
    // Refused, so the token is still good.
    const narrower = await token(ctx, refresh(tokens.body.refresh_token, { scope: 'openid' }), { basic: client })
    expect(narrower.status, JSON.stringify(narrower.body)).toBe(200)
    expect(narrower.body.scope).toBe('openid')
    await ctx.dispose()
  })

  test('P-OAU-43 a refresh token is bound to its client and to a live, active user', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-rb' })
    const owner = await createClient(operator)
    const other = await createClient(operator)
    const { tokens } = await issueTokens(ctx, user, owner)
    expectOAuthError(await token(ctx, refresh(tokens.body.refresh_token), { basic: other }), 400, 'invalid_grant')
    // Wrong credentials never reach the grant.
    expectOAuthError(await token(ctx, refresh(tokens.body.refresh_token), { basic: { ...owner, secret: 'nope' } }), 401, 'invalid_client')
    // The owner can still use it: the failures above did not burn it.
    const ok = await token(ctx, refresh(tokens.body.refresh_token), { basic: owner })
    expect(ok.status, JSON.stringify(ok.body)).toBe(200)
    // Suspending the user ends refreshing.
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    const refused = await token(ctx, refresh(ok.body.refresh_token), { basic: owner })
    expect(refused.status, JSON.stringify(refused.body)).toBe(400)
    expect(['invalid_grant', 'access_denied']).toContain(refused.body.error)
    await ctx.dispose()
  })

  test('P-OAU-44 request errors: missing, unknown and malformed refresh tokens; a client not registered for the grant', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const auth = { basic: client }
    expectOAuthError(await token(ctx, { grant_type: 'refresh_token' }, auth), 400, 'invalid_request')
    for (const value of ['unknown', 'x'.repeat(5000), '   ', 'ü'.repeat(40)]) {
      const res = await token(ctx, refresh(value), auth)
      expect(res.status, JSON.stringify(value.slice(0, 20))).toBe(400)
      expect(['invalid_grant', 'invalid_request']).toContain(res.body.error)
    }
    // An access token is not a refresh token.
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-rg' }), client)
    expectOAuthError(await token(ctx, refresh(tokens.body.access_token), auth), 400, 'invalid_grant')
    // A client without the refresh_token grant.
    const noRefresh = await createClient(operator, { grants: ['authorization_code'] })
    const res = await token(ctx, refresh(tokens.body.refresh_token), { basic: noRefresh })
    expect(res.status).toBeGreaterThanOrEqual(400)
    expect(['unauthorized_client', 'invalid_grant']).toContain(res.body.error)
    // A user's own session token is not a client credential.
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-rh' }), client.id)
    expect((await post(ctx, '/api/v1/oauth/token', refresh(tokens.body.refresh_token), undefined, { Authorization: `Bearer ${bearer}` })).status).toBe(401)
    await ctx.dispose()
  })
})
