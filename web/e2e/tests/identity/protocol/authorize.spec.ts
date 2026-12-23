import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { RP } from '../../../lib/seed'
import { api, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { authorize, authorizeRaw, b64url, createClient, expectNoStore, expectOAuthError, pkce, REDIRECT, signIn, token } from './protocol'

// P-OAU-03, P-OAU-21…29: GET /api/v1/oauth/authorize (inventory §32 row 4).
// The hosted login calls it with the user's session; a relying party's browser
// reaches it through /oauth/authorize on the identity host. Here the runner is
// the hosted login: it signs the user in with the API and passes the bearer.

test.describe.configure({ timeout: 90_000 })

interface Answer {
  status: number
  headers: Record<string, string>
  body: Record<string, any> // eslint-disable-line @typescript-eslint/no-explicit-any
}

async function answer(res: Awaited<ReturnType<typeof authorizeRaw>>): Promise<Answer> {
  return { status: res.status(), headers: res.headers(), body: await res.json() }
}

/** The error an authorize call hands back to the relying party, as the redirect the SPA is told to follow. */
function redirectError(a: Answer): URLSearchParams {
  expect(a.status, JSON.stringify(a.body)).toBe(200)
  const url = new URL(a.body.data.redirect_uri)
  expect(`${url.origin}${url.pathname}`).toBe(REDIRECT)
  return url.searchParams
}

test.describe('authorize', () => {
  test('P-OAU-03 code flow: the code and the state come back on the registered redirect_uri, nothing is cached', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const user = await readyUser({ label: 'qa-az' })
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, user, client.id)
    const { challenge } = pkce()
    const res = await answer(await authorizeRaw(ctx, bearer, { client_id: client.id, state: 'st-1', nonce: 'n-1', code_challenge: challenge }))
    expect(res.status).toBe(200)
    expect(res.headers['cache-control']).toContain('no-store')
    expect(res.headers.pragma).toBe('no-cache')
    const url = new URL(res.body.data.redirect_uri)
    expect(`${url.origin}${url.pathname}`).toBe(REDIRECT)
    expect(url.searchParams.get('state')).toBe('st-1')
    expect(url.searchParams.get('code')).toMatch(/^[\w-]{20,}$/)
    expect(url.searchParams.get('error')).toBeNull()
    // The code is one-time and bound to this client: a second authorize mints a different one.
    const again = await authorize(ctx, bearer, client.id)
    expect(again.code).not.toBe(url.searchParams.get('code'))
    await ctx.dispose()
  })

  test('P-OAU-21 redirect_uri is matched exactly: slash, case, query, fragment, port, host, scheme, prefix, userinfo, dot segments', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-ru' }), client.id)
    const variants: Record<string, string> = {
      'trailing slash': `${REDIRECT}/`,
      'upper case path': `${RP}/CB`,
      'upper case host': 'https://RP.e2e.localhost:4002/cb',
      'added query': `${REDIRECT}?x=1`,
      'added fragment': `${REDIRECT}#x`,
      'other port': 'https://rp.e2e.localhost:4003/cb',
      'other host': 'https://evil.example/cb',
      'subdomain': 'https://a.rp.e2e.localhost:4002/cb',
      'http scheme': 'http://rp.e2e.localhost:4002/cb',
      'path prefix': `${RP}/c`,
      'longer path': `${RP}/cb/x`,
      'userinfo': 'https://evil.example@rp.e2e.localhost:4002/cb',
      'dot segments': `${RP}/x/../cb`,
      'encoded dot': `${RP}/%2e/cb`,
      'protocol relative': '//evil.example/cb',
      'javascript scheme': 'javascript:alert(1)',
    }
    for (const [label, uri] of Object.entries(variants)) {
      const res = await answer(await authorizeRaw(ctx, bearer, { client_id: client.id, redirect_uri: uri, code_challenge: pkce().challenge, state: 's' }))
      // Never redirected to the unregistered address: a 400 for the user, with no redirect_uri to follow.
      expect(res.status, `${label}: ${JSON.stringify(res.body)}`).toBe(400)
      expect(res.body.error, label).toBe('invalid_request')
      expect(JSON.stringify(res.body), label).not.toContain('code=')
      expect(res.headers.location, label).toBeUndefined()
    }
    // The registered one still works.
    await authorize(ctx, bearer, client.id)
    await ctx.dispose()
  })

  test('P-OAU-22 PKCE is mandatory and S256 only: no challenge, plain, a too short or too long challenge', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-pk' }), client.id)
    const base = { client_id: client.id, state: 's' }

    const none = await answer(await authorizeRaw(ctx, bearer, { ...base, code_challenge: undefined, code_challenge_method: undefined }))
    const noneErr = redirectError(none)
    expect(noneErr.get('error')).toBe('invalid_request')
    expect(noneErr.get('error_description')).toMatch(/code_challenge/)
    expect(noneErr.get('code')).toBeNull()
    expect(noneErr.get('state')).toBe('s')

    const plain = await answer(await authorizeRaw(ctx, bearer, { ...base, code_challenge: 'a'.repeat(43), code_challenge_method: 'plain' }))
    expect(plain.status).toBe(400)
    expect(plain.body).toMatchObject({ error: 'invalid_request' })
    const noMethod = await answer(await authorizeRaw(ctx, bearer, { ...base, code_challenge: 'a'.repeat(43), code_challenge_method: undefined }))
    expect([200, 400]).toContain(noMethod.status)
    if (noMethod.status === 200) expect(new URL(noMethod.body.data.redirect_uri).searchParams.get('code'), 'a missing method must not fall back to plain').toBeNull()

    // RFC 7636 §4.2: 43 to 128 characters.
    for (const [len, ok] of [[42, false], [43, true], [128, true], [129, false]] as const) {
      const res = await answer(await authorizeRaw(ctx, bearer, { ...base, code_challenge: 'a'.repeat(len) }))
      expect(res.status === 200, `challenge of ${len} characters: ${JSON.stringify(res.body)}`).toBe(ok)
      if (!ok) expect(res.body.error).toBe('invalid_request')
    }
    await ctx.dispose()
  })

  test('P-OAU-23 request and request_uri are refused: JWT request objects, RP-hosted request_uri and unknown PAR references', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-rq' }), client.id)
    const { challenge } = pkce()
    const object = `${b64url('{"alg":"none"}')}.${b64url(JSON.stringify({ scope: 'openid', redirect_uri: 'https://evil.example/cb' }))}.`
    const jwt = await answer(await authorizeRaw(ctx, bearer, { client_id: client.id, request: object, code_challenge: challenge, state: 's' }))
    expect(redirectError(jwt).get('error')).toBe('request_not_supported')
    for (const uri of ['https://evil.example/request.jwt', 'urn:ietf:params:oauth:request_uri:not-a-par', 'urn:ietf:params:oauth:request-uri:does-not-exist']) {
      const res = await answer(await authorizeRaw(ctx, bearer, { client_id: client.id, request_uri: uri, code_challenge: challenge, state: 's' }))
      expect(res.status, uri).toBe(400)
      expect(res.body.error, uri).toBe('invalid_request')
    }
    await ctx.dispose()
  })

  test('P-OAU-24 parameter validation: missing, wrongly formatted and over-long parameters', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-pv' }), client.id)
    const base = { client_id: client.id, code_challenge: pkce().challenge, state: 's' }
    const cases: [string, Record<string, string | undefined>, RegExp][] = [
      ['client_id missing (B)', { client_id: undefined }, /client_id is required/],
      ['response_type missing (B)', { response_type: undefined }, /response_type/],
      ['redirect_uri missing (B)', { redirect_uri: undefined }, /redirect_uri/],
      ['response_type=token (C)', { response_type: 'token' }, /response_type must be 'code'/],
      ['response_type=code token (C)', { response_type: 'code token' }, /response_type/],
      ['response_type=id_token (C)', { response_type: 'id_token' }, /response_type/],
      ['unknown client_id (C)', { client_id: 'does-not-exist' }, /unknown or inactive client/],
      ['prompt=bogus (C)', { prompt: 'bogus' }, /prompt must be/],
      ['max_age=abc (C)', { max_age: 'abc' }, /max_age/],
      ['max_age=-1 (C)', { max_age: '-1' }, /max_age/],
      ['state of 513 characters (D)', { state: 's'.repeat(513) }, /state must not exceed 512/],
      ['nonce of 513 characters (D)', { nonce: 'n'.repeat(513) }, /nonce must not exceed 512/],
    ]
    for (const [label, over, message] of cases) {
      const res = await answer(await authorizeRaw(ctx, bearer, { ...base, ...over }))
      expect(res.status, `${label}: ${JSON.stringify(res.body)}`).toBe(400)
      expect(res.body.error, label).toBe('invalid_request')
      expect(res.body.error_description, label).toMatch(message)
      expect(res.body, label).not.toHaveProperty('success')
      expect(res.headers['cache-control'], label).toContain('no-store')
    }
    // The boundaries that are accepted.
    for (const over of [{ state: 's'.repeat(512) }, { nonce: 'n'.repeat(512) }, { state: undefined }, { state: 'ü'.repeat(100) }]) {
      const res = await answer(await authorizeRaw(ctx, bearer, { ...base, ...over }))
      expect(res.status, JSON.stringify(over)).toBe(200)
    }
    await ctx.dispose()
  })

  test('P-OAU-25 scope: one outside the client allowlist is refused to the redirect_uri as invalid_scope', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa', scopes: ['openid', 'profile'] })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-sc' }), client.id)
    const denied = redirectError(await answer(await authorizeRaw(ctx, bearer, { client_id: client.id, scope: 'openid email', code_challenge: pkce().challenge, state: 's' })))
    expect(denied.get('error')).toBe('invalid_scope')
    expect(denied.get('state')).toBe('s')
    expect(denied.get('code')).toBeNull()
    const ok = await authorize(ctx, bearer, client.id, { scope: 'openid profile' })
    expect(ok.code).toBeTruthy()
    await ctx.dispose()
  })

  test('P-OAU-26 prompt, max_age and acr_values: none without a session, none with one, an acr the session cannot meet', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-pm' }), client.id)
    const base = { client_id: client.id, code_challenge: pkce().challenge, state: 's' }
    // No session: 401 login_required for the hosted login to act on; with prompt=none the RP gets the error (OIDC Core §3.1.2.6).
    const anonymous = await answer(await authorizeRaw(ctx, undefined, base))
    expect(anonymous.status).toBe(401)
    expect(anonymous.body.error).toBe('login_required')
    const silent = redirectError(await answer(await authorizeRaw(ctx, undefined, { ...base, prompt: 'none' })))
    expect(silent.get('error')).toBe('login_required')
    expect(silent.get('state')).toBe('s')
    // A live session satisfies prompt=none and a generous max_age.
    for (const over of [{ prompt: 'none' }, { max_age: '3600' }]) {
      const res = await answer(await authorizeRaw(ctx, bearer, { ...base, ...over }))
      expect(res.status, JSON.stringify(over)).toBe(200)
      expect(new URL(res.body.data.redirect_uri).searchParams.get('code'), JSON.stringify(over)).toBeTruthy()
    }
    // prompt=login and select_account (there is no account chooser) demand a sign-in after the request:
    // the session that already exists must not answer (OIDC Core §3.1.2.1).
    for (const prompt of ['login', 'select_account']) {
      const res = await answer(await authorizeRaw(ctx, bearer, { ...base, prompt }))
      expect(res.status, prompt).toBe(401)
      expect(res.body.error, prompt).toBe('login_required')
    }
    // An acr=1 session cannot satisfy acr_values=2: the hosted login must step up.
    const acr = await answer(await authorizeRaw(ctx, bearer, { ...base, acr_values: '2' }))
    expect(acr.status).toBe(403)
    expect(acr.body.error).toBe('step_up_required')
    await ctx.dispose()
  })

  test('P-OAU-27 consent: a client that requires it gets a challenge, and prompt=none answers consent_required to the RP', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa', requireConsent: true })
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-cs' }), client.id)
    const base = { client_id: client.id, code_challenge: pkce().challenge, state: 's' }
    const challenge = await answer(await authorizeRaw(ctx, bearer, base))
    expect(challenge.status).toBe(200)
    expect(challenge.body.data.consent_challenge).toMatch(/^[0-9a-f-]{36}$/)
    expect(challenge.body.data.redirect_uri).toBe('')
    const silent = redirectError(await answer(await authorizeRaw(ctx, bearer, { ...base, prompt: 'none' })))
    expect(silent.get('error')).toBe('consent_required')
    expect(silent.get('code')).toBeNull()
    await ctx.dispose()
  })

  test('P-OAU-28 a tenant boundary: another tenant’s user cannot get a code from this tenant’s client', async ({ operator, otherTenant }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { type: 'spa' })
    const res = await ctx.post(`/api/v1/login?client_id=${client.id}`, { data: { username: otherTenant.user.username, password: 'E2e-Strong-Passw0rd!-x9' } })
    expect(res.status()).toBe(401)
    expect(await res.text()).not.toContain('access_token')
    // Nor can the forged bearer of nobody.
    const forged = await answer(await authorizeRaw(ctx, `${b64url('{"alg":"none"}')}.${b64url('{"sub":"x"}')}.`, { client_id: client.id, code_challenge: pkce().challenge }))
    expect(forged.status).toBe(401)
    expect(JSON.stringify(forged.body)).not.toContain('code=')
    await ctx.dispose()
  })
})

