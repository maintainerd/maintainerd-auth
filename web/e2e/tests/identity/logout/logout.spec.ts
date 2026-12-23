import type { Page } from '@playwright/test'
import { expectIdentityAccessible as expectAccessible, liveTenant, rpClient, tenantUser } from '../../../lib/qa/hosted'
import { expect, knownBug, pageFetch, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { RelyingParty } from '../../../lib/rp'
import { RP } from '../../../lib/seed'
import { expectExactlyOneWrite, rapidClick } from '../../../lib/qa/writes'
import { randomInt } from 'node:crypto'
import { clientIp, IDENTITY } from '../../../lib/stack'
import { LoginForm } from '../sign-in/sign-in'

// Identity › Logout (docs/qa/README.md, identity/logout I-OUT-01…29): the app's
// own sign-out, the RP-initiated end_session confirmation and the /logout
// landing. A form-less area: B, C, D and E do not apply.

const END_SESSION = /\/api\/v1\/oauth\/end_session$/
/** The account API's answer to the page's own session (the page must be on the identity origin). */
const accountStatus = (page: Page) => pageFetch(page, 'GET', '/api/v1/account').then((r) => r.status)

/** Whether the browser still holds a live session: the account page opens, or the sign-in form takes its place. */
async function isSignedIn(page: Page): Promise<boolean> {
  await page.goto(`${IDENTITY}/account/profile`)
  const form = page.getByRole('heading', { name: 'Welcome back' })
  const account = page.getByRole('button', { name: 'Sign out' })
  await expect(form.or(account)).toBeVisible()
  return account.isVisible()
}

/** Signs `user` in through a relying party of our own; returns the ID token the RP would hold. */
async function signedInThroughRp(page: Page, clientId: string, user: { username: string; password: string }) {
  const rp = new RelyingParty(page, clientId)
  await page.context().clearCookies()
  await rp.authorize()
  await new LoginForm(page).signIn(user)
  return { rp, ...(await rp.signedIn()) }
}

test.describe('logout', () => {
  test.describe.configure({ timeout: 60_000 })

  test('I-OUT-01 A: the account page\'s Sign out ends the session: the cookie is gone, the API says 401, Back does not bring it back', async ({ page, readyUser }) => {
    const user = await readyUser()
    await page.goto('/login')
    await new LoginForm(page).signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    expect(await accountStatus(page)).toBe(200)
    await expectExactlyOneWrite(page, { method: 'POST', path: '/api/v1/logout' }, () => page.getByRole('button', { name: 'Sign out' }).click(), () => expect(page).toHaveURL(/\/login/))
    expect(await accountStatus(page)).toBe(401)
    expect((await pageFetch(page, 'POST', '/api/v1/refresh-token')).status).toBe(401)
    await page.goBack()
    await expect(page).not.toHaveURL(/\/account\//)
  })

  test('I-OUT-02 A: RP-initiated logout with an ID-token hint ends the session with no question and returns to the relying party with its state', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    const { rp, idToken } = await signedInThroughRp(page, client, user)
    const query = new URLSearchParams({ id_token_hint: idToken, post_logout_redirect_uri: `${RP}/logged-out`, state: 'bye-123' })
    await page.goto(`${IDENTITY}/oauth/end_session?${query}`)
    await expect(page).toHaveURL(`${RP}/logged-out?state=bye-123`)
    // The SSO session is gone on the server: the next authorize asks for credentials.
    await rp.authorize()
    await expect(new LoginForm(page).heading).toBeVisible()
    expect(await accountStatus(page)).toBe(401)
  })

  test('I-OUT-03 A: without a hint the page asks first, names the app, and Sign out then lands on the relying party', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}&post_logout_redirect_uri=${encodeURIComponent(`${RP}/logged-out`)}&state=s1`)
    await expect(page.getByRole('heading', { name: 'Sign out?' })).toBeVisible()
    await expect(page.getByText(/qa-out|QA qa-out/)).toBeVisible()
    expect(await accountStatus(page)).toBe(200)
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(`${RP}/logged-out?state=s1`)
    expect(await isSignedIn(page)).toBe(false)
  })

  test('I-OUT-04 A: Stay signed in keeps the session and leaves for the home page', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}`)
    await page.getByRole('button', { name: 'Stay signed in' }).click()
    await expect(page.getByRole('heading', { name: 'Sign out?' })).toBeHidden()
    expect(await accountStatus(page)).toBe(200)
  })

  test('I-OUT-05 A: signed out already: the logout is idempotent and ends on the sign-in form without an error, on every alias', async ({ page, operator }) => {
    const client = await rpClient(operator, { label: 'qa-out' })
    for (const path of ['/oauth/end_session', '/oauth/end-session', '/end-session']) {
      await page.goto(`${IDENTITY}${path}?client_id=${client}`)
      await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
      await expect(page.getByRole('heading', { name: 'Sign-out could not be completed' })).toBeHidden()
      await expect(new LoginForm(page).heading).toBeVisible()
    }
  })

  test('I-OUT-16 A: the person who just signed out sees the signed-out page, with "Sign in again" and the client kept', async ({ page, readyUser, operator }) => {
    knownBug('UIX-251', 'the /logout landing needs a session, so the signed-out person it exists for is bounced to /login and the client_id is dropped')
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}`)
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page.getByRole('button', { name: 'Sign in again' })).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/logout`))
    await page.getByRole('button', { name: 'Sign in again' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?.*client_id=${client}`))
  })

  test('I-OUT-06 F: a double click on Sign out sends one end_session navigation', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}&post_logout_redirect_uri=${encodeURIComponent(`${RP}/logged-out`)}`)
    const sent: string[] = []
    page.on('request', (r) => {
      if (END_SESSION.test(new URL(r.url()).pathname)) sent.push(r.url())
    })
    await rapidClick(page.getByRole('button', { name: 'Sign out' }))
    await expect(page).toHaveURL(new RegExp(`^${RP}/logged-out`))
    expect(sent).toHaveLength(1)
  })

  test('I-OUT-07 G: the server failing the logout leaves the user with a page that explains it, not raw JSON', async ({ page, readyUser, operator }) => {
    knownBug('UIX-252', 'Sign out is a browser navigation to the API; when it answers 5xx the person is left on a raw JSON document')
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.route('**/api/v1/oauth/end_session*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}`)
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page.locator('body')).not.toContainText('"success":false')
  })

  test('I-OUT-08 H: a post-logout address the client did not register is never followed, with or without a hint', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    for (const target of ['https://evil.example/steal', `${RP}/not-registered`, '//evil.example/steal', 'javascript:alert(1)']) {
      // Each round is a new visitor: the credential routes allow 10 requests a minute per IP.
      await page.context().setExtraHTTPHeaders({ 'X-Forwarded-For': clientIp(randomInt(1, 0xffffff)) })
      const { idToken } = await signedInThroughRp(page, client, user)
      // With a hint the session ends (the hint is the proof) but the browser stays on the identity host.
      await page.goto(`${IDENTITY}/oauth/end_session?${new URLSearchParams({ id_token_hint: idToken, post_logout_redirect_uri: target, state: 'x' })}`)
      await expect.poll(() => new URL(page.url()).origin, { message: target }).toBe(IDENTITY)
      // Without a hint the page asks first; Sign out still does not go to the address.
      await signedInThroughRp(page, client, user)
      await page.goto(`${IDENTITY}/oauth/end_session?${new URLSearchParams({ client_id: client, post_logout_redirect_uri: target })}`)
      await page.getByRole('button', { name: 'Sign out' }).click()
      await expect.poll(() => new URL(page.url()).origin, { message: target }).toBe(IDENTITY)
      await page.context().clearCookies()
    }
  })

  test('I-OUT-09 H: a hint that is garbled, or another client\'s, ends nothing and redirects nowhere', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    const other = await rpClient(operator, { label: 'qa-other' })
    const { idToken } = await signedInThroughRp(page, client, user)
    const bad: Record<string, string>[] = [
      { id_token_hint: `${idToken}x`, post_logout_redirect_uri: `${RP}/logged-out` },
      { id_token_hint: 'not.a.jwt', post_logout_redirect_uri: `${RP}/logged-out` },
      // The hint was issued to one client; the request names another.
      { id_token_hint: idToken, client_id: other, post_logout_redirect_uri: `${RP}/logged-out` },
    ]
    for (const params of bad) {
      await page.goto(`${IDENTITY}/oauth/end_session?${new URLSearchParams(params)}`)
      await expect(page, JSON.stringify(params)).toHaveURL(new RegExp(`^${IDENTITY}/logout\\?`))
      expect(await accountStatus(page)).toBe(200)
    }
  })

  test('I-OUT-10 I: a logout aimed at another tenant\'s host does not end this tenant\'s session', async ({ page, readyUser, operator }) => {
    knownBug('MTN-023', 'end_session on another tenant\'s host accepts a hint issued for a different tenant, redirects to its logout URI and revokes that tenant\'s session')
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    const { idToken } = await signedInThroughRp(page, client, user)
    const tenant = await liveTenant(operator)
    await tenantUser(operator, tenant) // the other tenant is live and has people of its own
    const query = new URLSearchParams({ id_token_hint: idToken, post_logout_redirect_uri: `${RP}/logged-out` })
    // The browser's cookies are the system host's; another tenant's host is another cookie jar and refuses the hint.
    const res = await (await tenant.newApi()).get(`/api/v1/oauth/end_session?${query}`, { maxRedirects: 0 })
    expect(res.status()).toBe(302)
    expect(res.headers().location ?? '').not.toContain(`${RP}/logged-out`)
    expect(await isSignedIn(page)).toBe(true)
  })

  test('I-OUT-11 J: reload on the confirmation keeps asking; Back after signing out does not restore the session', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}`)
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Sign out?' })).toBeVisible()
    expect(await accountStatus(page)).toBe(200)
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/(logout|login)`))
    await page.goBack()
    expect(await accountStatus(page).catch(() => 401)).toBe(401)
  })

  test('I-OUT-12 K: the confirmation is keyboard-only; axe on it and on the refused landing', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-out' })
    await signedInThroughRp(page, client, user)
    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${client}`)
    await expect(page.getByRole('heading', { name: 'Sign out?' })).toBeVisible()
    await expectAccessible(page, '/oauth/end_session confirmation')
    await expectNoRawTranslationKeys(page, '/oauth/end_session confirmation')
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Sign out' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Stay signed in' })).toBeFocused()
    await page.keyboard.press('Shift+Tab')
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/(logout|login)`))
    expect(await isSignedIn(page)).toBe(false)
    // The refused landing is shown to a person who is still signed in.
    await page.goto('/login')
    await new LoginForm(page).signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    await page.goto(`${IDENTITY}/logout?error=invalid_request`)
    await expect(page.getByRole('heading', { name: 'Sign-out could not be completed' })).toBeVisible()
    await expectAccessible(page, '/logout refused')
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Continue' })).toBeFocused()
  })

  test('I-OUT-13 L: the refused landing shows no raw key or injected text, for any error value', async ({ page, readyUser }) => {
    const user = await readyUser()
    await page.goto('/login')
    await new LoginForm(page).signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    for (const error of ['invalid_request', 'access_denied', 'definitely_not_a_code', '<b>injected</b>', 'x'.repeat(300)]) {
      await page.goto(`${IDENTITY}/logout?error=${encodeURIComponent(error)}`)
      await expect(page.getByRole('heading', { name: 'Sign-out could not be completed' })).toBeVisible()
      await expectNoRawTranslationKeys(page, `/logout?error=${error.slice(0, 20)}`)
      await expect(page.getByText('injected')).toBeHidden()
    }
    await page.goto(`${IDENTITY}/logout`)
    await expectNoRawTranslationKeys(page, '/logout')
  })

  test('I-OUT-15 H: the app sign-out is a POST with the session and the CSRF header; the same POST without the header does not end it', async ({ page, readyUser }) => {
    const user = await readyUser()
    await page.goto('/login')
    await new LoginForm(page).signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    const bare = await page.evaluate(async () => (await fetch('/api/v1/logout', { method: 'POST', credentials: 'include' })).status)
    expect(bare, 'a bare POST is not a sign-out').toBeGreaterThanOrEqual(400)
    expect(await accountStatus(page)).toBe(200)
    expect((await pageFetch(page, 'POST', '/api/v1/logout')).status).toBeLessThan(300)
    expect(await accountStatus(page)).toBe(401)
  })
})
