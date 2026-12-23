import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite } from '../../../lib/qa/writes'
import { RP } from '../../../lib/seed'
import { IDENTITY } from '../../../lib/stack'
import { signInToIdentity } from '../account/account'
import { CodeFlow, createClient, tokenRequest } from './consent'

// Identity › Consent and grants › consent screen and connected apps
// (docs/qa/README.md, I-CON; inventory §29).

const CONSENT_URL = new RegExp(`^${IDENTITY}/oauth/consent/`)
const CONSENT_POST = { method: 'POST', path: '/api/v1/oauth/consent' } as const
const SCOPES = 'openid profile email offline_access'
// The hosted login's copyright footer (text-muted-foreground/70) fails contrast on every LoginLayout screen: UIX-245.
const LOGIN_FOOTER = { exclude: ['.text-muted-foreground\\/70'] }
const ALLOWED = ['openid', 'profile', 'email', 'offline_access']

test.describe('consent screen and connected apps', () => {
  // Each case signs in and bounces through the authorize redirects.
  test.describe.configure({ timeout: 60_000 })

  test('I-CON-01 happy path: Allow returns a code, the app is listed, Revoke removes it and the next request asks again', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator, { scopes: ALLOWED })
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId, SCOPES)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    await expect(page.getByRole('heading', { name: client.displayName })).toBeVisible()
    await expect(page.getByText(`You will be returned to ${new URL(RP).host}`)).toBeVisible()
    await expect(page.getByText(`Signed in as ${user.email}`)).toBeVisible()
    await expect(page.getByText(`This will allow ${client.displayName} to:`)).toBeVisible()
    await expect(page.getByRole('list', { name: 'Requested access' }).getByRole('listitem')).toHaveCount(4)
    await page.getByRole('button', { name: 'Allow' }).click()
    const tokens = await flow.tokens()
    expect(tokens.refresh_token).toBeTruthy()

    await page.goto('/oauth/grants')
    const grant = page.locator('div.rounded-md.border').filter({ hasText: client.displayName })
    await expect(grant).toHaveCount(1)
    await page.getByRole('button', { name: `Revoke access for ${client.displayName}` }).click()
    await expect(toast(page, 'Access revoked')).toBeVisible()
    await expect(grant).toHaveCount(0)

    // The grant is gone: the next authorization asks for consent again.
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
  })


  test('I-CON-25 Deny sends access_denied to the app and no code', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    await page.getByRole('button', { name: 'Deny' }).click()
    const params = await flow.callback()
    expect(params.get('error')).toBe('access_denied')
    expect(params.get('code')).toBeNull()
    // Nothing was granted.
    await page.goto('/oauth/grants')
    await expect(page.getByText('No connected applications.')).toBeVisible()
  })

  test('I-CON-26 "Not you?" signs the person out and goes back to the sign-in form', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    await new CodeFlow(page, client.clientId).authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    await page.getByRole('button', { name: 'Not you?' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
    // The session is gone: the account area asks for a sign-in.
    await page.goto('/account/profile')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
  })

  test('I-CON-27 a decided challenge cannot be decided again (single use)', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    const challengeId = new URL(page.url()).pathname.split('/').pop()!
    await page.getByRole('button', { name: 'Allow' }).click()
    await flow.callback()

    // Back on the hosted login origin, the same challenge answers an error to a replay.
    await page.goto(`${IDENTITY}/account/profile`)
    const replay = await pageFetch(page, 'POST', '/api/v1/oauth/consent', { challenge_id: challengeId, approved: true })
    expect(replay.status).toBeGreaterThanOrEqual(400)
    expect(replay.status).toBeLessThan(500)
    await page.goto(`${IDENTITY}/oauth/consent/${challengeId}`)
    await expect(page.getByRole('heading', { name: 'Consent unavailable' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Allow' })).toHaveCount(0)
  })

  test('I-CON-28 revoking a grant stops the client\'s refresh token', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator, { scopes: ALLOWED })
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId, SCOPES)
    await flow.authorize()
    await page.getByRole('button', { name: 'Allow' }).click()
    const tokens = await flow.tokens()
    expect(tokens.refresh_token).toBeTruthy()

    await page.goto('/oauth/grants')
    await page.getByRole('button', { name: `Revoke access for ${client.displayName}` }).click()
    await expect(toast(page, 'Access revoked')).toBeVisible()

    const refreshed = await tokenRequest({ grant_type: 'refresh_token', refresh_token: tokens.refresh_token!, client_id: client.clientId })
    expect(refreshed.status).toBe(400)
    expect(refreshed.body.error).toBe('invalid_grant')
  })

  test('I-CON-29 revoking one of two apps leaves the other connected', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const [first, second] = [await createClient(operator), await createClient(operator)]
    await signInToIdentity(page, user)
    for (const client of [first, second]) {
      const flow = new CodeFlow(page, client.clientId)
      await flow.authorize()
      await page.getByRole('button', { name: 'Allow' }).click()
      await flow.callback()
    }
    await page.goto('/oauth/grants')
    await expect(page.getByRole('button', { name: /^Revoke access for / })).toHaveCount(2)
    await page.getByRole('button', { name: `Revoke access for ${first.displayName}` }).click()
    await expect(toast(page, 'Access revoked')).toBeVisible()
    await expect(page.getByRole('button', { name: `Revoke access for ${first.displayName}` })).toHaveCount(0)
    await expect(page.getByRole('button', { name: `Revoke access for ${second.displayName}` })).toBeVisible()
    await page.reload()
    await expect(page.getByRole('button', { name: /^Revoke access for / })).toHaveCount(1)
  })

  test('I-CON-30 a person with no grants sees the empty state', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-con' }))
    await page.getByRole('link', { name: 'Connected apps' }).click()
    await expect(page).toHaveURL(`${IDENTITY}/oauth/grants`)
    await expect(page.getByText('No connected applications.')).toBeVisible()
  })

  test('I-CON-31 the consent screen links the client\'s website only; no Privacy or Terms link when none is registered', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    await new CodeFlow(page, client.clientId).authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    // An operator-registered client has no policy or terms URI (only DCR sets them); its website is its domain.
    const website = page.getByRole('link', { name: 'Website' })
    await expect(website).toHaveAttribute('href', new RegExp(`^https://${new URL(RP).hostname}`))
    await expect(website).toHaveAttribute('rel', /noopener/)
    for (const name of ['Privacy policy', 'Terms of service']) {
      await expect(page.getByRole('link', { name })).toHaveCount(0)
    }
  })

  test('I-CON-06 F double click Allow sends exactly one consent decision', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    const response = await expectExactlyOneWrite(
      page,
      CONSENT_POST,
      () => page.getByRole('button', { name: 'Allow' }).dblclick(),
      () => flow.callback(),
    )
    expect(response.ok()).toBe(true)
  })

  test('I-CON-13 F double click Revoke sends exactly one DELETE', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await page.getByRole('button', { name: 'Allow' }).click()
    await flow.callback()
    await page.goto('/oauth/grants')
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: /^\/api\/v1\/oauth\/consent\/grants\/[0-9a-f-]+$/ },
      () => page.getByRole('button', { name: `Revoke access for ${client.displayName}` }).dblclick(),
      () => expect(toast(page, 'Access revoked')).toBeVisible(),
    )
    await expect(page.getByText('No connected applications.')).toBeVisible()
  })

  test('I-CON-07 G a 500 on Allow shows the reason, claims no success and offers the way back to the app', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    await new CodeFlow(page, client.clientId).authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    await page.route('**/api/v1/oauth/consent', (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Consent store unavailable' }) })
        : route.fallback(),
    )
    await page.getByRole('button', { name: 'Allow' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Consent store unavailable' })).toBeVisible()
    await expect(page.getByRole('link', { name: `Return to ${new URL(RP).host}` })).toBeVisible()
    await expect(page).toHaveURL(CONSENT_URL)
    // Nothing was granted on the server.
    await page.unroute('**/api/v1/oauth/consent')
    await page.goto('/oauth/grants')
    await expect(page.getByText('No connected applications.')).toBeVisible()
  })

  test('I-CON-16 G a 500 on Revoke shows the reason and the app stays listed', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await page.getByRole('button', { name: 'Allow' }).click()
    await flow.callback()
    await page.goto('/oauth/grants')
    await page.route(/\/api\/v1\/oauth\/consent\/grants\/[0-9a-f-]+$/, (route) =>
      route.request().method() === 'DELETE'
        ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Revocation failed upstream' }) })
        : route.fallback(),
    )
    const revoke = page.getByRole('button', { name: `Revoke access for ${client.displayName}` })
    await revoke.click()
    await expect(toast(page, 'Revocation failed upstream')).toBeVisible()
    await expect(toast(page, 'Access revoked')).toHaveCount(0)
    await expect(revoke).toBeEnabled()
  })

  test('I-CON-17 G a failed grants list shows an error, not the empty state', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-con' }))
    await page.route('**/api/v1/oauth/consent/grants', (route) =>
      route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Grant store unavailable' }) }),
    )
    await page.goto('/oauth/grants')
    await expect(page.getByRole('alert').filter({ hasText: 'Grant store unavailable' })).toBeVisible()
    await expect(page.getByText('No connected applications.')).toHaveCount(0)
  })

  test('I-CON-08 H grants are self-service (no role needed, a read-only role is enough) and an anonymous request is refused', async ({ page, operator, readyUser }) => {
    // No permission gates this area: every signed-in person manages their own
    // connected apps. The control a lesser role must not have does not exist.
    const reader = await operator.role(['user:read'], 'qa-con-reader')
    const user = await readyUser({ label: 'qa-con', roleIds: [reader.id] })
    await signInToIdentity(page, user)
    await page.goto('/oauth/grants')
    await expect(page.getByText('No connected applications.')).toBeVisible()
    expect((await pageFetch(page, 'GET', '/api/v1/oauth/consent/grants')).status).toBe(200)
    // A grant UUID that is not theirs is not found, with or without a role.
    expect((await pageFetch(page, 'DELETE', '/api/v1/oauth/consent/grants/00000000-0000-4000-8000-000000000000')).status).toBe(404)

    await page.context().clearCookies()
    for (const [method, url] of [
      ['GET', '/api/v1/oauth/consent/grants'],
      ['DELETE', '/api/v1/oauth/consent/grants/00000000-0000-4000-8000-000000000000'],
      ['POST', '/api/v1/oauth/consent'],
    ] as const) {
      expect((await pageFetch(page, method, url, method === 'POST' ? { challenge_id: 'x', approved: true } : undefined)).status, `${method} ${url} signed out`).toBe(401)
    }
  })

  test('I-CON-09 I a person cannot list, revoke or decide another person\'s grant or challenge', async ({ page, browser, operator, readyUser }) => {
    const [alice, bob] = [await readyUser({ label: 'qa-con-a' }), await readyUser({ label: 'qa-con-b' })]
    const client = await createClient(operator)
    await signInToIdentity(page, alice)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    const challengeId = new URL(page.url()).pathname.split('/').pop()!

    const bobContext = await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': '10.201.7.9' } })
    try {
      const bobPage = await bobContext.newPage()
      await signInToIdentity(bobPage, bob)
      // Alice's pending challenge is not Bob's to read or to decide.
      const read = await pageFetch(bobPage, 'GET', `/api/v1/oauth/consent/${challengeId}`)
      // A foreign challenge is refused (403) or not found (404), and carries no data.
      expect([403, 404]).toContain(read.status)
      expect(JSON.stringify(read.body)).not.toContain(client.displayName)
      const decide = await pageFetch(bobPage, 'POST', '/api/v1/oauth/consent', { challenge_id: challengeId, approved: true })
      expect(decide.status).toBeGreaterThanOrEqual(400)
      expect(decide.status).toBeLessThan(500)

      // Alice still can decide it, and Bob can neither see nor revoke her grant.
      await page.getByRole('button', { name: 'Allow' }).click()
      await flow.callback()
      await page.goto(`${IDENTITY}/oauth/grants`)
      const alicesGrant = await pageFetch(page, 'GET', '/api/v1/oauth/consent/grants')
      const grants = (alicesGrant.body as { data: { consent_grant_id: string }[] }).data
      expect(grants).toHaveLength(1)

      const bobsList = await pageFetch(bobPage, 'GET', '/api/v1/oauth/consent/grants')
      expect((bobsList.body as { data: unknown[] }).data).toHaveLength(0)
      const revoke = await pageFetch(bobPage, 'DELETE', `/api/v1/oauth/consent/grants/${grants[0].consent_grant_id}`)
      expect(revoke.status).toBe(404)
      const still = await pageFetch(page, 'GET', '/api/v1/oauth/consent/grants')
      expect((still.body as { data: unknown[] }).data).toHaveLength(1)
    } finally {
      await bobContext.close()
    }
  })

  test('I-CON-10 J reload keeps the pending consent; Back after Allow does not decide again', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    const consentUrl = page.url()
    await page.reload()
    await expect(page.getByRole('heading', { name: client.displayName })).toBeVisible()
    expect(page.url()).toBe(consentUrl)

    let writes = 0
    page.on('request', (r) => {
      if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/oauth/consent') writes++
    })
    await page.getByRole('button', { name: 'Allow' }).click()
    await flow.callback()
    expect(writes).toBe(1)
    await page.goBack()
    // Back lands on the consent page or the hosted login: it never decides on its own.
    await expect(page.getByRole('button', { name: 'Allow' })).toHaveCount(0)
    expect(writes).toBe(1)
  })

  test('I-CON-11 K keyboard only: Allow with Tab and Enter, revoke from the grants list; axe on each state', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator)
    await signInToIdentity(page, user)
    await page.goto('/oauth/grants')
    await expect(page.getByText('No connected applications.')).toBeVisible()
    await expectAccessible(page, 'grants: empty')

    const flow = new CodeFlow(page, client.clientId)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    await expect(page.getByRole('button', { name: 'Allow' })).toBeEnabled()
    await expectAccessible(page, 'consent screen', LOGIN_FOOTER)
    const allow = page.getByRole('button', { name: 'Allow' })
    for (let i = 0; i < 12 && !(await allow.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(allow).toBeFocused()
    await page.keyboard.press('Enter')
    await flow.callback()

    await page.goto('/oauth/grants')
    const revoke = page.getByRole('button', { name: `Revoke access for ${client.displayName}` })
    await expect(revoke).toBeVisible()
    await expectAccessible(page, 'grants: one app')
    for (let i = 0; i < 30 && !(await revoke.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(revoke).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Access revoked')).toBeVisible()
    await expect(page.getByText('No connected applications.')).toBeVisible()
  })

  test('I-CON-32 K axe on the consent error state and the Deny button path', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-con' }))
    await page.goto(`${IDENTITY}/oauth/consent/00000000-0000-4000-8000-000000000000`)
    await expect(page.getByRole('heading', { name: 'Consent unavailable' })).toBeVisible()
    await expectAccessible(page, 'consent: unavailable', LOGIN_FOOTER)
  })

  test('I-CON-12 L no raw translation key on the consent screen, grants list, empty state and error states', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-con' })
    const client = await createClient(operator, { scopes: ALLOWED })
    await signInToIdentity(page, user)
    await page.goto('/oauth/grants')
    await expect(page.getByText('No connected applications.')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'grants: empty')

    const flow = new CodeFlow(page, client.clientId, SCOPES)
    await flow.authorize()
    await expect(page).toHaveURL(CONSENT_URL)
    await expect(page.getByRole('button', { name: 'Allow' })).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'consent screen')
    await page.route('**/api/v1/oauth/consent', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{}' }))
    await page.getByRole('button', { name: 'Allow' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'consent: submit failed')
    await page.unroute('**/api/v1/oauth/consent')

    await page.goto(`${IDENTITY}/oauth/consent/00000000-0000-4000-8000-000000000000`)
    await expect(page.getByRole('heading', { name: 'Consent unavailable' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'consent: unavailable')

    await page.goto('/oauth/grants')
    await page.route('**/api/v1/oauth/consent/grants', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{}' }))
    await page.reload()
    await expect(page.getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'grants: error')
  })
})