test.describe('authorize in the browser', () => {
  test('P-OAU-29 an unusable authorization request shows a readable error page, not the redirect: no raw keys, keyboard reachable', async ({ page, operator }) => {
    const client = await createClient(operator, { type: 'spa' })
    const query = new URLSearchParams({
      response_type: 'code',
      client_id: client.id,
      redirect_uri: 'https://evil.example/cb',
      scope: 'openid',
      state: 's',
      code_challenge: pkce().challenge,
      code_challenge_method: 'S256',
    })
    await page.goto(`${IDENTITY}/oauth/authorize?${query}`)
    const alert = page.getByRole('alert')
    await expect(alert).toBeVisible()
    await expect(alert).toContainText(/redirect_uri/i)
    expect(new URL(page.url()).origin, 'the browser stays on the identity host').toBe(IDENTITY)
    await expectNoRawTranslationKeys(page, 'authorize error page')
    // Keyboard only: the page offers a way out that Tab reaches.
    await page.keyboard.press('Tab')
    await expect(page.locator(':focus')).toBeVisible()
  })

  test('P-OAU-31 the authorize error page passes axe (WCAG 2.1 A/AA)', async ({ page, operator }) => {
    knownBug('UIX-245', 'the hosted-login footer text fails colour contrast (2.96:1)')
    const client = await createClient(operator, { type: 'spa' })
    await page.goto(`${IDENTITY}/oauth/authorize?response_type=code&client_id=${client.id}&redirect_uri=https://evil.example/cb&code_challenge=${pkce().challenge}&code_challenge_method=S256&scope=openid&state=s`)
    await expect(page.getByRole('alert')).toBeVisible()
    await expectAccessible(page, 'authorize error page')
  })

  test('P-OAU-30 the code leaves only through the registered redirect_uri: the browser lands on it, the code is exchangeable once', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-br' })
    const client = await createClient(operator, { type: 'spa' })
    const { verifier, challenge } = pkce()
    const state = b64url(randomBytes(8))
    await page.goto(
      `${IDENTITY}/oauth/authorize?${new URLSearchParams({ response_type: 'code', client_id: client.id, redirect_uri: REDIRECT, scope: 'openid', state, code_challenge: challenge, code_challenge_method: 'S256' })}`,
    )
    await page.getByLabel('Email or username').fill(user.username)
    await page.getByRole('textbox', { name: 'Password' }).fill(user.password)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(new RegExp(`^${RP}/cb\\?`))
    const params = new URL(page.url()).searchParams
    expect(params.get('state')).toBe(state)
    const ctx = await api(IDENTITY_API)
    const first = await token(ctx, { grant_type: 'authorization_code', code: params.get('code')!, redirect_uri: REDIRECT, code_verifier: verifier }, { none: client.id })
    expect(first.status, JSON.stringify(first.body)).toBe(200)
    const replay = await token(ctx, { grant_type: 'authorization_code', code: params.get('code')!, redirect_uri: REDIRECT, code_verifier: verifier }, { none: client.id })
    expectOAuthError(replay, 400, 'invalid_grant')
    expectNoStore(replay)
    await ctx.dispose()
  })
})
