import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast, uniqueName, uniquePhone } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { STRONG_PASSWORD, UserForm } from './users'

// Console › Users › create (docs/qa/README.md, console/users C-USR-01…16).

const CREATE = { method: 'POST', path: '/api/v1/users' } as const

test.describe('create user', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-01 happy path: every field, saved as entered', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-new')
    const phone = uniquePhone()
    await form.fill({ username, email: `${username}@e2e.test`, phone: phone.national, password: STRONG_PASSWORD })
    await form.chooseStatus('Pending')
    await form.addMetadata('department', 'qa')
    await form.create.click()

    await expect(toast(page, 'User created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/users(\?|$)/)
    const [saved] = await operator.findUsers(username)
    expect(saved).toMatchObject({ username, email: `${username}@e2e.test`, status: 'pending', metadata: { department: 'qa' } })
    expect(saved.phone?.replace(/\D/g, '')).toBe(phone.e164.slice(1))
    await page.getByRole('textbox', { name: /Search users/ }).fill(username)
    await expect(page.getByRole('row').filter({ hasText: username })).toContainText(/pending/i)
  })

  test('C-USR-17 the phone is stored in E.164, whatever the form displays', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-e164')
    const phone = uniquePhone()
    await form.fill({ username, email: `${username}@e2e.test`, phone: phone.national, password: STRONG_PASSWORD })
    await form.create.click()
    await expect(toast(page, 'User created successfully')).toBeVisible()
    const [saved] = await operator.findUsers(username)
    expect(saved.phone).toBe(phone.e164)
  })

  test('C-USR-18 a metadata key typed with capitals keeps every letter', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-meta')
    await form.fill({ username, email: `${username}@e2e.test`, password: STRONG_PASSWORD })
    await form.addMetadata('Department', 'qa')
    await expect(page.getByRole('textbox', { name: 'Metadata key' })).toHaveValue('department')
    await form.create.click()
    await expect(toast(page, 'User created successfully')).toBeVisible()
    const [saved] = await operator.findUsers(username)
    expect(saved.metadata).toEqual({ department: 'qa' })
  })

  test('C-USR-02 required fields empty: inline errors, summary, no request', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Username')).toHaveText('Username is required')
    await expect(form.error('Email')).toHaveText('Email is required')
    await expect(form.error('Password')).toHaveText('Password is required')
    await expect(form.summary).toContainText('3 fields need attention')
    await expect(form.username).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-USR-03 invalid formats: username, email, phone, weak password', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    // The seeded tenant's policy is length-only (12–128): the checklist under the field lists it.
    await form.fill({ username: 'has@sign', email: 'not-an-email', phone: '12', password: 'Short-1!' })
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Username')).toHaveText('Use letters, numbers and . _ - + ! # $ ^ ~, or the user\'s email address')
    await expect(form.error('Email')).toHaveText('Invalid email address')
    await expect(form.error('Phone')).toHaveText('Invalid phone number format')
    await expect(form.error('Password')).toHaveText(/Password must be at least \d+ characters/)
    await expect(form.summary).toContainText('4 fields need attention')
  })

  test('C-USR-03b the username may be the user\'s own email, never somebody else\'s (IDP-051)', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const email = `${uniqueName('qa-own')}@e2e.test`
    await form.fill({ username: email, email: `other-${email}`, password: STRONG_PASSWORD })
    await form.create.click()
    await expect(form.error('Username')).toHaveText('A username that is an email address must be the user\'s own email')
    await form.email.fill(email)
    await form.create.click()
    await expect(page).toHaveURL(/\/users(\?|$)/)
  })

  test('C-USR-04 boundaries: username 2/3/50/51, unicode, whitespace-only; email 255', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const cases: [string, string | null][] = [
      ['ab', 'Username must be at least 3 characters'],
      ['abc', null],
      ['a'.repeat(50), null],
      ['a'.repeat(51), 'Username must not exceed 50 characters'],
      ['józef', 'Use letters, numbers and . _ - + ! # $ ^ ~, or the user\'s email address'],
      ['   ', 'Use letters, numbers and . _ - + ! # $ ^ ~, or the user\'s email address'],
      [' padded ', 'Use letters, numbers and . _ - + ! # $ ^ ~, or the user\'s email address'],
    ]
    for (const [value, message] of cases) {
      await form.username.fill(value)
      await form.username.blur()
      await expect(form.error('Username'), `username ${JSON.stringify(value)}`).toHaveText(message ? [message] : [])
    }
    // 254 is the RFC 5321 path limit: 255 characters are refused.
    await form.email.fill(`${'e'.repeat(255 - '@e2e.test'.length)}@e2e.test`)
    await form.email.blur()
    await expect(form.error('Email')).toHaveText(/must not exceed 254 characters|Invalid email address/)
    await form.email.fill(`${'e'.repeat(64)}@e2e.test`)
    await form.email.blur()
    await expect(form.error('Email')).toHaveCount(0)
  })

  test('C-USR-05 boundaries saved by the server: 3 and 50 character usernames', async ({ page, operator }) => {
    const form = new UserForm(page)
    for (const username of [uniqueName('q').slice(0, 3), `qa-max-${uniqueName('x')}`.padEnd(50, 'z')]) {
      await form.openCreate()
      await form.fill({ username, email: `${uniqueName('qa-b')}@e2e.test`, password: STRONG_PASSWORD })
      await form.create.click()
      await expect(toast(page, 'User created successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/users(\?|$)/)
      expect((await operator.findUsers(username)).map((u) => u.username)).toContain(username)
    }
  })

  test('C-USR-06 password boundaries follow the tenant policy (min-1, min, max, max+1)', async ({ page, operator }) => {
    const tenant = await operator.api<{ password_config?: { min_length?: number; max_length?: number } }>('GET', '/api/v1/tenant?domain=console.e2e.localhost')
    const min = tenant.password_config?.min_length ?? 8
    const max = tenant.password_config?.max_length ?? 128
    const form = new UserForm(page)
    await form.openCreate()
    const make = (n: number) => `Aa1!${'x'.repeat(n - 4)}`
    const cases: [number, RegExp | null][] = [
      [min - 1, new RegExp(`at least ${min} characters`)],
      [min, null],
      [max, null],
      [max + 1, new RegExp(`not exceed ${max} characters`)],
    ]
    for (const [length, message] of cases) {
      await form.password.fill(make(length))
      await form.password.blur()
      await expect(form.error('Password'), `password of ${length}`).toHaveText(message ? [message] : [])
    }
  })

  test('C-USR-07 duplicate username: refused on the field, nothing created', async ({ page, operator, seedUser }) => {
    const existing = await seedUser()
    const form = new UserForm(page)
    await form.openCreate()
    await form.fill({ username: existing.username, email: `${uniqueName('qa-dup')}@e2e.test`, password: STRONG_PASSWORD })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Username')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Username')).toContainText(/already|exists|taken/i)
    await expect(page).toHaveURL(/\/users\/create$/)
    expect(await operator.findUsers(existing.username)).toHaveLength(1)
  })

  test('C-USR-08 duplicate email: refused on the field', async ({ page, seedUser }) => {
    const existing = await seedUser()
    const form = new UserForm(page)
    await form.openCreate()
    await form.fill({ username: uniqueName('qa-dupmail'), email: existing.email, password: STRONG_PASSWORD })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Email')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Email')).toContainText(/already|exists|taken|in use/i)
  })

  test('C-USR-09 duplicate username in another case is refused (usernames are case-insensitive)', async ({ page, operator, seedUser }) => {
    const existing = await seedUser({ label: 'qa-case' })
    const form = new UserForm(page)
    await form.openCreate()
    await form.fill({ username: existing.username.toUpperCase(), email: `${uniqueName('qa-case')}@e2e.test`, password: STRONG_PASSWORD })
    await form.create.click()
    await expect(form.error('Username')).toBeVisible()
    expect((await operator.findUsers(existing.username)).map((u) => u.username.toLowerCase())).toEqual([existing.username])
  })

  test('C-USR-10 double submit: one POST, one user', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-dbl')
    await form.fill({ username, email: `${username}@e2e.test`, password: STRONG_PASSWORD })
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'User created successfully')).toBeVisible())
    expect(await operator.findUsers(username)).toHaveLength(1)
  })

  test('C-USR-11 server error: the message is shown, the form keeps its values', async ({ page }) => {
    await page.route('**/api/v1/users', (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({ status: 500, json: { success: false, error: 'Internal server error' } })
        : route.fallback(),
    )
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-500')
    await form.fill({ username, email: `${username}@e2e.test`, password: STRONG_PASSWORD })
    await form.create.click()
    await expect(toast(page, /Internal server error|went wrong|try again/i)).toBeVisible()
    await expect(page).toHaveURL(/\/users\/create$/)
    await expect(form.username).toHaveValue(username)
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'create form after a 500')
  })

  test('C-USR-12 a password the server refuses (breached list) is reported on the field', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-weak')
    // Passes every client rule; on every breached-password list.
    await form.fill({ username, email: `${username}@e2e.test`, password: 'P@ssw0rd1234!' })
    await form.create.click()
    await expect(form.error('Password')).toBeVisible()
    await expect(page).toHaveURL(/\/users\/create$/)
  })

  test('C-USR-13 refresh mid-form: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-reload')
    await form.fill({ username, email: `${username}@e2e.test` })
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.username).toHaveValue('')
    expect(await operator.findUsers(username)).toHaveLength(0)
  })

  test('C-USR-14 back mid-form: "Discard changes?" keeps or drops the edit; back after create does not resubmit', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-back')
    await form.fill({ username })
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.username).toHaveValue(username)
    await page.getByRole('button', { name: 'Back to Users' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/users(\?|$)/)

    await form.openCreate()
    await form.fill({ username, email: `${username}@e2e.test`, password: STRONG_PASSWORD })
    await form.create.click()
    await expect(toast(page, 'User created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(form.username).toHaveValue(''))
    expect(await operator.findUsers(username)).toHaveLength(1)
  })

  test('C-USR-15 keyboard only: fill and submit the form without a pointer', async ({ page, operator }) => {
    const form = new UserForm(page)
    await form.openCreate()
    const username = uniqueName('qa-kbd')
    await form.username.focus()
    await page.keyboard.type(username)
    await page.keyboard.press('Tab')
    await expect(form.email).toBeFocused()
    await page.keyboard.type(`${username}@e2e.test`)
    // Country picker, phone number, status, password: Tab reaches each in order.
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(form.phone).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.password).toBeFocused()
    await page.keyboard.type(STRONG_PASSWORD)
    await page.keyboard.press('Enter')
    await expect(toast(page, 'User created successfully')).toBeVisible()
    const [saved] = await operator.findUsers(username)
    expect(saved.status).toBe('active')
  })

  test('C-USR-19 keyboard only: choosing a status keeps focus on the field, so Tab goes on to Password', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    await form.status.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(form.status).toHaveText('Inactive')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.password).toBeFocused()
  })

  test('C-USR-16 axe scan and raw-key check: empty form, then with every error shown', async ({ page }) => {
    const form = new UserForm(page)
    await form.openCreate()
    await expectAccessible(page, '/users/create')
    await expectNoRawTranslationKeys(page, '/users/create')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/users/create with errors')
    await expectNoRawTranslationKeys(page, '/users/create with errors')
  })
})
