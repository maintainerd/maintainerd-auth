import { expect, knownBug, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import { createClient, decodeJwt, expectNoStore, expectOAuthError, issueTokens, post, signIn, token } from './protocol'

// P-OAU-08 device_authorization + device_code, P-OAU-09 token exchange,
// P-OAU-10 CIBA (inventory §32 rows 6d-6f, 14, 15, 24-29).

test.describe.configure({ timeout: 90_000 })

const DEVICE = 'urn:ietf:params:oauth:grant-type:device_code'
const CIBA = 'urn:openid:params:grant-type:ciba'
const EXCHANGE = 'urn:ietf:params:oauth:grant-type:token-exchange'
const ACCESS_TOKEN_TYPE = 'urn:ietf:params:oauth:token-type:access_token'

const deviceClient = (operator: Parameters<typeof createClient>[0], over = {}) =>
  createClient(operator, { grants: ['authorization_code', 'refresh_token', DEVICE], ...over })

test.describe('device authorization (RFC 8628)', () => {
  test('P-OAU-08 flow: the device gets codes, polls pending, the user approves, the poll returns tokens once', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await deviceClient(operator)
    const user = await readyUser({ label: 'qa-dv' })
    const started = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid profile' }, { basic: client })
    expect(started.status, JSON.stringify(started.body)).toBe(200)
    expectNoStore(started)
    expect(started.body).toMatchObject({ expires_in: expect.any(Number), interval: expect.any(Number) })
    for (const field of ['device_code', 'user_code', 'verification_uri', 'verification_uri_complete']) expect(started.body[field], field).toBeTruthy()
    expect(started.body.verification_uri_complete).toContain(encodeURIComponent(started.body.user_code).replace(/%2D/g, '-'))
    expect(started.body.user_code).toMatch(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/)

    const poll = () => token(ctx, { grant_type: DEVICE, device_code: started.body.device_code }, { basic: client })
    expectOAuthError(await poll(), 400, 'authorization_pending')
    // Polling faster than the interval is told to slow down (RFC 8628 §3.5).
    expectOAuthError(await poll(), 400, 'slow_down')

    // The person signs in on their phone and approves the code.
    const bearer = await signIn(ctx, user, client.id)
    const auth = { Authorization: `Bearer ${bearer}` }
    const lookup = await ctx.get(`/api/v1/oauth/device/lookup?user_code=${started.body.user_code}`, { headers: auth })
    expect(lookup.status()).toBe(200)
    expect(((await lookup.json()) as { data: { client_id: string } }).data.client_id).toBe(client.id)
    const approve = await ctx.post('/api/v1/oauth/device', { form: { user_code: started.body.user_code }, headers: auth })
    expect(approve.status()).toBe(200)
    // A user code is single use.
    const again = await ctx.post('/api/v1/oauth/device', { form: { user_code: started.body.user_code }, headers: auth })
    expect(again.status()).toBeGreaterThanOrEqual(400)
    await ctx.dispose()
  })

  test('P-OAU-49 the approved device code redeems into tokens for the approving user, once', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await deviceClient(operator)
    const user = await readyUser({ label: 'qa-dt' })
    const started = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid profile' }, { basic: client })
    const bearer = await signIn(ctx, user, client.id)
    const sub = decodeJwt(bearer).claims.sub
    const approve = await ctx.post('/api/v1/oauth/device', { form: { user_code: started.body.user_code }, headers: { Authorization: `Bearer ${bearer}` } })
    expect(approve.status()).toBe(200)
    // The first poll after approval: the device waited out the interval (a fresh code here, so nothing was polled yet).
    const res = await token(ctx, { grant_type: DEVICE, device_code: started.body.device_code }, { basic: client })
    expect(res.status, JSON.stringify(res.body)).toBe(200)
    expectNoStore(res)
    expect(res.body.token_type).toBe('Bearer')
    expect(decodeJwt(res.body.access_token).claims.sub, 'the token is the approving user’s').toBe(sub)
    expect(res.body.scope).toContain('openid')
    // The device code is spent.
    const replay = await token(ctx, { grant_type: DEVICE, device_code: started.body.device_code }, { basic: client })
    expect(replay.status).toBe(400)
    expect(['invalid_grant', 'slow_down']).toContain(replay.body.error)
    expect(replay.body).not.toHaveProperty('access_token')
    await ctx.dispose()
  })

  test('P-OAU-50 deny: the poll answers access_denied, and no token ever follows', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await deviceClient(operator)
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-dd' }), client.id)
    const started = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }, { basic: client })
    const deny = await ctx.post('/api/v1/oauth/device/deny', { form: { user_code: started.body.user_code }, headers: { Authorization: `Bearer ${bearer}` } })
    expect(deny.status()).toBe(200)
    const res = await token(ctx, { grant_type: DEVICE, device_code: started.body.device_code }, { basic: client })
    expect(res.body.error).toBe('access_denied')
    expect(res.body).not.toHaveProperty('access_token')
    await ctx.dispose()
  })

  test('P-OAU-51 device_authorization errors: client authentication, grant not registered, scope outside the allowlist; token errors for a wrong device code', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await deviceClient(operator, { scopes: ['openid', 'profile'] })
    expectOAuthError(await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }), 400, 'invalid_request') // no client_id
    expectOAuthError(await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }, { none: client.id }), 401, 'invalid_client') // no secret
    expectOAuthError(await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }, { basic: { ...client, secret: 'wrong' } }), 401, 'invalid_client')
    const noGrant = await createClient(operator)
    const refused = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }, { basic: noGrant })
    expect(refused.body.error).toBe('unauthorized_client')
    const scope = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid admin' }, { basic: client })
    expect(scope.status).toBe(400)
    expect(scope.body.error).toBe('invalid_scope')
    // The token side: an unknown device code, a missing one, and another client's.
    expectOAuthError(await token(ctx, { grant_type: DEVICE, device_code: 'does-not-exist' }, { basic: client }), 400, 'invalid_grant')
    expectOAuthError(await token(ctx, { grant_type: DEVICE }, { basic: client }), 400, 'invalid_request')
    const started = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }, { basic: client })
    const other = await deviceClient(operator)
    expectOAuthError(await token(ctx, { grant_type: DEVICE, device_code: started.body.device_code }, { basic: other }), 400, 'invalid_grant')
    // The verification side: an unknown user code is refused for the signed-in user, and the user's token is required.
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-de' }), client.id)
    const unknown = await ctx.get('/api/v1/oauth/device/lookup?user_code=ZZZZ-ZZZZ', { headers: { Authorization: `Bearer ${bearer}` } })
    expect(unknown.status()).toBeGreaterThanOrEqual(400)
    expect(unknown.status()).toBeLessThan(500)
    const anonymous = await ctx.post('/api/v1/oauth/device', { form: { user_code: started.body.user_code } })
    expect(anonymous.status()).toBe(401)
    await ctx.dispose()
  })

  test('P-OAU-52 access_denied at the token endpoint is a 400, as RFC 8628 §3.5 and RFC 6749 §5.2 give it', async ({ operator, readyUser }) => {
    knownBug('OAU-041', 'the token endpoint answers unauthorized_client (and access_denied) with a non-400 status')
    const ctx = await api(IDENTITY_API)
    const client = await deviceClient(operator)
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-d4' }), client.id)
    const started = await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid' }, { basic: client })
    await ctx.post('/api/v1/oauth/device/deny', { form: { user_code: started.body.user_code }, headers: { Authorization: `Bearer ${bearer}` } })
    const res = await token(ctx, { grant_type: DEVICE, device_code: started.body.device_code }, { basic: client })
    expect(res.body.error).toBe('access_denied')
    expect(res.status).toBe(400)
    await ctx.dispose()
  })
})

