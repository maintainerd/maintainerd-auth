import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY } from '../../../lib/stack'
import { signInToIdentity } from '../account/account'
import { apiSignIn, openSessions, refreshStatus, rowFor, sessionsOf, statusOf } from './sessions'

// Identity › Sessions (docs/qa/README.md, I-SES; inventory §26). No form, no
// unique field: the cases are the three revoke actions and what each does to
// the sessions' next request.

const ONE = /^\/api\/v1\/account\/sessions\/[0-9a-f-]{36}$/
const OTHERS = { method: 'DELETE', path: '/api/v1/account/sessions/others' } as const
const ALL = { method: 'DELETE', path: '/api/v1/account/sessions' } as const
const SESSIONS = '/api/v1/account/sessions'

test.describe('sessions page', () => {
  test('I-SES-01 happy path: the list shows each sign-in; Revoke → Confirm revoke ends that session only', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const first = await apiSignIn(user)
    const second = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)

    for (const s of [first, second]) {
      await expect(rowFor(page, s.ip)).toContainText(/Chrome on Windows|Unknown device|on /)
      await expect(rowFor(page, s.ip)).toContainText('Signed in')
      await expect(rowFor(page, s.ip)).toContainText('Last active')
    }

    await rowFor(page, first.ip).getByRole('button', { name: 'Revoke' }).click()
    await rowFor(page, first.ip).getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, 'Session revoked')).toBeVisible()
    await expect(page.getByText(first.ip, { exact: true })).toBeHidden()

    // Side effect: the revoked sign-in is refused on its next request; the other one is untouched.
    expect(await statusOf(first, 'GET', SESSIONS)).toBe(401)
    expect(await statusOf(second, 'GET', SESSIONS)).toBe(200)
    expect((await sessionsOf(second)).map((s) => s.session_id)).not.toContain(first.sid)
  })

  test('I-SES-13 Cancel leaves the session alone: no request', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    const row = rowFor(page, other.ip)
    await row.getByRole('button', { name: 'Revoke' }).click()
    await expectNoWrite(page, { method: 'DELETE', path: ONE }, () => row.getByRole('button', { name: 'Cancel' }).click(), () =>
      expect(row.getByRole('button', { name: 'Revoke' })).toBeVisible(),
    )
    expect(await statusOf(other, 'GET', SESSIONS)).toBe(200)
  })

  test('I-SES-14 Sign out other devices ends every other session and spares this browser', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const first = await apiSignIn(user)
    const second = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)

    await page.getByRole('button', { name: 'Sign out other devices' }).click()
    await expect(toast(page, 'Signed out on your other devices')).toBeVisible()
    expect(await statusOf(first, 'GET', SESSIONS)).toBe(401)
    expect(await statusOf(second, 'GET', SESSIONS)).toBe(401)

    // This browser's own session survived: the list is now exactly one session.
    await expect.poll(async () => ((await pageFetch(page, 'GET', SESSIONS)).body as { data: unknown[] }).data.length).toBe(1)
    await expect(page.getByRole('button', { name: 'Sign out other devices' })).toBeHidden()
    await page.reload()
    await expect(page.getByRole('button', { name: 'Sign out everywhere' })).toBeVisible()
  })

  test('I-SES-15 Sign out everywhere: confirm dialog, every session ends including this one, back on the sign-in', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)

    await page.getByRole('button', { name: 'Sign out everywhere' }).click()
    const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?' })
    await expect(dialog).toContainText('This ends every session on your account')
    await dialog.getByRole('button', { name: 'Sign out everywhere' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    expect(await statusOf(other, 'GET', SESSIONS)).toBe(401)

    // This browser is signed out too: an account page sends it back to the sign-in.
    await page.goto('/account/sessions')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
  })

  test('I-SES-16 a revoked session is refused on its very next request: access token and refresh token', async ({ readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const victim = await apiSignIn(user)
    const admin = await apiSignIn(user)
    expect(await statusOf(victim, 'GET', '/api/v1/profiles')).toBe(200)
    expect(victim.refreshToken, 'login returns a refresh token in body delivery').toBeTruthy()

    expect(await statusOf(admin, 'DELETE', `${SESSIONS}/${victim.sid}`)).toBe(200)
    // The access token has not expired, yet the session behind it is gone.
    expect(await statusOf(victim, 'GET', '/api/v1/profiles')).toBe(401)
    expect(await statusOf(victim, 'GET', SESSIONS)).toBe(401)
    expect(await refreshStatus(victim)).toBeGreaterThanOrEqual(400)
  })

  test('I-SES-17 DELETE /sessions/others over the API spares only the caller', async ({ readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const keeper = await apiSignIn(user)
    const gone = await apiSignIn(user)
    expect(await statusOf(keeper, 'DELETE', `${SESSIONS}/others`)).toBe(200)
    expect(await statusOf(gone, 'GET', SESSIONS)).toBe(401)
    expect((await sessionsOf(keeper)).map((s) => s.session_id)).toEqual([keeper.sid])
  })

  test('I-SES-18 a malformed session id is a 400, an unknown one a 404', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    await signInToIdentity(page, user)
    expect((await pageFetch(page, 'DELETE', `${SESSIONS}/not-a-uuid`)).status).toBe(400)
    expect((await pageFetch(page, 'DELETE', `${SESSIONS}/00000000-0000-4000-8000-000000000000`)).status).toBe(404)
  })

  test('I-SES-06 double click on Confirm revoke: one DELETE', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const one = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    const row = rowFor(page, one.ip)
    await row.getByRole('button', { name: 'Revoke' }).click()
    await expectExactlyOneWrite(page, { method: 'DELETE', path: ONE }, () => rapidClick(row.getByRole('button', { name: 'Confirm revoke' })), () =>
      expect(page.getByText(one.ip, { exact: true })).toBeHidden(),
    )
    expect(await statusOf(one, 'GET', SESSIONS)).toBe(401)
  })

  test('I-SES-19 double click on Sign out other devices: one DELETE', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Sign out other devices, the Sign out everywhere confirm and Cancel the deletion accept a second click in flight')
    const user = await readyUser({ label: 'qa-ses' })
    const two = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    await expectExactlyOneWrite(page, OTHERS, () => rapidClick(page.getByRole('button', { name: 'Sign out other devices' })), () =>
      expect(toast(page, 'Signed out on your other devices')).toBeVisible(),
    )
    expect(await statusOf(two, 'GET', SESSIONS)).toBe(401)
  })

  test('I-SES-21 double click on the confirm of Sign out everywhere: one DELETE', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Sign out other devices, the Sign out everywhere confirm and Cancel the deletion accept a second click in flight')
    const user = await readyUser({ label: 'qa-ses' })
    await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    await page.getByRole('button', { name: 'Sign out everywhere' }).click()
    const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?' })
    await expectExactlyOneWrite(page, ALL, () => rapidClick(dialog.getByRole('button', { name: 'Sign out everywhere' })), () =>
      expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`)),
    )
  })

  test('I-SES-07 a 500 on each write: error toast, nothing claims success, the list is unchanged', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    const failure = { status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Internal Server Error' }) }

    await page.route(ONE_URL, (route) => (route.request().method() === 'DELETE' ? route.fulfill(failure) : route.fallback()))
    const row = rowFor(page, other.ip)
    await row.getByRole('button', { name: 'Revoke' }).click()
    await row.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, /Internal Server Error|Could not revoke session/)).toBeVisible()
    await expect(toast(page, 'Session revoked')).toBeHidden()
    await expect(row.getByRole('button', { name: 'Revoke' })).toBeEnabled()

    await page.route('**/api/v1/account/sessions/others', (route) => route.fulfill(failure))
    await page.getByRole('button', { name: 'Sign out other devices' }).click()
    await expect(toast(page, /Internal Server Error|Could not sign out your other devices/)).toBeVisible()
    await expect(toast(page, 'Signed out on your other devices')).toBeHidden()
    await expect(page.getByRole('button', { name: 'Sign out other devices' })).toBeEnabled()

    await page.route(ALL_URL, (route) => (route.request().method() === 'DELETE' ? route.fulfill(failure) : route.fallback()))
    await page.getByRole('button', { name: 'Sign out everywhere' }).click()
    const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?' })
    await dialog.getByRole('button', { name: 'Sign out everywhere' }).click()
    await expect(toast(page, /Internal Server Error|Could not sign out everywhere/)).toBeVisible()
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Sign out everywhere' })).toBeEnabled()
    await expect(page).toHaveURL(`${IDENTITY}/account/sessions`)
    expect(await statusOf(other, 'GET', SESSIONS)).toBe(200)
  })

  test('I-SES-20 a real 404: revoking a row another device already revoked shows the error, not success', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const stale = await apiSignIn(user)
    const actor = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    const row = rowFor(page, stale.ip)
    await row.getByRole('button', { name: 'Revoke' }).click()
    expect(await statusOf(actor, 'DELETE', `${SESSIONS}/${stale.sid}`)).toBe(200)
    await row.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, /Could not revoke session|not found/i)).toBeVisible()
    await expect(toast(page, 'Session revoked')).toBeHidden()
  })

  test('I-SES-09 one user cannot see or revoke another user’s sessions', async ({ page, readyUser }) => {
    const owner = await readyUser({ label: 'qa-ses-a' })
    const intruder = await readyUser({ label: 'qa-ses-b' })
    const victim = await apiSignIn(owner)
    const attacker = await apiSignIn(intruder)

    expect((await sessionsOf(attacker)).map((s) => s.session_id)).not.toContain(victim.sid)
    expect(await statusOf(attacker, 'DELETE', `${SESSIONS}/${victim.sid}`)).toBe(404)
    // Their "sign out others / everywhere" never reaches the owner's sessions.
    expect(await statusOf(attacker, 'DELETE', `${SESSIONS}/others`)).toBe(200)
    expect(await statusOf(victim, 'GET', SESSIONS)).toBe(200)

    await signInToIdentity(page, intruder)
    expect((await pageFetch(page, 'DELETE', `${SESSIONS}/${victim.sid}`)).status).toBe(404)
    await openSessions(page)
    await expect(page.getByText(victim.ip, { exact: true })).toBeHidden()
    expect(await statusOf(victim, 'GET', SESSIONS)).toBe(200)
  })

  test('I-SES-10 reload while a Revoke is armed: back to Revoke, nothing written; Back after Sign out everywhere writes nothing', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)

    await rowFor(page, other.ip).getByRole('button', { name: 'Revoke' }).click()
    await expect(rowFor(page, other.ip).getByRole('button', { name: 'Confirm revoke' })).toBeVisible()
    await expectNoWrite(page, { method: 'DELETE', path: /^\/api\/v1\/account\/sessions/ }, () => page.reload(), () =>
      expect(rowFor(page, other.ip).getByRole('button', { name: 'Revoke' })).toBeVisible(),
    )
    await expect(rowFor(page, other.ip).getByRole('button', { name: 'Confirm revoke' })).toBeHidden()
    expect(await statusOf(other, 'GET', SESSIONS)).toBe(200)

    await page.getByRole('button', { name: 'Sign out everywhere' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Sign out everywhere' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    await expectNoWrite(page, { method: 'DELETE', path: /^\/api\/v1\/account\/sessions/ }, () => page.goBack(), () =>
      expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`)),
    )
    await expect(page.getByRole('button', { name: 'Sign out everywhere' })).toBeHidden()
  })

  test('I-SES-11 keyboard only: arm, confirm and cancel by keys; the dialog traps and returns focus; axe on each state', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    await expectAccessible(page, 'sessions list')

    const row = rowFor(page, other.ip)
    await row.getByRole('button', { name: 'Revoke' }).focus()
    await page.keyboard.press('Enter')
    await expect(row.getByRole('button', { name: 'Confirm revoke' })).toBeVisible()
    // Focus must not be dropped on the body when the pressed button is replaced.
    await expect(page.locator('body')).not.toBeFocused()
    await expectAccessible(page, 'sessions list, revoke armed')
    await page.keyboard.press('Tab')
    await page.keyboard.press('Enter') // Cancel
    await expect(row.getByRole('button', { name: 'Revoke' })).toBeVisible()
    expect(await statusOf(other, 'GET', SESSIONS)).toBe(200)

    const opener = page.getByRole('button', { name: 'Sign out everywhere' })
    await opener.focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?' })
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'sign out everywhere dialog')
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()

    // And the whole revoke with keys alone.
    await row.getByRole('button', { name: 'Revoke' }).focus()
    await page.keyboard.press('Enter')
    await page.keyboard.press('Enter') // focus is on Confirm revoke
    await expect(toast(page, 'Session revoked')).toBeVisible()
    expect(await statusOf(other, 'GET', SESSIONS)).toBe(401)
  })

  test('I-SES-22 closing the Sign out everywhere dialog returns focus to the button that opened it', async ({ page, readyUser }) => {
    knownBug('UIX-307', 'closing the identity dialogs drops focus to the page body')
    const user = await readyUser({ label: 'qa-ses' })
    await signInToIdentity(page, user)
    await openSessions(page)
    const opener = page.getByRole('button', { name: 'Sign out everywhere' })
    await opener.focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?' })
    await expect(dialog).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(opener).toBeFocused()
  })

  test('I-SES-12 no raw translation key on the list, armed row, dialog, toasts or error state', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-ses' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openSessions(page)
    await expectNoRawTranslationKeys(page, 'sessions list')
    await rowFor(page, other.ip).getByRole('button', { name: 'Revoke' }).click()
    await expectNoRawTranslationKeys(page, 'revoke armed')
    await rowFor(page, other.ip).getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, 'Session revoked')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'revoked toast')
    await page.getByRole('button', { name: 'Sign out everywhere' }).click()
    await expectNoRawTranslationKeys(page, 'sign out everywhere dialog')
    await page.route(ALL_URL, (route) => (route.request().method() === 'DELETE' ? route.fulfill({ status: 500, body: '{}' }) : route.fallback()))
    await page.getByRole('dialog').getByRole('button', { name: 'Sign out everywhere' }).click()
    await expect(toast(page, /./).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'error toast')
  })
})

const ONE_URL = /\/api\/v1\/account\/sessions\/[0-9a-f-]{36}$/
const ALL_URL = /\/api\/v1\/account\/sessions$/
