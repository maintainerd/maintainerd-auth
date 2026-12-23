import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { signInToIdentity } from './account'

// Identity › Account › preferences (docs/qa/README.md, I-ACC-80…93).
// /account/settings, GET and POST /user-settings.

const SAVE = { method: 'POST', path: '/api/v1/user-settings' } as const
const MANILA = '(UTC+08:00) Philippine Standard Time (Manila)'
const PARIS = '(UTC+01:00) Central European Time (Paris)'

interface Settings {
  timezone?: string
  preferred_language?: string
  locale?: string
}

async function mySettings(page: import('@playwright/test').Page): Promise<{ status: number; settings: Settings }> {
  const res = await pageFetch(page, 'GET', '/api/v1/user-settings')
  return { status: res.status, settings: ((res.body as { data?: Settings }).data ?? {}) as Settings }
}

async function openSettings(page: import('@playwright/test').Page): Promise<void> {
  await page.goto('/account/settings')
  await expect(page.getByRole('combobox', { name: 'Timezone' })).toBeVisible()
}

async function pickTimezone(page: import('@playwright/test').Page, label: string): Promise<void> {
  await page.getByRole('combobox', { name: 'Timezone' }).click()
  await page.getByRole('option', { name: label, exact: true }).click()
  await expect(page.getByRole('combobox', { name: 'Timezone' })).toHaveText(label)
}