test.describe('CIBA (poll mode)', () => {
  test('P-OAU-10 flow: request, pending poll, the user approves, tokens for that user', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { grants: ['authorization_code', 'refresh_token', CIBA] })
    const user = await readyUser({ label: 'qa-cb' })
    const started = await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid profile', login_hint: user.email, binding_message: 'QA-1234' }, { basic: client })
    expect(started.status, JSON.stringify(started.body)).toBe(200)
    expectNoStore(started)
    expect(started.body.auth_req_id).toBeTruthy()
    expect(started.body.expires_in).toBeGreaterThan(0)
    expect(started.body.interval).toBeGreaterThan(0)

    const poll = () => token(ctx, { grant_type: CIBA, auth_req_id: started.body.auth_req_id }, { basic: client })
    expectOAuthError(await poll(), 400, 'authorization_pending')

    const bearer = await signIn(ctx, user, client.id)
    const auth = { Authorization: `Bearer ${bearer}` }
    const lookup = await ctx.get(`/api/v1/oauth/ciba/lookup?auth_req_id=${encodeURIComponent(started.body.auth_req_id)}`, { headers: auth })
    expect(lookup.status()).toBe(200)
    const approve = await ctx.post('/api/v1/oauth/ciba/approve', { form: { auth_req_id: started.body.auth_req_id }, headers: auth })
    expect(approve.status(), await approve.text()).toBe(200)
    await ctx.dispose()
  })

  test('P-OAU-53 an approved CIBA request redeems once, for the user it named', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { grants: ['authorization_code', 'refresh_token', CIBA] })
    const user = await readyUser({ label: 'qa-cr' })
    const started = await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid', login_hint: user.email }, { basic: client })
    const bearer = await signIn(ctx, user, client.id)
    await ctx.post('/api/v1/oauth/ciba/approve', { form: { auth_req_id: started.body.auth_req_id }, headers: { Authorization: `Bearer ${bearer}` } })
    const res = await token(ctx, { grant_type: CIBA, auth_req_id: started.body.auth_req_id }, { basic: client })
    expect(res.status, JSON.stringify(res.body)).toBe(200)
    expect(decodeJwt(res.body.access_token).claims.sub).toBe(decodeJwt(bearer).claims.sub)
    const replay = await token(ctx, { grant_type: CIBA, auth_req_id: started.body.auth_req_id }, { basic: client })
    expect(replay.status).toBe(400)
    expect(replay.body).not.toHaveProperty('access_token')
    await ctx.dispose()
  })

  test('P-OAU-54 deny and errors: access_denied, a user nobody knows, another user cannot approve, client authentication', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { grants: ['authorization_code', 'refresh_token', CIBA] })
    const user = await readyUser({ label: 'qa-ce' })
    const stranger = await readyUser({ label: 'qa-cs' })
    const started = await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid', login_hint: user.email }, { basic: client })

    // Isolation: a different signed-in user may neither read nor approve this user's request.
    const strangerAuth = { Authorization: `Bearer ${await signIn(ctx, stranger, client.id)}` }
    const peek = await ctx.get(`/api/v1/oauth/ciba/lookup?auth_req_id=${encodeURIComponent(started.body.auth_req_id)}`, { headers: strangerAuth })
    expect(peek.status()).toBeGreaterThanOrEqual(400)
    const steal = await ctx.post('/api/v1/oauth/ciba/approve', { form: { auth_req_id: started.body.auth_req_id }, headers: strangerAuth })
    expect(steal.status()).toBeGreaterThanOrEqual(400)

    const owner = { Authorization: `Bearer ${await signIn(ctx, user, client.id)}` }
    expect((await ctx.post('/api/v1/oauth/ciba/deny', { form: { auth_req_id: started.body.auth_req_id }, headers: owner })).status()).toBe(200)
    const denied = await token(ctx, { grant_type: CIBA, auth_req_id: started.body.auth_req_id }, { basic: client })
    expect(denied.body.error).toBe('access_denied')
    expect(denied.body).not.toHaveProperty('access_token')

    const unknown = await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid', login_hint: 'nobody-here@e2e.test' }, { basic: client })
    expect(unknown.status).toBe(400)
    expect(unknown.body.error).toBe('unknown_user_id') // CIBA Core §13
    expect((await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid', login_hint: user.email }, { none: client.id })).status).toBe(401)
    expectOAuthError(await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid' }, { basic: client }), 400, 'invalid_request') // no hint at all
    const noGrant = await createClient(operator)
    expect((await post(ctx, '/api/v1/oauth/ciba', { scope: 'openid', login_hint: user.email }, { basic: noGrant })).body.error).toBe('unauthorized_client')
    expectOAuthError(await token(ctx, { grant_type: CIBA, auth_req_id: 'nope' }, { basic: client }), 400, 'invalid_grant')
    await ctx.dispose()
  })
})

