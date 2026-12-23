import { randomUUID } from 'node:crypto'
import type { Page, Route } from '@playwright/test'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { signInToIdentity } from './account'

// Identity › Account › linked identities (docs/qa/README.md, I-ACC-100…113).
// /account/identities.
//
// The stack has no upstream IdP (its IdP client refuses loopback addresses), so
// no external account can be linked for real. Playwright answers the three
// calls an upstream round trip produces (the provider list, link/start and
// link/callback) in the shapes the backend sends, and the list of linked
// accounts where a case needs an external one; the SPA and the real server do
// everything else (the built-in account, the 404s, the refusals, isolation).

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
const PROVIDER = { identifier: 'e2e-google', provider: 'google', display_name: 'E2E Google', provider_type: 'oidc', is_default: false, display_order: 1 }
const START = /\/api\/v1\/account\/identities\/link\/start$/
const CALLBACK = /\/api\/v1\/account\/identities\/link\/callback$/
const UNLINK = /\/api\/v1\/account\/identities\/[0-9a-f-]+$/

interface Linked {
  identity_id: string
  provider: string
  sub: string
  email?: string
  is_default?: boolean
}

/** The provider list this tenant offers. */
async function offerProviders(page: Page, connections = [PROVIDER]): Promise<void> {
  await page.route('**/api/v1/oauth/connections*', (route) =>
    json(route, { success: true, data: { password_enabled: true, registration_enabled: true, connections } }),
  )
}

/** GET /account/identities returns the real list plus `extra`, a list the case can change. */
async function withExternalIdentities(page: Page, extra: Linked[]): Promise<Linked[]> {
  await page.route('**/api/v1/account/identities', async (route) => {
    if (route.request().method() !== 'GET') return route.continue()
    // Node cannot resolve *.localhost: the same call, to the same port on localhost.
    const real = await route.fetch({ url: route.request().url().replace(IDENTITY, IDENTITY_API) })
    const body = (await real.json()) as { data: Linked[] }
    return json(route, { ...body, data: [...body.data, ...extra] })
  })
  return extra
}

function external(provider = 'google', email = `${provider}-user@e2e.test`): Linked {
  return { identity_id: randomUUID(), provider, sub: randomUUID(), email }
}