test.describe('preferences', () => {
  // Seeding and a sign-in come first, and the suite shares one stack: more than the 30 s default.
  test.describe.configure({ timeout: 90_000 })

  test.beforeEach(async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-set' }))
  })

  test('I-ACC-80 A: a timezone is saved, confirmed, stored and shown again after a reload', async ({ page }) => {
    await openSettings(page)
    await expect(page.getByRole('button', { name: 'Save preferences' })).toBeDisabled()
    await pickTimezone(page, MANILA)
    await page.getByRole('button', { name: 'Save preferences' }).click()
    await expect(toast(page, 'Preferences saved')).toBeVisible()
    expect((await mySettings(page)).settings.timezone).toBe('Asia/Manila')
    await page.reload()
    await expect(page.getByRole('combobox', { name: 'Timezone' })).toHaveText(MANILA)
    await expect(page.getByRole('button', { name: 'Save preferences' })).toBeDisabled()
  })

  test('I-ACC-81 A: the language is saved and shown again after a reload', async ({ page }) => {
    knownBug('UIX-314', 'the preferences form sends `language` and reads `language`; the API only knows preferred_language, so the language is never saved')
    await openSettings(page)
    await page.getByRole('combobox', { name: 'Language' }).click()
    await page.getByRole('option', { name: 'English' }).click()
    await page.getByRole('button', { name: 'Save preferences' }).click()
    await expect(toast(page, 'Preferences saved')).toBeVisible()
    expect((await mySettings(page)).settings.preferred_language).toBe('en-US')
    await page.reload()
    await expect(page.getByRole('combobox', { name: 'Language' })).toHaveText('English')
  })

  test('I-ACC-82 A: Cancel puts the saved values back; Save and Cancel are off while nothing changed', async ({ page }) => {
    await openSettings(page)
    await pickTimezone(page, PARIS)
    await page.getByRole('button', { name: 'Save preferences' }).click()
    await expect(toast(page, 'Preferences saved')).toBeVisible()
    await pickTimezone(page, MANILA)
    await expect(page.getByRole('button', { name: 'Cancel' })).toBeEnabled()
    await expectNoWrite(page, SAVE, () => page.getByRole('button', { name: 'Cancel' }).click(), () => expect(page.getByRole('combobox', { name: 'Timezone' })).toHaveText(PARIS))
    await expect(page.getByRole('button', { name: 'Cancel' })).toBeDisabled()
    expect((await mySettings(page)).settings.timezone).toBe('Europe/Paris')
  })

  test('I-ACC-83 A: the API upserts, returns what was saved, and DELETE clears it', async ({ page }) => {
    expect((await mySettings(page)).status).toBe(404)
    const created = await pageFetch(page, 'POST', '/api/v1/user-settings', { timezone: 'Europe/Paris', preferred_language: 'en-US' })
    expect(created.status).toBe(200)
    expect((await mySettings(page)).settings).toMatchObject({ timezone: 'Europe/Paris', preferred_language: 'en-US' })
    // A second POST changes only what it names.
    expect((await pageFetch(page, 'POST', '/api/v1/user-settings', { timezone: 'Asia/Manila' })).status).toBe(200)
    expect((await mySettings(page)).settings).toMatchObject({ timezone: 'Asia/Manila', preferred_language: 'en-US' })
    expect((await pageFetch(page, 'DELETE', '/api/v1/user-settings')).status).toBe(200)
    expect((await mySettings(page)).status).toBe(404)
  })

  test('I-ACC-84 B: every field is optional; an empty form cannot be submitted', async ({ page }) => {
    await openSettings(page)
    await expect(page.getByRole('button', { name: 'Save preferences' })).toBeDisabled()
    await expect(page.getByRole('alert')).toHaveCount(0)
  })

  test('I-ACC-85 C/D: server limits, in runes: timezone 0–50, language and locale 2–10, blanks refused', async ({ page }) => {
    const post = async (body: unknown) => (await pageFetch(page, 'POST', '/api/v1/user-settings', body)).status
    expect(await post({ timezone: 'a'.repeat(50) })).toBe(200)
    expect(await post({ timezone: 'a'.repeat(51) })).toBe(400)
    // 50 multi-byte characters are 50 runes: accepted; 51 are refused.
    expect(await post({ timezone: 'ж'.repeat(50) })).toBe(200)
    expect(await post({ timezone: 'ж'.repeat(51) })).toBe(400)
    expect(await post({ preferred_language: 'e' })).toBe(400)
    expect(await post({ preferred_language: 'en' })).toBe(200)
    expect(await post({ preferred_language: 'e'.repeat(10) })).toBe(200)
    expect(await post({ preferred_language: 'e'.repeat(11) })).toBe(400)
    expect(await post({ locale: 'é' })).toBe(400)
    expect(await post({ locale: 'éé' })).toBe(200)
    expect(await post({ locale: 'é'.repeat(11) })).toBe(400)
    expect(await post({ timezone: '' })).toBe(400)
    expect((await mySettings(page)).settings.timezone).toBe('ж'.repeat(50))
  })

  test('I-ACC-86 C: a whitespace-only value is refused by the server', async ({ page }) => {
    knownBug('IDP-045', 'POST /user-settings stores a whitespace-only timezone, language or locale: NilOrNotEmpty does not trim')
    const res = await pageFetch(page, 'POST', '/api/v1/user-settings', { timezone: '   ' })
    expect(res.status).toBe(400)
    expect((await mySettings(page)).status).toBe(404)
  })

  test('I-ACC-87 F: a double click on Save sends one POST', async ({ page }) => {
    knownBug('UIX-306', 'a fast double click on "Save preferences" sends two POST /user-settings: the button is only disabled after the re-render')
    await openSettings(page)
    await pickTimezone(page, MANILA)
    await expectExactlyOneWrite(page, SAVE, () => rapidClick(page.getByRole('button', { name: 'Save preferences' })), () => expect(toast(page, 'Preferences saved')).toBeVisible())
    expect((await mySettings(page)).settings.timezone).toBe('Asia/Manila')
  })

  test('I-ACC-88 G: a 500 shows the message and keeps the choice; a real 400 from the server is shown too', async ({ page }) => {
    await openSettings(page)
    await pickTimezone(page, MANILA)
    await page.route('**/api/v1/user-settings', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Internal error' }) }))
    await page.getByRole('button', { name: 'Save preferences' }).click()
    await expect(toast(page, /Could not save preferences|Internal error/)).toBeVisible()
    await expect(toast(page, 'Preferences saved')).toHaveCount(0)
    await expect(page.getByRole('combobox', { name: 'Timezone' })).toHaveText(MANILA)
    await expect(page.getByRole('button', { name: 'Save preferences' })).toBeEnabled()
    await page.unroute('**/api/v1/user-settings')

    // A real 4xx: the request is altered on its way, the server answers.
    await page.route('**/api/v1/user-settings', (route) =>
      route.request().method() === 'POST' ? route.continue({ postData: JSON.stringify({ timezone: 'x'.repeat(51) }) }) : route.continue(),
    )
    await page.getByRole('button', { name: 'Save preferences' }).click()
    await expect(toast(page, /at most 50 characters|Could not save preferences/)).toBeVisible()
    await expect(toast(page, 'Preferences saved')).toHaveCount(0)
    await expect(page.getByRole('combobox', { name: 'Timezone' })).toHaveText(MANILA)
    await expectNoRawTranslationKeys(page, 'preferences after errors')
  })

  test('I-ACC-89 H: signed out, the page sends to sign-in and /user-settings answers 401', async ({ browser }) => {
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const page = await context.newPage()
    await page.goto('/account/settings')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    expect((await context.request.get(`${IDENTITY_API}/api/v1/user-settings`)).status()).toBe(401)
    expect([401, 403]).toContain((await context.request.post(`${IDENTITY_API}/api/v1/user-settings`, { data: { timezone: 'Asia/Manila' } })).status())
    await context.close()
  })

  test('I-ACC-90 I: preferences are per user: another user sees none and cannot change or delete them', async ({ page, browser, readyUser }) => {
    await pageFetch(page, 'POST', '/api/v1/user-settings', { timezone: 'Europe/Paris' })
    const other = await readyUser({ label: 'qa-set2' })
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const otherPage = await context.newPage()
    await signInToIdentity(otherPage, other)
    expect((await mySettings(otherPage)).status).toBe(404)
    await pageFetch(otherPage, 'POST', '/api/v1/user-settings', { timezone: 'Asia/Manila' })
    await pageFetch(otherPage, 'DELETE', '/api/v1/user-settings')
    expect((await mySettings(page)).settings.timezone).toBe('Europe/Paris')
    await context.close()
  })

  test('I-ACC-91 J: a dirty form is not lost silently by a reload', async ({ page }) => {
    knownBug('UIX-315', 'the identity app has no unsaved-changes guard: reloading a dirty preferences form discards it without a prompt')
    await openSettings(page)
    await pickTimezone(page, MANILA)
    let prompted = false
    page.on('dialog', (dialog) => {
      prompted = true
      void dialog.dismiss()
    })
    await expectNoWrite(page, SAVE, () => page.reload({ waitUntil: 'commit' }).catch(() => undefined), () => expect(page.getByRole('combobox', { name: 'Timezone' })).toBeVisible())
    expect(prompted, 'the browser asked before leaving').toBe(true)
    expect((await mySettings(page)).status).toBe(404)
  })

  test('I-ACC-92 K: choose and save from the keyboard; axe on the form and after saving', async ({ page }) => {
    await openSettings(page)
    await expectAccessible(page, 'preferences')
    const timezone = page.getByRole('combobox', { name: 'Timezone' })
    await timezone.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: MANILA, exact: true })).toBeVisible()
    await page.getByRole('option', { name: MANILA, exact: true }).focus()
    await page.keyboard.press('Enter')
    await expect(timezone).toHaveText(MANILA)
    const save = page.getByRole('button', { name: 'Save preferences' })
    await save.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Preferences saved')).toBeVisible()
    expect((await mySettings(page)).settings.timezone).toBe('Asia/Manila')
    await expect(timezone).toBeVisible()
    await expectAccessible(page, 'preferences after saving')
  })

  test('I-ACC-93 L: no raw translation key on the form, the toast or the error state', async ({ page }) => {
    await openSettings(page)
    await expectNoRawTranslationKeys(page, 'preferences')
    await pickTimezone(page, MANILA)
    await page.getByRole('button', { name: 'Save preferences' }).click()
    await expect(toast(page, 'Preferences saved')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'preferences toast')
  })

  test('I-ACC-94 K: the open timezone list passes axe', async ({ page }) => {
    knownBug('UIX-317', 'an open select list leaves .auth-account-shell aria-hidden with focusable content and its scroll area is not keyboard reachable')
    await openSettings(page)
    await page.getByRole('combobox', { name: 'Timezone' }).click()
    await expect(page.getByRole('option', { name: MANILA, exact: true })).toBeVisible()
    await expectAccessible(page, 'preferences with the timezone list open')
  })
})