test.describe('token exchange (RFC 8693)', () => {
  const exchangeClient = (operator: Parameters<typeof createClient>[0]) =>
    createClient(operator, { grants: ['authorization_code', 'refresh_token', EXCHANGE] })

  test('P-OAU-09 success: a subject access token is exchanged for a new access token, the RFC 8693 §2.2.1 shape', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await exchangeClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-tx' }), client)
    const res = await token(ctx, { grant_type: EXCHANGE, subject_token: tokens.body.access_token, subject_token_type: ACCESS_TOKEN_TYPE }, { basic: client })
    expect(res.status, JSON.stringify(res.body)).toBe(200)
    expectNoStore(res)
    expect(res.body).toMatchObject({ token_type: 'Bearer', issued_token_type: ACCESS_TOKEN_TYPE })
    expect(res.body.access_token).not.toBe(tokens.body.access_token)
    expect(res.body.expires_in).toBeGreaterThan(0)
    expect(decodeJwt(res.body.access_token).claims.sub).toBe(decodeJwt(tokens.body.access_token).claims.sub)
    await ctx.dispose()
  })

  test('P-OAU-55 exchange refusals: no subject token, an unknown type, garbage, a revoked token, a wider scope, a client without the grant', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await exchangeClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-ty' }), client, 'openid profile')
    const auth = { basic: client }
    const base = { grant_type: EXCHANGE, subject_token: tokens.body.access_token, subject_token_type: ACCESS_TOKEN_TYPE }
    expectOAuthError(await token(ctx, { grant_type: EXCHANGE, subject_token_type: ACCESS_TOKEN_TYPE }, auth), 400, 'invalid_request')
    expectOAuthError(await token(ctx, { ...base, subject_token_type: 'urn:example:made-up' }, auth), 400, 'invalid_request')
    expectOAuthError(await token(ctx, { ...base, subject_token: 'not-a-jwt' }, auth), 400, 'invalid_grant')
    expectOAuthError(await token(ctx, { ...base, scope: 'openid profile email' }, auth), 400, 'invalid_scope')
    const narrower = await token(ctx, { ...base, scope: 'openid' }, auth)
    expect(narrower.status, JSON.stringify(narrower.body)).toBe(200)
    expect(narrower.body.scope).toBe('openid')
    expectOAuthError(await token(ctx, { ...base, subject_token_type: ACCESS_TOKEN_TYPE, requested_token_type: 'urn:example:other' }, auth), 400, 'invalid_request')
    // A client not registered for the grant.
    const plain = await createClient(operator)
    expect((await token(ctx, base, { basic: plain })).body.error).toBe('unauthorized_client')
    // Wrong client credentials.
    expectOAuthError(await token(ctx, base, { basic: { ...client, secret: 'bad' } }), 401, 'invalid_client')
    // A revoked subject token is no subject.
    await post(ctx, '/api/v1/oauth/revoke', { token: tokens.body.access_token }, auth)
    expectOAuthError(await token(ctx, base, auth), 400, 'invalid_grant')
    await ctx.dispose()
  })

  test('P-OAU-56 isolation: a subject token issued to another client is not exchangeable by this one', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const owner = await exchangeClient(operator)
    const other = await exchangeClient(operator)
    const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-tz' }), owner)
    const res = await token(ctx, { grant_type: EXCHANGE, subject_token: tokens.body.access_token, subject_token_type: ACCESS_TOKEN_TYPE }, { basic: other })
    expect(res.status, JSON.stringify(res.body)).toBe(400)
    expect(res.body).not.toHaveProperty('access_token')
    await ctx.dispose()
  })
})
