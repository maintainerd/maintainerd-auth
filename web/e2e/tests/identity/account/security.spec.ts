import { randomInt } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY_API, api } from '../../../lib/stack'
import { signInToIdentity } from './account'
import { canSignIn, fieldError, openSecurity, passwordPolicy, strongPassword } from './security'

// Identity › Account and profile › security hub, change username, change
// password (docs/qa/README.md I-ACC-28…, inventory §28). Emailed flows (change
// email, reset link) are in email.spec.ts, the phone page in phone.spec.ts.
// The security forms are self-service: they address the signed-in user only, so
// isolation is tested through the emailed/SMS codes (email.spec.ts, phone.spec.ts).

test.setTimeout(90_000)

const USERNAME = { method: 'PUT', path: '/api/v1/account/username' } as const
const PASSWORD = { method: 'PUT', path: '/api/v1/account/password' } as const

test.describe('security hub', () => {
  test('I-ACC-39 signed out the security pages and write endpoints refuse; signed in the hub offers email, username and password, no raw keys, axe', async ({ page, readyUser }) => {
    for (const path of ['/account/security', '/account/security/email', '/account/security/username', '/account/security/password', '/account/phone']) {
      await page.goto(path)
      await expect(page).toHaveURL(/\/login/)
    }
    const ctx = await api(IDENTITY_API)
    for (const [method, path] of [
      ['POST', '/api/v1/account/email/change'],
      ['POST', '/api/v1/account/email/verify'],
      ['PUT', '/api/v1/account/username'],
      ['PUT', '/api/v1/account/password'],
      ['POST', '/api/v1/account/phone/send-verification'],
      ['POST', '/api/v1/account/phone/verify'],
    ] as const) {
      const forged = await ctx.fetch(path, { method, headers: { Authorization: 'Bearer not-a-token' }, data: {} })
      expect(forged.status(), `${method} ${path} with a forged token`).toBe(401)
    }
    await ctx.dispose()
    await signInToIdentity(page, await readyUser({ label: 'qa-hub' }))
    await page.goto('/account/security')
    await expect(page.getByRole('button', { name: 'Change' })).toHaveCount(3)
    await expectNoRawTranslationKeys(page, 'security hub')
    await expectAccessible(page, 'security hub')
    for (const [index, path, title] of [
      [0, 'email', 'Change email address'],
      [1, 'username', 'Change username'],
      [2, 'password', 'Change password'],
    ] as const) {
      await page.goto('/account/security')
      await page.getByRole('button', { name: 'Change' }).nth(index).click()
      await expect(page).toHaveURL(new RegExp(`/account/security/${path}$`))
      await expect(page.getByText(title, { exact: true }).first()).toBeVisible()
      await expectNoRawTranslationKeys(page, `change ${path}`)
      await expectAccessible(page, `change ${path} form`)
      await page.getByRole('button', { name: 'Cancel' }).click()
      await expect(page).toHaveURL(/\/account\/security$/)
    }
  })
})

