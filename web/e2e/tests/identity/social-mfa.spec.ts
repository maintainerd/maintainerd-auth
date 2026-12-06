import { createHash } from 'node:crypto'
import type { Page, Route } from '@playwright/test'
import { RelyingParty } from '../../lib/rp'
import { RP } from '../../lib/seed'
import { IDENTITY } from '../../lib/stack'
import { expect, test } from '../../lib/test'

// UIX-118: social sign-in + MFA, the hosted login's half of it.
//
// The stack has no upstream IdP: the backend exchanges the upstream code from
// the server, and its IdP client refuses loopback and private addresses (SSRF
// guard, internal/idp/http_client.go), so a fake IdP on this machine cannot
// answer. The server's half (broker session, MFA challenge, OAU-006) is pinned
// by the Go tests. Here the browser runs the real SPA and the real stack, and
// Playwright answers only what an upstream sign-in would have produced, in the
// shapes the backend sends them: the broker redirect, the upstream round trip,
// the MFA verify, and the authorize answers of the session it would create.
// What is asserted is the SPA's own work: it brokers through its first-party
// client with PKCE, renders the MFA step the broker asked for, sends the
// challenge, resumes the original request, and checks state on the way back.

const IDP = 'e2e-upstream'
const UPSTREAM = 'https://upstream.e2e.localhost:4003'
const s256 = (verifier: string) => createHash('sha256').update(verifier).digest('base64url')
const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
const redirect = (route: Route, location: string) => route.fulfill({ status: 302, headers: { location } })
const apiPath = (url: URL, path: string) => url.origin === IDENTITY && url.pathname === `/api/v1${path}`

function account(username: string) {
  return {
    user_id: 'u-social',
    email: `${username}@e2e.test`,
    phone: '',
    email_verified: true,
    phone_verified: false,
    profiles: [{ profile_id: 'p-social', first_name: 'Social', last_name: 'E2E', display_name: 'Social E2E', default: true }],
    roles: [],
    permissions: [],
    tenant: { tenant_id: 't', name: 'e2e', display_name: 'E2E' },
  }
}

/** Answers what the broker leg of the backend would; returns what the SPA sent. */
async function upstreamWithMfa(page: Page, surfaceClient: string, rpClient: string) {
  const seen = {
    brokerAuthorize: undefined as URLSearchParams | undefined,
    mfaVerify: undefined as Record<string, unknown> | undefined,
    token: undefined as URLSearchParams | undefined,
    rpAuthorize: undefined as URLSearchParams | undefined,
  }
  let signedIn = false

  await page.route((url) => apiPath(url, '/oauth/authorize'), async (route) => {
    const query = new URL(route.request().url()).searchParams
    const client = query.get('client_id')
    // Before the second factor there is no session: the real server answers.
    if (!signedIn && !query.has('idp_hint')) return route.continue()
    if (client === surfaceClient && query.get('idp_hint') === IDP) {
      seen.brokerAuthorize = query
      return json(route, { success: true, data: { redirect_uri: `${UPSTREAM}/authorize?state=upstream-state` } })
    }
    if (signedIn && client === surfaceClient) {
      return json(route, { success: true, data: { redirect_uri: `${IDENTITY}/callback?code=surface-code&state=${query.get('state')}` } })
    }
    if (signedIn && client === rpClient) {
      seen.rpAuthorize = query
      return json(route, { success: true, data: { redirect_uri: `${RP}/cb?code=rp-code&state=${query.get('state')}` } })
    }
    return route.continue()
  })

  // The upstream IdP signs the user in and returns to the backend's broker
  // callback. By script, not a 302: Playwright does not route the request a
  // fulfilled redirect leads to.
  await page.route(`${UPSTREAM}/**`, (route) => {
    const callback = `${IDENTITY}/api/v1/oauth/callback/${IDP}?code=upstream-code&state=upstream-state`
    return route.fulfill({ contentType: 'text/html', body: `<script>location.replace(${JSON.stringify(callback)})</script>` })
  })
  // …which, for a client that requires MFA, sends the browser to the login MFA
  // step with the original authorize request as return_to (brokerMFARedirect).
  await page.route((url) => apiPath(url, `/oauth/callback/${IDP}`), (route) => {
    const authorize = new URLSearchParams(seen.brokerAuthorize)
    authorize.delete('idp_hint')
    const login = new URLSearchParams({
      client_id: surfaceClient,
      mfa_challenge: 'federated-challenge',
      mfa_methods: 'totp',
      mfa_totp_digits: '6',
      return_to: `/oauth/authorize?${authorize}`,
    })
    return redirect(route, `${IDENTITY}/login?${login}`)
  })

  await page.route((url) => apiPath(url, '/login/mfa/verify'), async (route) => {
    seen.mfaVerify = route.request().postDataJSON()
    signedIn = true
    return json(route, { success: true, data: { token_type: 'Bearer' } })
  })
  await page.route((url) => apiPath(url, '/oauth/token'), async (route) => {
    seen.token = new URLSearchParams(route.request().postData() ?? '')
    return json(route, { token_type: 'Bearer', expires_in: 300 })
  })
  await page.route((url) => apiPath(url, '/account'), (route) =>
    signedIn ? json(route, { success: true, data: account('social') }) : route.continue())

  return seen
}