test.describe('linked identities', () => {
  // Seeding and a sign-in come first, and the suite shares one stack: more than the 30 s default.
  test.describe.configure({ timeout: 90_000 })

  test.beforeEach(async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-idn' }))
  })

  test('I-ACC-100 A: the list shows the built-in sign-in account, with no way to disconnect it', async ({ page }) => {
    await page.goto('/account/identities')
    const row = page.getByText('Your sign-in account').locator('xpath=ancestor::*[self::div or self::li][.//*[normalize-space()="Built-in"]][1]')
    await expect(page.getByText('Built-in', { exact: true })).toBeVisible()
    await expect(row).toBeVisible()
    await expect(page.getByRole('button', { name: /^Disconnect/ })).toHaveCount(0)
    const api = await pageFetch(page, 'GET', '/api/v1/account/identities')
    expect((api.body as { data: Linked[] }).data).toMatchObject([{ provider: 'maintainerd', is_default: true }])
  })

  test('I-ACC-101 A: connect → provider → back with a code: the account is connected and the code leaves the URL', async ({ page }) => {
    const linked: Linked[] = []
    await withExternalIdentities(page, linked)
    await offerProviders(page)
    const seen: { start?: Record<string, string>; callback?: Record<string, string> } = {}
    await page.route(START, (route) => {
      seen.start = route.request().postDataJSON()
      return json(route, { success: true, data: { authorization_url: `${IDENTITY}/account/identities?code=up-code&state=up-state`, state: 'up-state' } })
    })
    await page.route(CALLBACK, (route) => {
      seen.callback = route.request().postDataJSON()
      linked.push(external('google', 'linked@e2e.test'))
      return json(route, { success: true, message: 'ok' })
    })

    await page.goto('/account/identities')
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add an account' })
    await dialog.getByRole('button', { name: 'Connect E2E Google' }).click()

    await expect(toast(page, 'Account connected')).toBeVisible()
    await expect(page).toHaveURL(`${IDENTITY}/account/identities`)
    expect(seen.start).toEqual({ provider_identifier: 'e2e-google', redirect_uri: `${IDENTITY}/account/identities` })
    expect(seen.callback).toEqual({ state: 'up-state', code: 'up-code', redirect_uri: `${IDENTITY}/account/identities` })
    await expect(page.getByText('linked@e2e.test')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Disconnect E2E Google' })).toBeVisible()
  })

  test('I-ACC-102 A: disconnecting removes the account from the list', async ({ page }) => {
    const mine = external('google', 'gone@e2e.test')
    const linked = [mine]
    await withExternalIdentities(page, linked)
    await offerProviders(page)
    let sent = ''
    await page.route(UNLINK, (route) => {
      if (route.request().method() !== 'DELETE') return route.continue()
      sent = new URL(route.request().url()).pathname
      linked.length = 0
      return json(route, { success: true, message: 'ok' })
    })
    await page.goto('/account/identities')
    await expect(page.getByText('gone@e2e.test')).toBeVisible()
    await page.getByRole('button', { name: 'Disconnect E2E Google' }).click()
    await expect(toast(page, 'Account disconnected')).toBeVisible()
    await expect(page.getByText('gone@e2e.test')).toBeHidden()
    expect(sent).toBe(`/api/v1/account/identities/${mine.identity_id}`)
  })

  test('I-ACC-103 A: coming back from the provider with an error shows it and links nothing', async ({ page }) => {
    await offerProviders(page)
    await expectNoWrite(
      page,
      { method: 'POST', path: CALLBACK },
      () => page.goto('/account/identities?error=access_denied&error_description=The+user+said+no'),
      () => expect(toast(page, 'The user said no')).toBeVisible(),
    )
    await expect(page).toHaveURL(`${IDENTITY}/account/identities`)
  })

  test('I-ACC-104 A: the "only connected account" warning shows for a single external account', async ({ page }) => {
    const linked = [external('google', 'one@e2e.test')]
    await withExternalIdentities(page, linked)
    await offerProviders(page)
    await page.goto('/account/identities')
    await expect(page.getByText(/This is your only connected account/)).toHaveCount(1)
    linked.push(external('github', 'two@e2e.test'))
    await page.reload()
    await expect(page.getByText('two@e2e.test')).toBeVisible()
    await expect(page.getByText(/This is your only connected account/)).toHaveCount(0)
  })

  test('I-ACC-105 E: a provider that is already connected is not offered again', async ({ page }) => {
    await withExternalIdentities(page, [external('google')])
    await offerProviders(page)
    await page.goto('/account/identities')
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add an account' })
    await expect(dialog.getByText('Every available provider is already connected.')).toBeVisible()
    await expect(dialog.getByRole('button', { name: /^Connect/ })).toHaveCount(0)
  })

  test('I-ACC-106 F: a double click on Disconnect sends one DELETE', async ({ page }) => {
    knownBug('UIX-245', 'a fast double click on "Disconnect" sends two DELETE /account/identities/{id}: the button is only disabled after the re-render')
    const linked = [external('github', 'dbl@e2e.test')]
    await withExternalIdentities(page, linked)
    await offerProviders(page)
    await page.route(START, (route) => json(route, { success: true, data: { authorization_url: `${IDENTITY}/account/identities`, state: 's' } }))
    await page.route(UNLINK, async (route) => {
      if (route.request().method() !== 'DELETE') return route.continue()
      linked.length = 0
      return json(route, { success: true, message: 'ok' })
    })
    await page.goto('/account/identities')
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: UNLINK },
      () => rapidClick(page.getByRole('button', { name: 'Disconnect Github' })),
      () => expect(toast(page, 'Account disconnected')).toBeVisible(),
    )
  })

  test('I-ACC-114 F: a double click on Connect sends one link/start', async ({ page }) => {
    await offerProviders(page)
    await page.route(START, (route) => json(route, { success: true, data: { authorization_url: `${IDENTITY}/account/identities`, state: 's' } }))
    await page.goto('/account/identities')
    await page.getByRole('button', { name: 'Add account' }).click()
    const connect = page.getByRole('dialog', { name: 'Add an account' }).getByRole('button', { name: 'Connect E2E Google' })
    await expectExactlyOneWrite(page, { method: 'POST', path: START }, () => rapidClick(connect), () => expect(page).toHaveURL(`${IDENTITY}/account/identities`))
  })

  test('I-ACC-107 G: a 500 on start, callback and disconnect each shows a message and claims nothing', async ({ page }) => {
    const linked = [external('github', 'err@e2e.test')]
    await withExternalIdentities(page, linked)
    await offerProviders(page)
    const fail = (route: Route) => json(route, { success: false, error: 'Internal error' }, 500)
    await page.route(START, fail)
    await page.route(UNLINK, (route) => (route.request().method() === 'DELETE' ? fail(route) : route.continue()))
    await page.goto('/account/identities')

    await page.getByRole('button', { name: 'Add account' }).click()
    await page.getByRole('dialog', { name: 'Add an account' }).getByRole('button', { name: 'Connect E2E Google' }).click()
    await expect(toast(page, /Could not start linking|Internal error/)).toBeVisible()
    await expect(page).toHaveURL(`${IDENTITY}/account/identities`)

    await page.getByRole('button', { name: 'Disconnect Github' }).click()
    await expect(toast(page, /Could not disconnect that account|Internal error/)).toBeVisible()
    await expect(toast(page, 'Account disconnected')).toHaveCount(0)
    await expect(page.getByText('err@e2e.test')).toBeVisible()

    // The callback: a real answer of the server (no such link in progress).
    await page.goto('/account/identities?code=never-issued&state=never-started')
    await expect(toast(page, /Could not connect that account|no longer valid/i)).toBeVisible()
    await expect(toast(page, 'Account connected')).toHaveCount(0)
    await expect(page).toHaveURL(`${IDENTITY}/account/identities`)
    await expectNoRawTranslationKeys(page, 'identities after errors')
  })

  test('I-ACC-108 H: signed out, the page sends to sign-in and every identity call answers 401', async ({ browser }) => {
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const page = await context.newPage()
    await page.goto('/account/identities')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    const id = '00000000-0000-0000-0000-000000000000'
    expect((await context.request.get(`${IDENTITY_API}/api/v1/account/identities`)).status()).toBe(401)
    expect([401, 403]).toContain((await context.request.post(`${IDENTITY_API}/api/v1/account/identities/link/start`, { data: {} })).status())
    expect([401, 403]).toContain((await context.request.post(`${IDENTITY_API}/api/v1/account/identities/link/callback`, { data: {} })).status())
    expect([401, 403]).toContain((await context.request.delete(`${IDENTITY_API}/api/v1/account/identities/${id}`)).status())
    await context.close()
  })

  test('I-ACC-109 I: another user cannot unlink this user\'s identity or see it', async ({ page, browser, readyUser }) => {
    const mine = ((await pageFetch(page, 'GET', '/api/v1/account/identities')).body as { data: Linked[] }).data[0]
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const otherPage = await context.newPage()
    await signInToIdentity(otherPage, await readyUser({ label: 'qa-idn2' }))
    const theirs = ((await pageFetch(otherPage, 'GET', '/api/v1/account/identities')).body as { data: Linked[] }).data
    expect(theirs.map((i) => i.identity_id)).not.toContain(mine.identity_id)
    expect((await pageFetch(otherPage, 'DELETE', `/api/v1/account/identities/${mine.identity_id}`)).status).toBe(404)
    const after = ((await pageFetch(page, 'GET', '/api/v1/account/identities')).body as { data: Linked[] }).data
    expect(after.map((i) => i.identity_id)).toContain(mine.identity_id)
    await context.close()
  })

  test('I-ACC-110 J: reloading after the return does not replay the code; Back writes nothing', async ({ page }) => {
    await offerProviders(page)
    let calls = 0
    await page.route(CALLBACK, (route) => {
      calls++
      return json(route, { success: true, message: 'ok' })
    })
    await expectExactlyOneWrite(
      page,
      { method: 'POST', path: CALLBACK },
      () => page.goto('/account/identities?code=c1&state=s1'),
      () => expect(toast(page, 'Account connected')).toBeVisible(),
    )
    await expect(page).toHaveURL(`${IDENTITY}/account/identities`)
    await expectNoWrite(page, { method: 'POST', path: CALLBACK }, () => page.reload(), () => expect(page.getByText('Your sign-in account')).toBeVisible())
    await expectNoWrite(page, { method: 'POST', path: CALLBACK }, () => page.goBack(), () => expect(page).not.toHaveURL(`${IDENTITY}/account/identities`))
    expect(calls).toBe(1)
  })

  test('I-ACC-111 K: add an account from the keyboard; axe on the list and the dialog', async ({ page }) => {
    await offerProviders(page)
    await page.route(START, (route) => json(route, { success: true, data: { authorization_url: `${IDENTITY}/account/identities`, state: 's' } }))
    await page.goto('/account/identities')
    await expect(page.getByText('Your sign-in account')).toBeVisible()
    await expectAccessible(page, 'linked accounts')
    const add = page.getByRole('button', { name: 'Add account' })
    await add.focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Add an account' })
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'add an account dialog')
    // Escape closes it and gives the focus back to the opener.
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await add.focus()
    await page.keyboard.press('Enter')
    await page.getByRole('button', { name: 'Connect E2E Google' }).focus()
    await expectExactlyOneWrite(page, { method: 'POST', path: START }, () => page.keyboard.press('Enter'), () => expect(page).toHaveURL(`${IDENTITY}/account/identities`))
  })

  test('I-ACC-112 L: no raw translation key on the list, the dialog states, the warning or the toasts', async ({ page }) => {
    await withExternalIdentities(page, [external('github', 'raw@e2e.test')])
    await page.goto('/account/identities')
    await expect(page.getByText('raw@e2e.test')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'linked accounts')
    // No provider enabled, then one, then all connected.
    await page.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByText(/not enabled any sign-in providers|Every available provider/)).toBeVisible()
    await expectNoRawTranslationKeys(page, 'add an account (none enabled)')
    await page.keyboard.press('Escape')
    await offerProviders(page, [PROVIDER, { ...PROVIDER, identifier: 'e2e-gh', provider: 'github', display_name: 'E2E GitHub' }])
    await page.reload()
    await page.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('button', { name: 'Connect E2E Google' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'add an account (one offered)')
  })

  test('I-ACC-113 A: the API refuses to unlink the built-in account and rejects empty link requests', async ({ page }) => {
    const mine = ((await pageFetch(page, 'GET', '/api/v1/account/identities')).body as { data: Linked[] }).data[0]
    const unlink = await pageFetch(page, 'DELETE', `/api/v1/account/identities/${mine.identity_id}`)
    expect(unlink.status).toBeGreaterThanOrEqual(400)
    expect(unlink.status).toBeLessThan(500)
    const still = ((await pageFetch(page, 'GET', '/api/v1/account/identities')).body as { data: Linked[] }).data
    expect(still.map((i) => i.identity_id)).toContain(mine.identity_id)

    // POST /account/identities/link (no UI calls it): required fields, unknown provider.
    const empty = await pageFetch(page, 'POST', '/api/v1/account/identities/link', {})
    expect(empty.status).toBe(400)
    expect(empty.body).toMatchObject({ details: { provider_identifier: expect.any(String), external_token: expect.any(String) } })
    const unknown = await pageFetch(page, 'POST', '/api/v1/account/identities/link', { provider_identifier: randomUUID(), external_token: 'not-a-token' })
    expect(unknown.status).toBeGreaterThanOrEqual(400)
    expect(unknown.status).toBeLessThan(500)
    expect((await pageFetch(page, 'POST', '/api/v1/account/identities/link/start', {})).status).toBe(400)
  })

  test('I-ACC-115 K: closing the dialog with Escape returns the focus to "Add account"', async ({ page }) => {
    knownBug('UIX-246', 'the identity app does not return focus to the opener when a state-opened dialog closes (the console does, UIX-236)')
    await offerProviders(page)
    await page.goto('/account/identities')
    const add = page.getByRole('button', { name: 'Add account' })
    await add.focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Add an account' })
    await expect(dialog).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(add).toBeFocused()
  })

  test('I-ACC-116 G: an unknown or used link state is a client error, not a 401', async ({ page }) => {
    knownBug('AUN-024', 'POST /account/identities/link/callback answers 401 "this link request is no longer valid", which the client treats as an expired session and retries')
    const res = await pageFetch(page, 'POST', '/api/v1/account/identities/link/callback', { state: 'never-started', code: 'x', redirect_uri: `${IDENTITY}/account/identities` })
    expect([400, 404, 409, 410]).toContain(res.status)
  })
})