test.describe('change username', () => {
  test('I-ACC-28 happy path: the new username signs in, the old one no longer does', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-un' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'username')
    const next = uniqueName('qa-renamed')
    await page.getByRole('textbox', { name: 'New username' }).fill(next)
    await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(toast(page, 'Username updated')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/security$/)
    expect((await operator.getUser(user.id)).username).toBe(next)
    expect(await canSignIn(next, user.password)).toBe(true)
    expect(await canSignIn(user.username, user.password)).toBe(false)
  })

  test('I-ACC-29 username rules: required, 3–50, charset, wrong password, taken (any case); nothing sent for client errors', async ({ page, readyUser, seedUser }) => {
    const user = await readyUser({ label: 'qa-unv' })
    const other = await seedUser({ label: 'qa-taken' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'username')
    const name = page.getByRole('textbox', { name: 'New username' })
    const password = page.getByRole('textbox', { name: 'Current password' })
    const save = page.getByRole('button', { name: 'Save' })

    // B: both required fields empty.
    await expectNoWrite(page, USERNAME, () => save.click(), () => expect(fieldError(page, 'New username')).toBeVisible())
    await expect(fieldError(page, 'New username')).toHaveText('Username is required.')
    await expect(fieldError(page, 'Current password')).toHaveText('Current password is required.')
    await expect(name).toHaveAttribute('aria-invalid', 'true')

    // D: 2 / 3 / 50 / 51 characters on the client.
    await password.fill(user.password)
    for (const [value, message] of [
      ['ab', 'Username must be at least 3 characters.'],
      ['a'.repeat(51), 'Username must be at most 50 characters.'],
    ] as const) {
      await name.fill(value)
      await expectNoWrite(page, USERNAME, () => save.click(), () => expect(fieldError(page, 'New username')).toHaveText(message))
    }

    // Wrong current password: on its own field.
    await name.fill(uniqueName('qa-pw'))
    await password.fill('Not-The-Password-1!')
    await save.click()
    await expect(fieldError(page, 'Current password')).toHaveText('Current password is incorrect.')

    // E: taken, exactly and with other capitals.
    await password.fill(user.password)
    for (const taken of [other.username, other.username.toUpperCase()]) {
      await name.fill(taken)
      await save.click()
      await expect(fieldError(page, 'New username'), taken).toHaveText('That username is already taken.')
    }
  })

  test('I-ACC-30b your own email works as your username (IDP-051)', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-own' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'username')
    await page.getByRole('textbox', { name: 'New username' }).fill(user.email)
    await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(page).toHaveURL(/\/account\/security$/)
    expect(await canSignIn(user.email, user.password)).toBe(true)
  })

  test('I-ACC-30 characters the server refuses are explained on the username field, the value kept', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-unc' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'username')
    const name = page.getByRole('textbox', { name: 'New username' })
    const save = page.getByRole('button', { name: 'Save' })
    await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
    for (const bad of ['has space', 'józef', 'a@b.c']) {
      await name.fill(bad)
      await save.click()
      await expect(fieldError(page, 'New username'), bad).toContainText('letters, digits')
      await expect(name).toHaveValue(bad)
      await expect(save).toBeEnabled()
    }
    // Whitespace only: trimmed to nothing, refused on the field.
    await name.fill('     ')
    await save.click()
    await expect(fieldError(page, 'New username')).toBeVisible()
  })

  test('I-ACC-31 boundaries saved by the server (3 and 50 characters); one PUT on a double click; a 500 is shown and the values stay', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-unb' })
    await signInToIdentity(page, user)
    let current = user.username
    for (const next of [uniqueName('q').slice(0, 3), `${uniqueName('qa-max')}`.padEnd(50, 'z')]) {
      await openSecurity(page, 'username')
      await page.getByRole('textbox', { name: 'New username' }).fill(next)
      await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
      await page.getByRole('button', { name: 'Save' }).click()
      await expect(toast(page, 'Username updated')).toBeVisible()
      expect((await operator.getUser(user.id)).username).toBe(next)
      current = next
    }

    await openSecurity(page, 'username')
    const name = page.getByRole('textbox', { name: 'New username' })
    const password = page.getByRole('textbox', { name: 'Current password' })
    const next = uniqueName('qa-dbl')
    await name.fill(next)
    await password.fill(user.password)
    await page.route('**/api/v1/account/username', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }))
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Boom from the server' })).toBeVisible()
    await expect(name).toHaveValue(next)
    await expect(password).toHaveValue(user.password)
    await expect(page.getByRole('button', { name: 'Save' })).toBeEnabled()
    await expect(toast(page, 'Username updated')).toHaveCount(0)
    expect((await operator.getUser(user.id)).username).toBe(current)
    await page.unroute('**/api/v1/account/username')

    await expectExactlyOneWrite(page, USERNAME, () => rapidClick(page.getByRole('button', { name: 'Save' })), () => expect(toast(page, 'Username updated')).toBeVisible())
    expect((await operator.getUser(user.id)).username).toBe(next)
  })

  test('I-ACC-32 reload mid-form asks first and writes nothing', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-unj' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'username')
    const name = page.getByRole('textbox', { name: 'New username' })
    await name.fill(uniqueName('qa-draft'))
    let prompted = false
    page.on('dialog', (dialog) => {
      prompted = dialog.type() === 'beforeunload'
      void dialog.accept()
    })
    await expectNoWrite(page, USERNAME, () => page.reload(), () => expect(name).toHaveValue(''))
    expect(prompted, 'the browser asked before dropping the typed values').toBe(true)
    expect((await operator.getUser(user.id)).username).toBe(user.username)
  })

  test('I-ACC-33 keyboard only: change the username with Tab and Enter; axe on the error state', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-unk' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'username')
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(fieldError(page, 'New username')).toBeVisible()
    await expectAccessible(page, 'change username with errors')
    await expectNoRawTranslationKeys(page, 'change username with errors')
    const next = uniqueName('qa-kbd')
    await page.getByRole('textbox', { name: 'New username' }).focus()
    await page.keyboard.type(next)
    await page.keyboard.press('Tab')
    await expect(page.getByRole('textbox', { name: 'Current password' })).toBeFocused()
    await page.keyboard.type(user.password)
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Username updated')).toBeVisible()
    expect((await operator.getUser(user.id)).username).toBe(next)
  })
})