test('social sign-in with MFA: broker, second factor, back to the relying party', async ({ page, seed }) => {
  const rp = new RelyingParty(page, seed.rpClientId)
  const seen = await upstreamWithMfa(page, seed.identityClientId, seed.rpClientId)

  await rp.authorize({ idp_hint: IDP })

  // The MFA step the broker asked for, and only that method.
  await expect(page.getByRole('heading', { name: 'Two-step verification' })).toBeVisible()
  // The bearer challenge leaves the address bar at once (UIX-114).
  await expect(page).not.toHaveURL(/mfa_challenge/)
  await page.getByRole('textbox', { name: 'Authenticator app code' }).fill('123456')
  await page.getByRole('button', { name: 'Verify' }).click()

  const callback = await rp.callback()
  expect(callback.get('code')).toBe('rp-code')

  // The identity app brokered through its own first-party client with PKCE…
  const broker = seen.brokerAuthorize!
  expect(broker.get('client_id')).toBe(seed.identityClientId)
  expect(broker.get('redirect_uri')).toBe(`${IDENTITY}/callback`)
  expect(broker.get('code_challenge_method')).toBe('S256')
  // …sent the challenge it was given with the code typed…
  expect(seen.mfaVerify).toMatchObject({ mfa_challenge_token: 'federated-challenge', method: 'totp', code: '123456' })
  // …redeemed its own code with the verifier behind that challenge…
  expect(seen.token!.get('code')).toBe('surface-code')
  expect(s256(seen.token!.get('code_verifier')!)).toBe(broker.get('code_challenge'))
  // …and resumed the relying party's original request, hint removed.
  expect(seen.rpAuthorize!.get('idp_hint')).toBeNull()
  expect(seen.rpAuthorize!.get('redirect_uri')).toBe(`${RP}/cb`)
})

test('social sign-in: a tampered state on the return leg never reaches the token endpoint', async ({ page, seed }) => {
  const seen = await upstreamWithMfa(page, seed.identityClientId, seed.rpClientId)
  // The surface authorize answers with someone else's state.
  const surfaceResume = (url: URL) =>
    apiPath(url, '/oauth/authorize') && url.searchParams.get('client_id') === seed.identityClientId && !url.searchParams.has('idp_hint')
  await page.route(surfaceResume, (route) =>
    json(route, { success: true, data: { redirect_uri: `${IDENTITY}/callback?code=surface-code&state=forged` } }))

  await new RelyingParty(page, seed.rpClientId).authorize({ idp_hint: IDP })
  await page.getByRole('textbox', { name: 'Authenticator app code' }).fill('123456')
  await page.getByRole('button', { name: 'Verify' }).click()

  await expect(page.getByRole('heading', { name: 'Authorization unavailable' })).toBeVisible()
  await expect(page.getByText('This sign-in request has expired or was already used. Please start again.')).toBeVisible()
  expect(seen.token).toBeUndefined()
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/callback`))
})
