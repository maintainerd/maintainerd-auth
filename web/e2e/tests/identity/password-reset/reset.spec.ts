import { expectIdentityAccessible as expectAccessible, liveTenant, tenantUser } from '../../../lib/qa/hosted'
import { expect, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { hasLink, linkIn, mailbox, useMailSink } from '../../../lib/qa/mail'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { LoginForm } from '../sign-in/sign-in'
import { FRESH_PASSWORD, passwordOfLength, requestResetLink, RESET, ResetForm } from './reset'

// Identity › Password reset › setting a new password from the emailed link at
// /reset-password (I-PWR-30…59).

test.describe('reset password', () => {
  test.describe.configure({ timeout: 60_000 })
  test.beforeEach(async ({ operator }) => {
    await useMailSink(operator)
  })

  test('I-PWR-30 A: the link opens the form for the account, the new password signs in, the old one does not', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const form = new ResetForm(page)
    await form.open(await requestResetLink(user.email, seed.identityClientId))
    await expect(page.getByText(user.email)).toBeVisible()
    await form.fill(FRESH_PASSWORD)
    await expectExactlyOneWrite(page, RESET, () => form.submit.click(), () => expect(form.done).toBeVisible())
    await page.getByRole('button', { name: 'Go to login' }).click()
    await expect(page).toHaveURL(/\/login/)
    const login = new LoginForm(page)
    await login.signIn({ username: user.username, password: user.password })
    await expect(login.alert).toBeVisible()
    await login.signIn({ username: user.username, password: FRESH_PASSWORD })
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-PWR-31 B: nothing filled: an error under each field, no request', async ({ page, readyUser, seed }) => {
    const form = new ResetForm(page)
    await form.open(await requestResetLink((await readyUser()).email, seed.identityClientId))
    await expectNoWrite(page, RESET, () => form.submit.click(), () => expect(form.error('confirm')).toBeVisible())
    await expect(form.error('password')).toHaveText('Password is required')
    await expect(form.error('confirm')).toHaveText('Please confirm your password')
    await expect(form.password).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-PWR-32 C: a short password and a mismatched confirmation are refused, no request', async ({ page, readyUser, seed }) => {
    const form = new ResetForm(page)
    await form.open(await requestResetLink((await readyUser()).email, seed.identityClientId))
    await form.fill('Zq9!vLm2#xK', 'something-else-1234')
    await expectNoWrite(page, RESET, () => form.submit.click(), () => expect(form.error('password')).toBeVisible())
    await expect(form.error('password')).toHaveText(/at least 12 characters/)
    await expect(form.error('confirm')).toHaveText('Passwords must match')
  })

  test('I-PWR-33 D: min-1 and max+1 characters are refused on the form, from the tenant policy', async ({ page, readyUser, seed }) => {
    const policy = (await (await (await apiFromRandomIp(IDENTITY_API)).get('/api/v1/tenant?domain=identity.e2e.localhost')).json()).data.password_config as { min_length: number; max_length: number }
    const form = new ResetForm(page)
    await form.open(await requestResetLink((await readyUser()).email, seed.identityClientId))
    for (const length of [policy.min_length - 1, policy.max_length + 1]) {
      await form.fill(passwordOfLength(length))
      await expectNoWrite(page, RESET, () => form.submit.click(), () => expect(form.error('password')).toBeVisible())
      await expect(form.error('password')).toHaveText(/at least|not exceed/)
    }
  })

  for (const edge of ['min_length', 'max_length'] as const) {
    test(`I-PWR-34 D: a password of exactly the policy's ${edge === 'min_length' ? 'minimum' : 'maximum'} is saved by the server and signs in`, async ({ page, readyUser, seed }) => {
      const policy = (await (await (await apiFromRandomIp(IDENTITY_API)).get('/api/v1/tenant?domain=identity.e2e.localhost')).json()).data.password_config as Record<string, number>
      const user = await readyUser()
      const password = passwordOfLength(policy[edge])
      const form = new ResetForm(page)
      await form.open(await requestResetLink(user.email, seed.identityClientId))
      await form.fill(password)
      const response = await expectExactlyOneWrite(page, RESET, () => form.submit.click(), () => expect(form.done).toBeVisible())
      expect(response.status()).toBe(200)
      const login = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${seed.identityClientId}`, { data: { username: user.username, password } })
      expect(login.status()).toBe(200)
    })
  }

  test('I-PWR-35 E: the password the account already has is refused as reused, on the Password field', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const form = new ResetForm(page)
    await form.open(await requestResetLink(user.email, seed.identityClientId))
    await form.fill(user.password)
    await form.submit.click()
    await expect(form.error('password')).toBeVisible()
    await expect(form.done).toBeHidden()
    const login = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${seed.identityClientId}`, { data: { username: user.username, password: user.password } })
    expect(login.status()).toBe(200)
  })

  test('I-PWR-36 F: a double click on Reset password sends one request', async ({ page, readyUser, seed }) => {
    const form = new ResetForm(page)
    await form.open(await requestResetLink((await readyUser()).email, seed.identityClientId))
    await form.fill(FRESH_PASSWORD)
    await expectExactlyOneWrite(page, RESET, () => rapidClick(form.submit), () => expect(form.done).toBeVisible())
  })

  test('I-PWR-37 G: a 500 shows an error and keeps the form; the link still works after; a refused password is shown on its field', async ({ page, readyUser, seed }) => {
    const form = new ResetForm(page)
    await form.open(await requestResetLink((await readyUser()).email, seed.identityClientId))
    await page.route('**/api/v1/reset-password?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible()
    await expect(form.password).toHaveValue(FRESH_PASSWORD)
    await expect(form.submit).toBeEnabled()
    await expect(form.done).toBeHidden()
    await page.unroute('**/api/v1/reset-password?*')
    // A password the server's policy refuses (a common one) is shown next to the field.
    await form.fill('password1234')
    await form.submit.click()
    await expect(form.error('password')).toBeVisible()
    await expect(form.done).toBeHidden()
    // The refusals did not spend the link.
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(form.done).toBeVisible()
  })

  test('I-PWR-38 A: a link works once; the same link a second time is invalid', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const link = await requestResetLink(user.email, seed.identityClientId)
    const form = new ResetForm(page)
    await form.open(link)
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(form.done).toBeVisible()
    await page.goto(link)
    await expect(form.invalid).toBeVisible()
    await expect(page.getByRole('button', { name: 'Request new reset link' })).toBeVisible()
    // And the API refuses it as well.
    const query = new URL(link).search
    const again = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/reset-password${query}`, { data: { new_password: passwordOfLength(20) } })
    expect(again.status()).toBeGreaterThanOrEqual(400)
    expect(again.status()).toBeLessThan(500)
  })

  test('I-PWR-39 A: a tampered link (token, signature, expiry, missing part) is invalid and changes nothing', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const link = new URL(await requestResetLink(user.email, seed.identityClientId))
    const variants: [string, (u: URL) => void][] = [
      ['token', (u) => u.searchParams.set('token', `${u.searchParams.get('token')}0`)],
      ['signature', (u) => u.searchParams.set('sig', `x${u.searchParams.get('sig')}`)],
      ['expiry in the past', (u) => u.searchParams.set('expires', '1600000000')],
      ['expiry pushed out', (u) => u.searchParams.set('expires', String(Number(u.searchParams.get('expires')) + 86_400))],
      ['no signature', (u) => u.searchParams.delete('sig')],
      ['no token', (u) => u.searchParams.delete('token')],
    ]
    const form = new ResetForm(page)
    for (const [name, change] of variants) {
      const bad = new URL(link)
      change(bad)
      await page.goto(bad.toString())
      await expect(form.invalid, name).toBeVisible()
      await expect(form.password, name).toBeHidden()
      const direct = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/reset-password${bad.search}`, { data: { new_password: FRESH_PASSWORD } })
      expect(direct.status(), name).toBeGreaterThanOrEqual(400)
    }
    // The untouched link still works: nothing above spent it.
    await form.open(link.toString())
  })

  test('I-PWR-40 A: asking again invalidates the earlier link; the newest works', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const first = await requestResetLink(user.email, seed.identityClientId)
    const box = mailbox(user.email)
    const res = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/forgot-password?client_id=${seed.identityClientId}`, { data: { email: user.email } })
    expect(res.status()).toBe(200)
    const second = linkIn(await box.next(hasLink('/reset-password')), '/reset-password')
    expect(second).not.toBe(first)
    const form = new ResetForm(page)
    await page.goto(first)
    await expect(form.invalid).toBeVisible()
    await form.open(second)
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(form.done).toBeVisible()
  })

  test('I-PWR-41 H: a link for an account that has since been suspended does not reset it', async ({ page, readyUser, operator, seed }) => {
    const user = await readyUser()
    const link = await requestResetLink(user.email, seed.identityClientId)
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    await page.goto(link)
    const form = new ResetForm(page)
    if (await form.password.isVisible({ timeout: 3000 }).catch(() => false)) {
      await form.fill(FRESH_PASSWORD)
      await form.submit.click()
    }
    await expect(form.done).toBeHidden()
    const login = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${seed.identityClientId}`, { data: { username: user.username, password: FRESH_PASSWORD } })
    expect(login.status()).toBe(401)
  })

  test('I-PWR-42 I: a tenant\'s link cannot be re-aimed at another tenant, and a link only ever resets the account it names', async ({ page, operator, readyUser, seed }) => {
    const tenant = await liveTenant(operator)
    const theirs = await tenantUser(operator, tenant)
    const mine = await readyUser()
    const theirLink = new URL(await requestResetLink(theirs.email, tenant.clientId, () => tenant.newApi()))
    const myLink = new URL(await requestResetLink(mine.email, seed.identityClientId))
    const form = new ResetForm(page)
    // The tenant's link re-aimed at the system tenant's client: the signature no longer matches.
    const reaimed = new URL(theirLink)
    reaimed.searchParams.delete('tenant_id')
    reaimed.searchParams.delete('client_id')
    reaimed.searchParams.set('client_id', seed.identityClientId)
    await page.goto(reaimed.toString())
    await expect(form.invalid).toBeVisible()
    const api = await apiFromRandomIp(IDENTITY_API)
    expect((await api.post(`/api/v1/reset-password${reaimed.search}`, { data: { new_password: FRESH_PASSWORD } })).status()).toBeGreaterThanOrEqual(400)
    // The system tenant's link spoken on the other tenant's host resets the account it names (the link carries its tenant), and no one else.
    const spoken = await (await tenant.newApi()).post(`/api/v1/reset-password${myLink.search}`, { data: { new_password: FRESH_PASSWORD } })
    expect(spoken.status()).toBe(200)
    expect((await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${seed.identityClientId}`, { data: { username: mine.username, password: FRESH_PASSWORD } })).status()).toBe(200)
    expect((await (await tenant.newApi()).post(`/api/v1/login?client_id=${tenant.clientId}`, { data: { username: theirs.username, password: theirs.password } })).status()).toBe(200)
    // The tenant's own link still opens its form.
    await form.open(theirLink.toString())
  })

  test('I-PWR-43 J: reload keeps the form but empties the fields; Back after the reset does not resubmit', async ({ page, readyUser, seed }) => {
    const form = new ResetForm(page)
    await form.open(await requestResetLink((await readyUser()).email, seed.identityClientId))
    await form.fill(FRESH_PASSWORD)
    await expectNoWrite(page, RESET, () => page.reload(), () => expect(form.heading).toBeVisible())
    await expect(form.password).toHaveValue('')
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(form.done).toBeVisible()
    await expectNoWrite(page, RESET, () => page.goBack(), () => expect(page).not.toHaveURL(/reset-password.*done/))
  })

  test('I-PWR-44 A: a return_to that points off-site is not followed after the reset', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const link = new URL(await requestResetLink(user.email, seed.identityClientId))
    link.searchParams.set('return_to', 'https://evil.example/steal')
    const form = new ResetForm(page)
    await form.open(link.toString())
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(form.done).toBeVisible()
    await page.getByRole('button', { name: 'Go to login' }).click()
    await expect(page).toHaveURL(/\/login/)
    await new LoginForm(page).signIn({ username: user.username, password: FRESH_PASSWORD })
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-PWR-45 K: keyboard-only reset; axe on the form, its errors, the success and the invalid page', async ({ page, readyUser, seed }) => {
    const link = await requestResetLink((await readyUser()).email, seed.identityClientId)
    const form = new ResetForm(page)
    await form.open(link)
    await expectAccessible(page, '/reset-password')
    await form.submit.focus()
    await page.keyboard.press('Enter')
    await expect(form.error('password')).toBeVisible()
    await expectAccessible(page, '/reset-password with errors')
    await form.password.focus()
    await page.keyboard.type(FRESH_PASSWORD)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(form.confirm).toBeFocused()
    await page.keyboard.type(FRESH_PASSWORD)
    await expectExactlyOneWrite(page, RESET, () => page.keyboard.press('Enter'), () => expect(form.done).toBeVisible())
    await expectAccessible(page, '/reset-password done')
    await page.goto(link)
    await expect(form.invalid).toBeVisible()
    await expectAccessible(page, '/reset-password invalid')
  })

  test('I-PWR-46 L: no raw translation key on any state of the reset page', async ({ page, readyUser, seed }) => {
    const link = await requestResetLink((await readyUser()).email, seed.identityClientId)
    const form = new ResetForm(page)
    await form.open(link)
    await expectNoRawTranslationKeys(page, '/reset-password')
    await form.submit.click()
    await expect(form.error('password')).toBeVisible()
    await expectNoRawTranslationKeys(page, '/reset-password with errors')
    await form.fill(FRESH_PASSWORD)
    await form.submit.click()
    await expect(form.done).toBeVisible()
    await expectNoRawTranslationKeys(page, '/reset-password done')
    await page.goto(link)
    await expect(form.invalid).toBeVisible()
    await expectNoRawTranslationKeys(page, '/reset-password invalid')
  })

  test('I-PWR-47 A: the signed-in account page can send itself a reset link', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const box = mailbox(user.email)
    await page.goto('/login')
    await new LoginForm(page).signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    await page.goto('/account/security/password')
    await page.getByRole('button', { name: 'Forgot your current password?' }).click()
    await page.getByRole('button', { name: 'Send password reset link' }).click()
    const link = linkIn(await box.next(hasLink('/reset-password')), '/reset-password')
    expect(new URL(link).origin).toBe(IDENTITY)
    void seed
  })
})
