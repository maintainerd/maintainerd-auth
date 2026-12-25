import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { api, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { readSeed } from '../../../lib/seed'
import { signInToIdentity } from '../account/account'
import { apiSignIn, statusOf } from '../sessions/sessions'
import { DELETE, deleted, deleteForm, openDelete, scheduled } from './delete'

// Identity › Account deletion (docs/qa/README.md, I-DEL; inventory §31). The
// password field is optional (a password-less account proves itself with a
// recent sign-in), so case B is about what an empty field does. The grace
// period is the tenant's (default 14 days) and the harness leaves tenant
// settings alone: the immediate-erasure variant and a stale-session
// re-authentication are not run here (see the lane report).

const ACCOUNT = '/api/v1/account'


/** True when the credentials no longer sign in. */
async function signInRefused(username: string, password: string): Promise<boolean> {
  const ctx = await api(IDENTITY_API)
  try {
    const res = await ctx.post(`/api/v1/login?client_id=${readSeed().identityClientId}`, { data: { username, password } })
    return !res.ok()
  } finally {
    await ctx.dispose()
  }
}

test.describe('delete account', () => {
  test('I-DEL-01 happy path: entry on Data & privacy, arm, confirm; disabled, signed out everywhere, cannot sign in', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await page.goto('/account/data')
    await page.getByRole('link', { name: 'Delete my account' }).click()
    await expect(page).toHaveURL(`${IDENTITY}/account/delete`)
    const form = deleteForm(page)
    await expect(page.getByText(/erased after \d+ days?/)).toBeVisible()

    await form.password.fill(user.password)
    await form.arm.click()
    await expect(form.armed).toBeVisible()
    await expect(form.armed).toContainText(/erased after \d+ days?/)
    await expect(form.confirm).toBeVisible()
    await form.confirm.click()

    await deleted(page)

    // Side effects: disabled now, every session gone, no way back in.
    expect((await operator.getUser(user.id)).status).toBe('inactive')
    expect(await statusOf(other, 'GET', '/api/v1/profiles')).toBe(401)
    expect(await signInRefused(user.username, user.password)).toBe(true)
    await page.goto('/account/profile')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
  })

  test('I-DEL-18 after the request the scheduled-for-deletion confirmation stays on screen', async ({ page, readyUser }) => {
    test.slow()
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    await form.password.fill(user.password)
    await form.arm.click()
    await form.confirm.click()
    await scheduled(page)
    // Stays there: nothing may navigate away from the confirmation.
    await page.reload()
    await scheduled(page)
    expect(new URL(page.url()).searchParams.get('on')).toMatch(/^\d{4}-\d\d-\d\dT/)
    await expect(page.getByText(/It will be erased on/)).toBeVisible()
  })

  test('I-DEL-21 the confirmation is reached even when its code loads slowly', async ({ page, readyUser }) => {
    test.slow()
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    await page.route('**/assets/DeletionScheduledPage-*.js', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 2_000))
      await route.continue()
    })
    const form = deleteForm(page)
    await form.password.fill(user.password)
    await form.arm.click()
    await form.confirm.click()
    await scheduled(page)
    await expect(page.getByText(/It will be erased on/)).toBeVisible()
  })

  test('I-DEL-19 the confirmation page by its address: scheduled, erased and undated variants, accessible, no raw key', async ({ page }) => {
    const on = '2027-01-06T10:00:00Z'
    for (const [query, title, text] of [
      [`?on=${on}`, 'Your account is scheduled for deletion', /It will be erased on/],
      ['', 'Your account is scheduled for deletion', /It will be erased\./],
      [`?on=${on}&erased=1`, 'Your account was deleted', /have been erased/],
    ] as const) {
      await page.goto(`/account/deletion/scheduled${query}`)
      await expect(page.getByText(title)).toBeVisible()
      await expect(page.getByText(text)).toBeVisible()
      await expectNoRawTranslationKeys(page, `scheduled ${query}`)
      await expectAccessible(page, `scheduled ${query}`)
    }
  })

  test('I-DEL-02 an empty password on an account that has one is refused: field error, nothing deleted', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    // No client-side rule: the first click arms, the second sends, and the server decides.
    await form.arm.click()
    await expectNoWrite(page, DELETE, async () => undefined, () => expect(form.confirm).toBeVisible())
    await form.confirm.click()
    await expect(page.getByText('Current password is incorrect.')).toBeVisible()
    await expect(form.password).toHaveAttribute('aria-invalid', 'true')
    await expect(page).toHaveURL(`${IDENTITY}/account/delete`)
    expect((await operator.getUser(user.id)).status).toBe('active')
    expect(await signInRefused(user.username, user.password)).toBe(false)
  })

  test('I-DEL-13 a wrong password: error on the field, form kept, disarmed, account untouched', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    await form.password.fill('Not-The-Password-1!')
    await form.arm.click()
    await form.confirm.click()
    await expect(page.getByText('Current password is incorrect.')).toBeVisible()
    await expect(form.password).toHaveValue('Not-The-Password-1!')
    await expect(form.armed).toBeHidden()
    await expect(form.arm).toBeEnabled()
    expect((await operator.getUser(user.id)).status).toBe('active')
    expect(await statusOf(other, 'GET', '/api/v1/profiles')).toBe(200)
  })

  test('I-DEL-14 the deletion is documented as reversible only by the cancel: an administrator restores the account, sessions stay gone', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    const other = await apiSignIn(user)
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    await form.password.fill(user.password)
    await form.arm.click()
    await form.confirm.click()
    await deleted(page)

    // Activating it by a plain status change is refused while the erasure is scheduled.
    const activate = await operator.raw('PATCH', `/api/v1/users/${user.id}/status`, { status: 'active' })
    expect(activate.status()).toBe(409)
    expect((await operator.getUser(user.id)).status).toBe('inactive')

    await operator.api('POST', `/api/v1/users/${user.id}/deletion/cancel`, {})
    expect((await operator.getUser(user.id)).status).toBe('active')
    expect(await signInRefused(user.username, user.password)).toBe(false)
    // The sessions revoked by the request do not come back.
    expect(await statusOf(other, 'GET', '/api/v1/profiles')).toBe(401)
  })

  test('I-DEL-08 gated: no credentials is a 401; without the delete permission the request is refused; a wrong password over the API is a 401', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    const anonymous = await api(IDENTITY_API)
    expect([401, 403]).toContain((await anonymous.delete(ACCOUNT, { data: { current_password: user.password } })).status())
    await anonymous.dispose()

    const live = await apiSignIn(user)
    const wrong = await live.ctx.delete(ACCOUNT, { data: { current_password: 'nope-nope-nope' }, headers: { Authorization: `Bearer ${live.token}` } })
    expect(wrong.status()).toBe(401)
    expect((await operator.getUser(user.id)).status).toBe('active')

    await signInToIdentity(page, user)
    for (const role of await operator.userRoles(user.id)) await operator.raw('DELETE', `/api/v1/users/${user.id}/roles/${role.role_id}`)
    const forbidden = await apiSignIn(user)
    expect([401, 403]).toContain((await forbidden.ctx.delete(ACCOUNT, { data: { current_password: user.password }, headers: { Authorization: `Bearer ${forbidden.token}` } })).status())
    expect([401, 403]).toContain((await pageFetch(page, 'DELETE', ACCOUNT, { current_password: user.password })).status)
    expect((await operator.getUser(user.id)).status).toBe('active')
  })

  test('I-DEL-06 double click on the confirm: one DELETE, one deletion', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    await form.password.fill(user.password)
    await form.arm.click()
    await expectExactlyOneWrite(page, DELETE, () => rapidClick(form.confirm), () => deleted(page))
    expect((await operator.getUser(user.id)).status).toBe('inactive')
  })

  test('I-DEL-07 a 500: message shown, password kept, disarmed, account untouched', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    await page.route('**/api/v1/account', (route) =>
      route.request().method() === 'DELETE'
        ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Internal Server Error' }) })
        : route.fallback(),
    )
    const form = deleteForm(page)
    await form.password.fill(user.password)
    await form.arm.click()
    await form.confirm.click()
    await expect(page.getByRole('alert').filter({ hasText: /Internal Server Error|Could not delete your account/ })).toBeVisible()
    await expect(form.password).toHaveValue(user.password)
    await expect(form.arm).toBeEnabled()
    await expect(page).toHaveURL(`${IDENTITY}/account/delete`)
    expect((await operator.getUser(user.id)).status).toBe('active')
  })

  test('I-DEL-09 deleting one account touches no other account', async ({ page, readyUser, operator, otherTenant }) => {
    const mine = await readyUser({ label: 'qa-del-a' })
    const bystander = await readyUser({ label: 'qa-del-b' })
    const bystanderSession = await apiSignIn(bystander)
    await signInToIdentity(page, mine)
    await openDelete(page)
    const form = deleteForm(page)
    await form.password.fill(mine.password)
    await form.arm.click()
    await form.confirm.click()
    await deleted(page)
    expect((await operator.getUser(bystander.id)).status).toBe('active')
    expect(await statusOf(bystanderSession, 'GET', '/api/v1/profiles')).toBe(200)

    // The restore route is scoped to the caller's tenant: a user of another tenant is a 404.
    expect((await operator.raw('POST', `/api/v1/users/${otherTenant.user.id}/deletion/cancel`, {})).status()).toBe(404)
  })

  test('I-DEL-10 reload while armed: disarmed, nothing written; Back after the deletion stays signed out and writes nothing', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    await form.password.fill(user.password)
    await form.arm.click()
    await expect(form.armed).toBeVisible()
    await expectNoWrite(page, DELETE, () => page.reload(), () => expect(form.arm).toBeVisible())
    await expect(form.armed).toBeHidden()
    expect((await operator.getUser(user.id)).status).toBe('active')

    await form.password.fill(user.password)
    await form.arm.click()
    await form.confirm.click()
    await deleted(page)
    await expectNoWrite(page, DELETE, () => page.goBack(), () => expect(page).toHaveURL(new RegExp(`^${IDENTITY}/(login|account/deletion/scheduled)`)))
    await expect(page.getByRole('button', { name: 'Yes, delete my account' })).toBeHidden()
    expect((await operator.getUser(user.id)).status).toBe('inactive')
  })

  test('I-DEL-11 keyboard only: type the password, Enter arms, Enter confirms; Cancel by key; axe on each state', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await openDelete(page)
    const form = deleteForm(page)
    await expectAccessible(page, 'delete account page')
    await form.password.focus()
    await page.keyboard.type(user.password)
    await page.keyboard.press('Enter')
    await expect(form.armed).toBeVisible()
    await expectAccessible(page, 'delete account armed')

    // Cancel by keyboard disarms, and focus is still on the page, not dropped on the body.
    await form.cancel.focus()
    await page.keyboard.press('Enter')
    await expect(form.armed).toBeHidden()
    await expect(page.locator('body')).not.toBeFocused()
    expect((await operator.getUser(user.id)).status).toBe('active')

    await form.password.focus()
    await page.keyboard.press('Enter')
    await expect(form.armed).toBeVisible()
    await page.keyboard.press('Enter')
    await deleted(page)
    expect((await operator.getUser(user.id)).status).toBe('inactive')
  })

  test('I-DEL-12 no raw translation key on the form, armed state, errors, and the scheduled page', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-del' })
    await signInToIdentity(page, user)
    await page.goto('/account/data')
    await expectNoRawTranslationKeys(page, 'data & privacy')
    await openDelete(page)
    await expectNoRawTranslationKeys(page, 'delete account')
    const form = deleteForm(page)
    await form.password.fill('wrong-wrong-wrong')
    await form.arm.click()
    await expectNoRawTranslationKeys(page, 'delete account armed')
    await form.confirm.click()
    await expect(page.getByText('Current password is incorrect.')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'wrong password')
    await form.password.fill(user.password)
    await form.arm.click()
    await form.confirm.click()
    await deleted(page)
    await expectNoRawTranslationKeys(page, 'deletion scheduled')
  })
})