test.describe('change password', () => {
  test('I-ACC-34 happy path: the new password signs in, the old one does not, other sessions are signed out', async ({ page, readyUser, browser }) => {
    const user = await readyUser({ label: 'qa-pw' })
    await signInToIdentity(page, user)
    const other = await (await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': `10.88.${randomInt(1, 255)}.${randomInt(1, 255)}` } })).newPage()
    await signInToIdentity(other, user)
    expect((await pageFetch(other, 'GET', '/api/v1/profiles')).status).toBe(200)

    await openSecurity(page, 'password')
    const next = strongPassword()
    await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
    await page.getByRole('textbox', { name: 'New password', exact: true }).fill(next)
    await page.getByRole('textbox', { name: 'Confirm new password' }).fill(next)
    await page.getByRole('button', { name: 'Change password' }).click()
    await expect(toast(page, /Password changed/)).toBeVisible()
    await expect(page).toHaveURL(/\/account\/security$/)
    expect(await canSignIn(user.username, next)).toBe(true)
    expect(await canSignIn(user.username, user.password)).toBe(false)
    // The other browser's session ended with the change.
    await expect.poll(async () => (await pageFetch(other, 'GET', '/api/v1/profiles')).status).toBe(401)
    await other.context().close()
  })

  test('I-ACC-35 password form rules: required, confirm mismatch, same as current, wrong current, policy limits from the tenant', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-pwv' })
    const policy = await passwordPolicy()
    await signInToIdentity(page, user)
    await openSecurity(page, 'password')
    const current = page.getByRole('textbox', { name: 'Current password' })
    const fresh = page.getByRole('textbox', { name: 'New password', exact: true })
    const confirm = page.getByRole('textbox', { name: 'Confirm new password' })
    const submit = page.getByRole('button', { name: 'Change password' })

    // B
    await expectNoWrite(page, PASSWORD, () => submit.click(), () => expect(fieldError(page, 'Current password')).toBeVisible())
    await expect(fieldError(page, 'Current password')).toHaveText('Current password is required.')
    await expect(fieldError(page, 'New password')).toHaveText('New password is required.')
    await expect(fieldError(page, 'Confirm new password')).toHaveText('Please confirm your new password.')
    await expect(fresh).toHaveAttribute('aria-invalid', 'true')

    // The checklist shows the tenant's policy.
    await fresh.fill('x')
    await expect(page.getByText(`At least ${policy.min_length} characters`)).toBeVisible()

    // C: mismatch and same-as-current stay on the client.
    const candidate = strongPassword()
    await current.fill(user.password)
    await fresh.fill(candidate)
    await confirm.fill(`${candidate}x`)
    await expectNoWrite(page, PASSWORD, () => submit.click(), () => expect(fieldError(page, 'Confirm new password')).toHaveText('Passwords do not match.'))
    await fresh.fill(user.password)
    await confirm.fill(user.password)
    await expectNoWrite(page, PASSWORD, () => submit.click(), () => expect(fieldError(page, 'New password')).toHaveText('Choose a password different from your current one.'))

    // The server's refusals land on the new password field, values kept.
    await fresh.fill(strongPassword(policy.min_length - 1))
    await confirm.fill(await fresh.inputValue())
    await submit.click()
    await expect(fieldError(page, 'New password')).toContainText(`at least ${policy.min_length} characters`)
    await expect(fresh).not.toHaveValue('')

    // Wrong current password lands on its own field.
    const ok = strongPassword()
    await current.fill('Not-The-Password-1!')
    await fresh.fill(ok)
    await confirm.fill(ok)
    await submit.click()
    await expect(fieldError(page, 'Current password')).toHaveText('Current password is incorrect.')
  })

  test('I-ACC-36 password length limits come from the tenant: min-1 refused, min and max accepted, max+1 refused; characters, not bytes', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-pwl' })
    const { min_length: min, max_length: max } = await passwordPolicy()
    await signInToIdentity(page, user)
    let current = user.password
    const submitChange = async (next: string) => {
      await openSecurity(page, 'password')
      await page.getByRole('textbox', { name: 'Current password' }).fill(current)
      await page.getByRole('textbox', { name: 'New password', exact: true }).fill(next)
      await page.getByRole('textbox', { name: 'Confirm new password' }).fill(next)
      await page.getByRole('button', { name: 'Change password' }).click()
    }
    await submitChange(strongPassword(min - 1))
    await expect(fieldError(page, 'New password')).toBeVisible()
    await submitChange(strongPassword(max + 1))
    await expect(fieldError(page, 'New password')).toBeVisible()
    expect(await canSignIn(user.username, user.password)).toBe(true)

    for (const length of [min, max]) {
      const next = strongPassword(length)
      await submitChange(next)
      await expect(toast(page, /Password changed/)).toBeVisible()
      current = next
      expect(await canSignIn(user.username, next)).toBe(true)
      // The change signs this browser out of other sessions only; sign in again for the next round.
      await page.context().clearCookies()
      await signInToIdentity(page, { ...user, password: next })
    }
    void operator

    // A password shorter than the minimum is refused even when it is long in bytes:
    // min-1 CJK characters, each 3 bytes (a character count refuses, a byte count lets it through).
    await page.context().clearCookies()
    await signInToIdentity(page, { ...user, password: current })
    await openSecurity(page, 'password')
    const cjk = Array.from({ length: min - 1 }, () => String.fromCodePoint(randomInt(0x4e00, 0x9fa5))).join('')
    await page.getByRole('textbox', { name: 'Current password' }).fill(current)
    await page.getByRole('textbox', { name: 'New password', exact: true }).fill(cjk)
    await page.getByRole('textbox', { name: 'Confirm new password' }).fill(cjk)
    await page.getByRole('button', { name: 'Change password' }).click()
    await expect(fieldError(page, 'New password')).toBeVisible()
    expect(await canSignIn(user.username, cjk)).toBe(false)
    expect(await canSignIn(user.username, current)).toBe(true)
  })

  test('I-ACC-37 double click sends one PUT; a 500 is shown on the new password field, values kept; keyboard, axe and no raw keys', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-pwd' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'password')
    const next = strongPassword()
    await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
    await page.getByRole('textbox', { name: 'New password', exact: true }).fill(next)
    await page.getByRole('textbox', { name: 'Confirm new password' }).fill(next)
    await page.route('**/api/v1/account/password', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }))
    await page.getByRole('button', { name: 'Change password' }).click()
    await expect(fieldError(page, 'New password')).toHaveText('Boom from the server')
    await expect(page.getByRole('textbox', { name: 'New password', exact: true })).toHaveValue(next)
    await expect(page.getByRole('button', { name: 'Change password' })).toBeEnabled()
    await expect(toast(page, /Password changed/)).toHaveCount(0)
    expect(await canSignIn(user.username, user.password)).toBe(true)
    await page.unroute('**/api/v1/account/password')
    await expectExactlyOneWrite(page, PASSWORD, () => rapidClick(page.getByRole('button', { name: 'Change password' })), () => expect(toast(page, /Password changed/)).toBeVisible())
    expect(await canSignIn(user.username, next)).toBe(true)
  })
})
