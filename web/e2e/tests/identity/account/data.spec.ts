import type { Page } from '@playwright/test'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { signInToIdentity } from './account'

// Identity › Account › data and privacy, sidebar and backend-only account
// endpoints (docs/qa/README.md, I-ACC-120…145). /account/data, ConsentsCard,
// GET /account/export, GET /account/consents, POST /account/consent,
// POST /account/consents/withdraw, the sidebar and POST /logout.

const WITHDRAW = { method: 'POST', path: '/api/v1/account/consents/withdraw' } as const
const API = '/api/v1'

interface Consent {
  consent_type: string
  policy_version: string
  accepted: boolean
}

const ledger = async (page: Page): Promise<Consent[]> =>
  ((await pageFetch(page, 'GET', `${API}/account/consents`)).body as { data: Consent[] }).data

async function give(page: Page, type: string, version = 'v1'): Promise<number> {
  return (await pageFetch(page, 'POST', `${API}/account/consent`, { consent_type: type, policy_version: version })).status
}

/** The innermost block holding the consent's title and its Withdraw button. */
const consentRow = (page: Page, title: string) =>
  page.locator('div').filter({ has: page.getByText(title, { exact: true }) }).filter({ has: page.getByRole('button', { name: 'Withdraw' }) }).last()

test.describe('data and privacy', () => {
  // Seeding and a sign-in come first, and the suite shares one stack: more than the 30 s default.
  test.describe.configure({ timeout: 90_000 })

  test.beforeEach(async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-dat' }))
  })

  test('I-ACC-120 A: requesting an export gives the person their data to download', async ({ page }) => {
    knownBug('IDP-040', 'GET /account/export answers with the data inline, the page ignores it and says an email will follow: no download is ever offered')
    await page.goto('/account/data')
    const exported = await pageFetch(page, 'GET', `${API}/account/export`)
    expect(exported.status).toBe(200)
    await page.getByRole('button', { name: 'Request export' }).click()
    await expect(page.getByRole('link', { name: 'Download your export' })).toBeVisible()
  })

  test('I-ACC-121 A: the export holds this account\'s own data', async ({ page }) => {
    const res = await pageFetch(page, 'GET', `${API}/account/export`)
    expect(res.status).toBe(200)
    const data = (res.body as { data: { username: string; email: string; user_id: string; profile: { first_name: string }; records: { sessions: unknown[]; identities: unknown[] } } }).data
    expect(data.email).toMatch(/@e2e\.test$/)
    expect(data.username).toContain('qa-dat')
    expect(data.profile.first_name).toBe('qa-dat')
    expect(data.records.sessions.length).toBeGreaterThan(0)
    expect(data.records.identities.length).toBeGreaterThan(0)
  })

  test('I-ACC-122 A: the consent ledger shows what was given and when; Withdraw records the withdrawal', async ({ page }) => {
    expect(await give(page, 'terms_of_service', 'v7')).toBe(200)
    expect(await give(page, 'privacy_policy', 'v3')).toBe(200)
    await page.goto('/account/data')
    await expect(page.getByText(/^Given .* · version v7$/)).toBeVisible()
    await expect(page.getByText(/^Given .* · version v3$/)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Withdraw' })).toHaveCount(2)

    await consentRow(page, 'Privacy policy').getByRole('button', { name: 'Withdraw' }).click()
    await expect(toast(page, 'Consent withdrawn')).toBeVisible()
    await expect(page.getByText(/^Withdrawn .* · version v3$/)).toBeVisible()
    await expect(page.getByText(/^Given .* · version v7$/)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Withdraw' })).toHaveCount(1)
    const rows = await ledger(page)
    expect(rows.filter((c) => c.consent_type === 'privacy_policy').map((c) => c.accepted).sort()).toEqual([false, true])
    expect(rows.filter((c) => c.consent_type === 'terms_of_service')).toHaveLength(1)
  })

  test('I-ACC-123 A: with no consent given the page says so', async ({ page }) => {
    await page.goto('/account/data')
    await expect(page.getByText('You have not given any consents.')).toBeVisible()
    expect(await ledger(page)).toEqual([])
  })

  test('I-ACC-124 A: "Delete my account" on the data page leads to the deletion page and writes nothing', async ({ page }) => {
    await page.goto('/account/data')
    await expectNoWrite(page, { method: 'DELETE', path: `${API}/account` }, () => page.getByRole('link', { name: 'Delete my account' }).click(), () => expect(page).toHaveURL(`${IDENTITY}/account/delete`))
    await expect(page.getByRole('button', { name: 'Delete my account' })).toBeVisible()
  })

  test('I-ACC-125 A: /account redirects to the profile; each sidebar entry opens its page', async ({ page }) => {
    await page.goto('/account')
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    const entries: [string, string][] = [
      ['Security', '/account/security'],
      ['Sessions', '/account/sessions'],
      ['Trusted Devices', '/account/devices'],
      ['Two-Factor Auth', '/account/mfa'],
      ['Linked Accounts', '/account/identities'],
      ['Connected Apps', '/oauth/grants'],
      ['Preferences', '/account/settings'],
      ['Data & Privacy', '/account/data'],
      ['Profile', '/account/profile'],
    ]
    for (const [name, path] of entries) {
      await page.getByRole('link', { name, exact: true }).click()
      await expect(page, name).toHaveURL(`${IDENTITY}${path}`)
    }
  })

  test('I-ACC-126 A: sign out ends the session; Back and the API no longer get in', async ({ page }) => {
    await page.goto('/account/data')
    await expectExactlyOneWrite(page, { method: 'POST', path: `${API}/logout` }, () => page.getByRole('button', { name: 'Sign out' }).click(), () => expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`)))
    await page.goBack()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    expect((await pageFetch(page, 'GET', `${API}/account/`)).status).toBe(401)
  })

  test('I-ACC-127 B/C: POST /account/consent needs a consent type (one of three) and a policy version', async ({ page }) => {
    const post = (body: unknown) => pageFetch(page, 'POST', `${API}/account/consent`, body)
    expect((await post({ policy_version: 'v1' })).status).toBe(400)
    expect((await post({ consent_type: 'terms_of_service' })).status).toBe(400)
    expect((await post({})).status).toBe(400)
    expect((await post({ consent_type: 'newsletter', policy_version: 'v1' })).status).toBe(400)
    expect((await post({ consent_type: 'Terms_Of_Service', policy_version: 'v1' })).status).toBe(400)
    for (const type of ['terms_of_service', 'privacy_policy', 'data_processing']) expect((await post({ consent_type: type, policy_version: 'v1' })).status).toBe(200)
    const withdraw = (body: unknown) => pageFetch(page, 'POST', `${API}/account/consents/withdraw`, body)
    expect((await withdraw({})).status).toBe(400)
    expect((await withdraw({ consent_type: 'newsletter' })).status).toBe(400)
    expect((await ledger(page)).filter((c) => c.accepted)).toHaveLength(3)
  })

  test('I-ACC-128 D: policy_version 1 and 50 characters are saved, 51 and 0 are refused', async ({ page }) => {
    const post = async (version: string) => (await pageFetch(page, 'POST', `${API}/account/consent`, { consent_type: 'terms_of_service', policy_version: version })).status
    expect(await post('a')).toBe(200)
    expect(await post('v'.repeat(50))).toBe(200)
    expect(await post('v'.repeat(51))).toBe(400)
    expect(await post('')).toBe(400)
    expect((await ledger(page)).map((c) => c.policy_version)).toEqual(expect.arrayContaining(['a', 'v'.repeat(50)]))
  })

  test('I-ACC-139 D: a whitespace-only policy_version is refused', async ({ page }) => {
    knownBug('IDP-039', 'POST /account/consent stores a whitespace-only policy_version (same class as the whitespace-only preferences)')
    expect(await give(page, 'terms_of_service', '   ')).toBe(400)
  })

  test('I-ACC-129 D: policy_version is counted in characters, not bytes: 50 multi-byte characters fit', async ({ page }) => {
    knownBug('IDP-041', 'POST /account/consent measures policy_version in bytes (len) against a 50-character column: 26 accented letters are refused')
    const version = 'é'.repeat(50)
    expect((await pageFetch(page, 'POST', `${API}/account/consent`, { consent_type: 'privacy_policy', policy_version: version })).status).toBe(200)
    expect((await ledger(page))[0].policy_version).toBe(version)
  })

  test('I-ACC-130 E: recording the same consent twice is answered, not a 500', async ({ page }) => {
    knownBug('IDP-042', 'POST /account/consent answers 500 "Failed to record consent" when the same type and version is recorded again')
    expect(await give(page, 'data_processing', 'v1')).toBe(200)
    // Idempotent (200) or a conflict (409): never a server error.
    expect([200, 409]).toContain(await give(page, 'data_processing', 'v1'))
    expect((await ledger(page)).filter((c) => c.consent_type === 'data_processing').length).toBeGreaterThanOrEqual(1)
    await page.goto('/account/data')
    await expect(page.getByText('Data processing', { exact: true })).toHaveCount(1)
  })

  test('I-ACC-131 F: a double click on Withdraw sends one POST', async ({ page }) => {
    knownBug('UIX-245', 'a fast double click on "Withdraw" sends two POST /account/consents/withdraw: the button is only disabled after the re-render')
    await give(page, 'terms_of_service')
    await page.goto('/account/data')
    await expectExactlyOneWrite(page, WITHDRAW, () => rapidClick(page.getByRole('button', { name: 'Withdraw' })), () => expect(toast(page, 'Consent withdrawn')).toBeVisible())
    expect((await ledger(page)).filter((c) => !c.accepted)).toHaveLength(1)
  })

  test('I-ACC-132 G: a 500 on Withdraw and on Request export shows a message and claims nothing; a real 400 too', async ({ page }) => {
    await give(page, 'privacy_policy')
    await page.goto('/account/data')
    const fail = { status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Internal error' }) }
    await page.route('**/api/v1/account/consents/withdraw', (route) => route.fulfill(fail))
    await page.route('**/api/v1/account/export', (route) => route.fulfill(fail))
    await page.getByRole('button', { name: 'Withdraw' }).click()
    await expect(toast(page, /Could not withdraw consent|Internal error/)).toBeVisible()
    await expect(toast(page, 'Consent withdrawn')).toHaveCount(0)
    await expect(page.getByText(/^Given /)).toBeVisible()
    await page.getByRole('button', { name: 'Request export' }).click()
    await expect(toast(page, /Could not request data export|Internal error/)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Request export' })).toBeEnabled()
    await expect(page.getByText(/being prepared|Download your export/)).toHaveCount(0)

    // A real 4xx: the body is altered on its way, the server refuses it.
    await page.unroute('**/api/v1/account/consents/withdraw')
    await page.route('**/api/v1/account/consents/withdraw', (route) => route.continue({ postData: JSON.stringify({ consent_type: 'newsletter' }) }))
    await page.getByRole('button', { name: 'Withdraw' }).click()
    await expect(toast(page, /Invalid consent_type|Could not withdraw consent/)).toBeVisible()
    await expect(page.getByText(/^Given /)).toBeVisible()
    expect((await ledger(page)).filter((c) => !c.accepted)).toEqual([])
    await expectNoRawTranslationKeys(page, 'data page after errors')
  })

  test('I-ACC-133 G: a failing sign-out (500) still leaves the account area for the sign-in page', async ({ page }) => {
    await page.goto('/account/data')
    await page.route('**/api/v1/logout', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Internal error' }) }))
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    await expectNoRawTranslationKeys(page, 'sign-in after a failed sign-out')
  })

  test('I-ACC-134 H: signed out, /account/data sends to sign-in and the account endpoints answer 401', async ({ browser }) => {
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const page = await context.newPage()
    await page.goto('/account/data')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    for (const path of ['/account/export', '/account/consents', '/account/']) {
      expect((await context.request.get(`${IDENTITY_API}${API}${path}`)).status(), path).toBe(401)
    }
    for (const [path, data] of [['/account/consent', { consent_type: 'terms_of_service', policy_version: 'v1' }], ['/account/consents/withdraw', { consent_type: 'terms_of_service' }]] as const) {
      expect([401, 403], path).toContain((await context.request.post(`${IDENTITY_API}${API}${path}`, { data })).status())
    }
    await context.close()
  })

  test('I-ACC-135 I: another user\'s ledger and export are separate: withdrawing there does not touch this one', async ({ page, browser, readyUser }) => {
    await give(page, 'terms_of_service', 'mine')
    const other = await readyUser({ label: 'qa-dat2' })
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const otherPage = await context.newPage()
    await signInToIdentity(otherPage, other)
    expect(await ledger(otherPage)).toEqual([])
    await give(otherPage, 'terms_of_service', 'theirs')
    expect((await pageFetch(otherPage, 'POST', `${API}/account/consents/withdraw`, { consent_type: 'terms_of_service' })).status).toBe(200)
    expect((await ledger(page)).map((c) => `${c.policy_version}:${c.accepted}`)).toEqual(['mine:true'])
    const theirs = (await pageFetch(otherPage, 'GET', `${API}/account/export`)).body as { data: { username: string; records: { consents: unknown } } }
    expect(theirs.data.username).toBe(other.username)
    expect(JSON.stringify(theirs)).not.toContain('mine')
    await context.close()
  })

  test('I-ACC-136 J: a reload keeps the consent state; Back after a withdrawal writes nothing', async ({ page }) => {
    await give(page, 'terms_of_service')
    await page.goto('/account/data')
    await page.getByRole('button', { name: 'Withdraw' }).click()
    await expect(toast(page, 'Consent withdrawn')).toBeVisible()
    await expectNoWrite(page, WITHDRAW, () => page.reload(), () => expect(page.getByText(/^Withdrawn /)).toBeVisible())
    await expect(page.getByRole('button', { name: 'Withdraw' })).toHaveCount(0)
    await page.goto('/account/settings')
    await expectNoWrite(page, WITHDRAW, () => page.goBack(), () => expect(page).toHaveURL(`${IDENTITY}/account/data`))
    await expect(page.getByText(/^Withdrawn /)).toBeVisible()
  })

  test('I-ACC-137 K: withdraw and export from the keyboard; axe on every state of the page', async ({ page }) => {
    await give(page, 'terms_of_service')
    await page.goto('/account/data')
    await expect(page.getByRole('button', { name: 'Withdraw' })).toBeVisible()
    await expectAccessible(page, 'data and privacy')
    await page.getByRole('button', { name: 'Withdraw' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Consent withdrawn')).toBeVisible()
    // The withdrawn row's unnamed button is I-ACC-140 (UIX-257): left out here.
    await expectAccessible(page, 'data and privacy after a withdrawal', { exclude: ['div.shrink-0 > button'] })
    await page.getByRole('button', { name: 'Request export' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByText(/export is being prepared|Download your export/)).toBeVisible()
    await expectAccessible(page, 'data and privacy after an export request', { exclude: ['div.shrink-0 > button'] })
    const del = page.getByRole('link', { name: 'Delete my account' })
    await del.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(`${IDENTITY}/account/delete`)
  })

  test('I-ACC-138 L: no raw translation key on the page, its states, the toasts or the sidebar', async ({ page }) => {
    await page.goto('/account/data')
    await expect(page.getByText('You have not given any consents.')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'data and privacy (no consents)')
    for (const type of ['terms_of_service', 'privacy_policy', 'data_processing']) await give(page, type, '2026-01')
    await page.reload()
    await expect(page.getByRole('button', { name: 'Withdraw' })).toHaveCount(3)
    await expectNoRawTranslationKeys(page, 'data and privacy (three consents)')
    await page.getByRole('button', { name: 'Withdraw' }).first().click()
    await expect(toast(page, 'Consent withdrawn')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'data and privacy toast')
    await page.getByRole('button', { name: 'Request export' }).click()
    await expect(page.getByText(/export is being prepared|Download your export/)).toBeVisible()
    await expectNoRawTranslationKeys(page, 'data and privacy after an export request')
  })

  test('I-ACC-140 K: a withdrawn consent row has no button without a name', async ({ page }) => {
    knownBug('UIX-257', 'a withdrawn consent row renders an icon-only button with no accessible name (axe button-name, critical)')
    await give(page, 'terms_of_service')
    await page.goto('/account/data')
    await page.getByRole('button', { name: 'Withdraw' }).click()
    await expect(page.getByText(/^Withdrawn /)).toBeVisible()
    await expectAccessible(page, 'data and privacy with a withdrawn consent')
  })
})