test.describe('cancel link', () => {
  test('I-DEL-16 no token: the invalid-link page, no request; a made-up token is refused and nothing is claimed', async ({ page }) => {
    await expectNoWrite(page, { method: 'POST', path: `${ACCOUNT}/deletion/cancel` }, () => page.goto('/account/deletion/cancel'), () =>
      expect(page.getByText('This link cannot be used')).toBeVisible(),
    )
    await expect(page.getByRole('link', { name: 'Back to sign in' })).toBeVisible()

    await page.goto('/account/deletion/cancel?token=not-a-real-token')
    // Opening the link spends nothing: the person has to click.
    await expect(page.getByText('Keep your account?')).toBeVisible()
    await expectAccessible(page, 'cancel deletion')
    await expectNoRawTranslationKeys(page, 'cancel deletion')
    const response = await expectExactlyOneWrite(
      page,
      { method: 'POST', path: `${ACCOUNT}/deletion/cancel` },
      () => page.getByRole('button', { name: 'Cancel the deletion' }).click(),
      () => expect(page.getByText('This link cannot be used')).toBeVisible(),
    )
    expect(response.status()).toBe(400)
    await expect(page.getByText('Your account is restored')).toBeHidden()
    await expectNoRawTranslationKeys(page, 'cancel deletion invalid')
    await expectAccessible(page, 'cancel deletion invalid')
  })

  test('I-DEL-20 double click on Cancel the deletion: one POST', async ({ page }) => {
    await page.goto('/account/deletion/cancel?token=not-a-real-token')
    await expectExactlyOneWrite(
      page,
      { method: 'POST', path: `${ACCOUNT}/deletion/cancel` },
      () => rapidClick(page.getByRole('button', { name: 'Cancel the deletion' })),
      () => expect(page.getByText('This link cannot be used')).toBeVisible(),
    )
  })

  test('I-DEL-17 over the API: made-up, empty and oversized tokens give the generic refusal, never a hint', async () => {
    const ctx = await api(IDENTITY_API)
    const answers = new Set<string>()
    for (const token of [randomBytes(32).toString('hex'), randomBytes(16).toString('base64url'), 'x'.repeat(256)]) {
      const res = await ctx.post(`${ACCOUNT}/deletion/cancel`, { data: { token } })
      expect(res.status()).toBe(400)
      answers.add(JSON.stringify(await res.json()))
    }
    expect(answers.size, 'one answer for every unknown token').toBe(1)
    expect((await ctx.post(`${ACCOUNT}/deletion/cancel`, { data: { token: '' } })).status()).toBe(400)
    expect((await ctx.post(`${ACCOUNT}/deletion/cancel`, { data: { token: 'x'.repeat(257) } })).status()).toBe(400)
    await ctx.dispose()
  })
})
