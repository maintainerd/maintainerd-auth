import { createHash } from 'node:crypto'
import { expect, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import {
  ASSERTION_TYPE,
  authorize,
  b64url,
  clientAssertion,
  createClient,
  decodeJwt,
  expectNoStore,
  expectOAuthError,
  ip,
  issueTokens,
  post,
  REDIRECT,
  rsaKeys,
  signIn,
  token,
} from './protocol'

// P-OAU-05, P-OAU-32…39: POST /api/v1/oauth/token, grant authorization_code
// (inventory §32 row 6a): RFC 6749 §4.1.3 / §5, RFC 7636, OIDC Core §3.1.3.

test.describe.configure({ timeout: 90_000 })

const exchange = (code: string, verifier: string, over: Record<string, string> = {}) => ({
  grant_type: 'authorization_code',
  code,
  redirect_uri: REDIRECT,
  code_verifier: verifier,
  ...over,
})

test.describe('token: authorization_code', () => {
  test('P-OAU-05 success: the RFC 6749 §5.1 shape, an ID token that carries the request, nothing cached', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens, auth } = await issueTokens(ctx, await readyUser({ label: 'qa-tk' }), client)
    expectNoStore(tokens)
    expect(tokens.headers['content-type']).toContain('application/json')
    expect(tokens.body).toMatchObject({ token_type: 'Bearer', scope: 'openid profile email offline_access' })
    expect(tokens.body.expires_in).toBeGreaterThan(0)
    expect(tokens.body.refresh_token).toBeTruthy()
    expect(tokens.body, 'a token answer is the bare RFC shape, not the API envelope').not.toHaveProperty('success')

    const access = decodeJwt(tokens.body.access_token)
    expect(access.header.typ).toBe('at+jwt') // RFC 9068
    expect(access.claims).toMatchObject({ aud: client.id, client_id: client.id, scope: tokens.body.scope })
    expect(access.claims.exp - access.claims.iat).toBe(tokens.body.expires_in)

    const id = decodeJwt(tokens.body.id_token)
    expect(id.claims).toMatchObject({ aud: client.id, nonce: auth.nonce, sub: access.claims.sub, acr: '1', amr: ['pwd'] })
    for (const claim of ['iss', 'exp', 'iat', 'auth_time', 'at_hash', 'sid']) expect(id.claims, claim).toHaveProperty(claim)
    await ctx.dispose()
  })

  test('P-OAU-32 client authentication: basic, post and none work; a wrong or missing secret is invalid_client', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-ca' })
    const confidential = await createClient(operator)
    const bearer = await signIn(ctx, user, confidential.id)
    const code = async () => authorize(ctx, bearer, confidential.id)

    for (const auth of [{ basic: confidential }, { post: confidential }]) {
      const a = await code()
      const res = await token(ctx, exchange(a.code, a.verifier), auth)
      expect(res.status, JSON.stringify(res.body)).toBe(200)
    }
    const wrong = { ...confidential, secret: `${confidential.secret}x` }
    for (const [label, auth] of [['wrong basic', { basic: wrong }], ['wrong post', { post: wrong }]] as const) {
      const a = await code()
      const res = await token(ctx, exchange(a.code, a.verifier), auth)
      expectOAuthError(res, 401, 'invalid_client')
      expectNoStore(res)
      if (label === 'wrong basic') expect(res.headers['www-authenticate'], 'RFC 6749 §5.2: 401 with Basic carries the challenge').toMatch(/^Basic/)
      // The failed attempt did not burn the code: the right credentials still redeem it.
      expect((await token(ctx, exchange(a.code, a.verifier), { basic: confidential })).status).toBe(200)
    }
    const a = await code()
    expectOAuthError(await token(ctx, exchange(a.code, a.verifier), { none: confidential.id }), 401, 'invalid_client') // a confidential client may not use none
    expectOAuthError(await token(ctx, exchange(a.code, a.verifier)), 401, 'invalid_client') // no client at all
    expectOAuthError(await token(ctx, exchange(a.code, a.verifier), { none: 'no-such-client' }), 401, 'invalid_client')

    // A public client authenticates with its id alone, and holds no secret to send.
    const spa = await createClient(operator, { type: 'spa' })
    const spaBearer = await signIn(ctx, user, spa.id)
    const s = await authorize(ctx, spaBearer, spa.id)
    expect((await token(ctx, exchange(s.code, s.verifier), { none: spa.id })).status).toBe(200)
    await ctx.dispose()
  })

  test('P-OAU-33 private_key_jwt and client_secret_jwt: a valid assertion works; wrong key, audience, issuer, expiry and a reused jti do not', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-jw' })
    const keys = rsaKeys()
    const pk = await createClient(operator, { authMethod: 'private_key_jwt', extraConfig: { jwks: { keys: [keys.jwk] } } })
    const sj = await createClient(operator, { authMethod: 'client_secret_jwt' })
    const run = async (client: typeof pk, assertion: string) => {
      const bearer = await signIn(ctx, user, client.id)
      const a = await authorize(ctx, bearer, client.id)
      return token(ctx, { ...exchange(a.code, a.verifier), client_id: client.id, client_assertion_type: ASSERTION_TYPE, client_assertion: assertion })
    }
    const good = (extra = {}) => clientAssertion({ clientId: pk.id, key: keys.privateKey, kid: 'qa-key-1', ...extra })
    expect((await run(pk, good())).status).toBe(200)
    expect((await run(sj, clientAssertion({ clientId: sj.id, alg: 'HS256', secret: sj.secret! }))).status).toBe(200)

    const refused: [string, string][] = [
      ['signed by another key', clientAssertion({ clientId: pk.id, key: rsaKeys().privateKey })],
      ['audience is another server', good({ aud: 'https://evil.example' })],
      ['issuer is another client', good({ iss: 'someone-else' })],
      ['subject is another client', good({ sub: 'someone-else' })],
      ['lifetime beyond the maximum', good({ expInSeconds: 3600 })],
      ['expired', good({ expInSeconds: -120 })],
    ]
    for (const [label, assertion] of refused) {
      const res = await run(pk, assertion)
      expect(res.status, `${label}: ${JSON.stringify(res.body)}`).toBe(401)
      expect(res.body.error, label).toBe('invalid_client')
    }
    // A shared-secret assertion signed with the wrong secret, and one with the wrong algorithm for the method.
    expectOAuthError(await run(sj, clientAssertion({ clientId: sj.id, alg: 'HS256', secret: 'wrong-secret-wrong-secret-wrong' })), 401, 'invalid_client')
    expectOAuthError(await run(sj, clientAssertion({ clientId: sj.id, key: keys.privateKey })), 401, 'invalid_client')
    // Replay: the same jti twice (RFC 7523 §3, jti).
    const jti = b64url(Buffer.from(`jti-${Date.now()}`))
    expect((await run(pk, good({ jti }))).status).toBe(200)
    const replay = await run(pk, good({ jti }))
    expectOAuthError(replay, 401, 'invalid_client')
    // The assertion type must be the jwt-bearer URN.
    const bearer = await signIn(ctx, user, pk.id)
    const a = await authorize(ctx, bearer, pk.id)
    const wrongType = await token(ctx, { ...exchange(a.code, a.verifier), client_id: pk.id, client_assertion_type: 'urn:example:other', client_assertion: good() })
    expectOAuthError(wrongType, 401, 'invalid_client')
    await ctx.dispose()
  })

  test('P-OAU-34 PKCE at the token endpoint: no verifier, a wrong one, the challenge itself, a malformed one', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-pt' }), client.id)
    const none = { none: client.id }
    const fresh = () => authorize(ctx, bearer, client.id)

    let a = await fresh()
    const missing = await token(ctx, { grant_type: 'authorization_code', code: a.code, redirect_uri: REDIRECT }, none)
    expect([400], JSON.stringify(missing.body)).toContain(missing.status)
    expect(['invalid_request', 'invalid_grant']).toContain(missing.body.error)
    expect((await token(ctx, exchange(a.code, a.verifier), none)).status, 'the code is still good after a refused attempt').toBe(200)

    a = await fresh()
    expectOAuthError(await token(ctx, exchange(a.code, 'a'.repeat(43)), none), 400, 'invalid_grant')
    // `plain` would accept the challenge as the verifier: S256 must not.
    const challenge = b64url(createHash('sha256').update(a.verifier).digest())
    expectOAuthError(await token(ctx, exchange(a.code, challenge), none), 400, 'invalid_grant')
    // RFC 7636 §4.1: the verifier is 43 to 128 unreserved characters.
    for (const verifier of ['short', 'a'.repeat(42), 'a'.repeat(129), `${'a'.repeat(42)}!`, `${'a'.repeat(40)} ab`]) {
      const res = await token(ctx, exchange(a.code, verifier), none)
      expect(res.status, `${verifier.length} chars: ${JSON.stringify(res.body)}`).toBe(400)
      expect(['invalid_request', 'invalid_grant']).toContain(res.body.error)
    }
    expect((await token(ctx, exchange(a.code, a.verifier), none)).status).toBe(200)
    await ctx.dispose()
  })

  test('P-OAU-35 redirect_uri at the token endpoint is the one the code was issued for, matched exactly', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa', redirectUris: [REDIRECT, `${REDIRECT}2`] })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-tr' }), client.id)
    const a = await authorize(ctx, bearer, client.id)
    const variants = [`${REDIRECT}/`, `${REDIRECT}?x=1`, 'https://rp.e2e.localhost:4002/CB', 'https://evil.example/cb', `${REDIRECT}2` /* registered, but not the one used */, '']
    for (const redirect_uri of variants) {
      const res = await token(ctx, exchange(a.code, a.verifier, { redirect_uri }), { none: client.id })
      expect(res.status, `${JSON.stringify(redirect_uri)}: ${JSON.stringify(res.body)}`).toBe(400)
      expect(['invalid_grant', 'invalid_request'], JSON.stringify(redirect_uri)).toContain(res.body.error)
    }
    const missing = await token(ctx, { grant_type: 'authorization_code', code: a.code, code_verifier: a.verifier }, { none: client.id })
    expect(missing.status).toBe(400)
    // The right one still redeems it.
    expect((await token(ctx, exchange(a.code, a.verifier), { none: client.id })).status).toBe(200)
    await ctx.dispose()
  })

  test('P-OAU-36 a code is single use: the replay is invalid_grant and the tokens it produced are revoked', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const { tokens, auth } = await issueTokens(ctx, await readyUser({ label: 'qa-rp' }), client)
    const replay = await token(ctx, exchange(auth.code, auth.verifier), { basic: client })
    expectOAuthError(replay, 400, 'invalid_grant')
    expectNoStore(replay)
    // RFC 6749 §4.1.2: when a code is replayed the server SHOULD revoke the tokens it already issued.
    const introspect = await post(ctx, '/api/v1/oauth/introspect', { token: tokens.body.access_token }, { basic: client })
    expect(introspect.body, 'the access token from the first exchange').toEqual({ active: false })
    const refresh = await token(ctx, { grant_type: 'refresh_token', refresh_token: tokens.body.refresh_token }, { basic: client })
    expectOAuthError(refresh, 400, 'invalid_grant')
    await ctx.dispose()
  })

  test('P-OAU-37 two simultaneous exchanges of one code: exactly one wins', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-dc' }), client.id)
    const a = await authorize(ctx, bearer, client.id)
    const results = await Promise.all([1, 2, 3].map(() => token(ctx, exchange(a.code, a.verifier), { basic: client })))
    expect(results.filter((r) => r.status === 200), JSON.stringify(results.map((r) => r.body.error ?? 'ok'))).toHaveLength(1)
    for (const r of results.filter((r) => r.status !== 200)) expectOAuthError(r, 400, 'invalid_grant')
    await ctx.dispose()
  })

  test('P-OAU-38 a code belongs to the client and the user it was issued to', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-cb' })
    const owner = await createClient(operator)
    const other = await createClient(operator)
    const bearer = await signIn(ctx, user, owner.id)
    const a = await authorize(ctx, bearer, owner.id)
    // Another (authenticated) client presents the owner's code.
    expectOAuthError(await token(ctx, exchange(a.code, a.verifier), { basic: other }), 400, 'invalid_grant')
    // The code was not consumed by the attempt of the wrong client.
    expect((await token(ctx, exchange(a.code, a.verifier), { basic: owner })).status).toBe(200)

    // A suspended user's outstanding code is worthless.
    const b = await authorize(ctx, bearer, owner.id)
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    const res = await token(ctx, exchange(b.code, b.verifier), { basic: owner })
    expect(res.status, JSON.stringify(res.body)).toBe(400)
    expect(['invalid_grant', 'access_denied']).toContain(res.body.error)
    await ctx.dispose()
  })

  test('P-OAU-39 request errors: grant_type, code and client parameters (B, C, D), the method and the grants a client may use', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator)
    const auth = { basic: client }
    expectOAuthError(await token(ctx, {}, auth), 400, 'invalid_request') // grant_type missing
    expectOAuthError(await token(ctx, { grant_type: 'authorization_code' }, auth), 400, 'invalid_request') // code missing
    for (const grant_type of ['password', 'implicit', 'AUTHORIZATION_CODE', 'urn:ietf:params:oauth:grant-type:saml2-bearer']) {
      expectOAuthError(await token(ctx, { grant_type }, auth), 400, 'unsupported_grant_type')
    }
    // grant_type is read from the body only: in the query string it does not exist.
    const inQuery = await ctx.post('/api/v1/oauth/token?grant_type=client_credentials', { form: {}, headers: { ...ip(), Authorization: `Basic ${Buffer.from(`${client.id}:${client.secret}`).toString('base64')}` } })
    expect(inQuery.status()).toBe(400)
    // Over-long input is a clean 4xx, never a 5xx.
    for (const form of [exchange('c'.repeat(5000), 'v'.repeat(5000)), { ...exchange('x', 'y'), redirect_uri: `https://rp.e2e.localhost:4002/${'p'.repeat(5000)}` }]) {
      const res = await token(ctx, form, auth)
      expect(res.status, JSON.stringify(res.body).slice(0, 200)).toBeLessThan(500)
      expect(res.status).toBeGreaterThanOrEqual(400)
    }
    const huge = await token(ctx, exchange('x', 'y'), { basic: { ...client, id: 'i'.repeat(2000) } })
    expect([400, 401]).toContain(huge.status)
    // Only POST.
    expect((await ctx.get('/api/v1/oauth/token')).status()).toBe(405)
    // A client uses only the grants it is registered for.
    const noGrant = await createClient(operator, { grants: ['refresh_token'] })
    const user = await readyUser({ label: 'qa-gr' })
    const bearer = await signIn(ctx, user, noGrant.id)
    const a = await authorize(ctx, bearer, noGrant.id).catch(() => undefined)
    if (a) expect((await token(ctx, exchange(a.code, a.verifier), { basic: noGrant })).body.error).toBe('unauthorized_client')
    // A suspended client is no client.
    const inactive = await createClient(operator)
    await operator.api('PUT', `/api/v1/clients/${inactive.uuid}/status`, { status: 'inactive' })
    expectOAuthError(await token(ctx, { grant_type: 'client_credentials' }, { basic: inactive }), 401, 'invalid_client')
    await ctx.dispose()
  })
})
