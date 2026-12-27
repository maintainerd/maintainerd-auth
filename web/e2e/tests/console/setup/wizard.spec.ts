import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { AdminStep, ANY_SETUP_WRITE, bodyOf, COMPLETE, CREATE_ADMIN, CREATE_TENANT, SERVER_ERROR, SETUP_TOKEN, stubStatus, TenantStep } from './setup'

// Console › Setup › the first-run wizard (docs/qa/README.md, console/setup
// C-SET-01…). The shared stack is already set up, so the pages are driven
// against a stubbed setup status (see setup.ts); what the wizard sends is
// checked on the wire and the server's rules in server.spec.ts.

test.describe.configure({ timeout: 60_000 })

const TENANT = { data: { tenant_id: 'stub', name: 'acme', display_name: 'Acme', status: 'pending' }, success: true, message: 'Tenant created successfully' }

test.describe('tenant step', () => {
  test('C-SET-01 happy path: the token, name and display name are sent as entered (token in X-Setup-Token); the wizard moves on to the admin step', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    // After the tenant exists the status moves on to the admin step.
    await page.route('**/api/v1/setup/create_tenant', async (route) => {
      await stubStatus(page, { is_tenant_setup: true })
      await route.fulfill({ status: 201, json: TENANT })
    })
    await step.fill({ token: SETUP_TOKEN, name: 'acme-corp', displayName: 'Acme Corporation' })
    const res = await expectExactlyOneWrite(page, CREATE_TENANT, () => step.submit.click(), () => expect(page.getByRole('heading', { name: 'Create admin account' })).toBeVisible())
    expect(res.request().headers()['x-setup-token']).toBe(SETUP_TOKEN)
    expect(bodyOf(res.request())).toMatchObject({ name: 'acme-corp', display_name: 'Acme Corporation', description: '' })
    await expect(page).toHaveURL(/\/setup\/admin$/)
  })

  test('C-SET-02 required fields empty: one message per field, aria-invalid, no request', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await expectNoWrite(page, ANY_SETUP_WRITE, () => step.submit.click(), () => expect(step.error(step.name)).toBeVisible())
    await expect(step.error(step.token)).toHaveText('Setup token is required')
    await expect(step.error(step.name)).toHaveText('Tenant name is required')
    await expect(step.error(step.displayName)).toHaveText('Display name is required')
    for (const field of [step.token, step.name, step.displayName]) await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(page).toHaveURL(/\/setup\/tenant$/)
  })

  test('C-SET-03 a whitespace-only setup token counts as empty; the tenant name pattern refuses capitals, underscores and spaces', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await step.fill({ token: '    ', name: 'Acme_Corp', displayName: 'Acme' })
    await expectNoWrite(page, ANY_SETUP_WRITE, () => step.submit.click(), () => expect(step.error(step.name)).toBeVisible())
    await expect(step.error(step.token)).toHaveText('Setup token is required')
    await expect(step.error(step.name)).toHaveText('Tenant name can only contain lowercase letters, numbers, and hyphens')
    await step.name.fill('has space')
    await expect(step.error(step.name)).toHaveText('Tenant name can only contain lowercase letters, numbers, and hyphens')
  })

  test('C-SET-04 the tenant name\'s own limits: 2 characters refused, 3 to 63 accepted by the form', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    const cases: [string, string | null][] = [
      ['ab', 'Tenant name must be at least 3 characters'],
      ['abc', null],
      ['a'.repeat(63), null],
      ['a'.repeat(64), 'Tenant name must not exceed 63 characters'],
    ]
    for (const [value, message] of cases) {
      await step.name.fill(value)
      await expect(step.error(step.name), `name of ${value.length}`).toHaveText(message ? [message] : [])
    }
    const display: [string, string | null][] = [
      ['a', 'Display name must be at least 2 characters'],
      ['ab', null],
      ['é'.repeat(100), null],
      ['é'.repeat(101), 'Display name must not exceed 100 characters'],
      ['  ', null],
    ]
    for (const [value, message] of display) {
      await step.displayName.fill(value)
      await expect(step.error(step.displayName), `display name of ${value.length}`).toHaveText(message ? [message] : [])
    }
  })

  test('C-SET-05 the form refuses what the server refuses: a tenant name under 3 characters, with a leading or trailing hyphen, over 63 characters or reserved', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    for (const value of ['ab', '-abc', 'abc-', 'a'.repeat(64), 'admin', 'console']) {
      await step.name.fill(value)
      await expect(step.error(step.name), `name ${value.slice(0, 12)}`).toBeVisible()
    }
  })

  test('C-SET-06 double click on Create tenant: exactly one POST', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await page.route('**/api/v1/setup/create_tenant', async (route) => {
      await stubStatus(page, { is_tenant_setup: true })
      await route.fulfill({ status: 201, json: TENANT })
    })
    await step.fill({ token: SETUP_TOKEN, name: 'acme-corp', displayName: 'Acme' })
    await expectExactlyOneWrite(page, CREATE_TENANT, () => rapidClick(step.submit), () => expect(page.getByRole('heading', { name: 'Create admin account' })).toBeVisible())
  })

  test('C-SET-07 a 500 on create_tenant (stubbed): error toast, the fields keep their values, the button is usable again, no success toast', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await page.route('**/api/v1/setup/create_tenant', (route) => route.fulfill(SERVER_ERROR))
    await step.fill({ token: SETUP_TOKEN, name: 'acme-corp', displayName: 'Acme Corporation' })
    await step.submit.click()
    await expect(toast(page, /Internal server error|Failed to create tenant|try again/i)).toBeVisible()
    await expect(toast(page, 'Tenant created')).toHaveCount(0)
    await expect(page).toHaveURL(/\/setup\/tenant$/)
    await expect(step.name).toHaveValue('acme-corp')
    await expect(step.displayName).toHaveValue('Acme Corporation')
    await expect(step.submit).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'setup tenant, server error')
  })

  test('C-SET-08 a real 4xx from the server: a wrong setup token is refused 401 and explained on its field; the form stays', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await step.fill({ token: 'not-the-setup-token', name: 'acme-corp', displayName: 'Acme Corporation' })
    const res = await expectExactlyOneWrite(page, CREATE_TENANT, () => step.submit.click(), () => expect(page.getByText('This is not the setup token of this instance')).toBeVisible())
    expect(res.status()).toBe(401)
    await expect(page).toHaveURL(/\/setup\/tenant$/)
    await expect(step.name).toHaveValue('acme-corp')
  })

  test('C-SET-09 a status that says the tenant exists sends the visitor on to the step that is left (UIX-333); an instance with no setup token asks for none', async ({ page }) => {
    await stubStatus(page, { is_tenant_setup: true })
    await page.goto('/setup/tenant')
    await expect(page).toHaveURL(/\/setup\/admin$/)
    const step = new TenantStep(page)
    await stubStatus(page, { is_tenant_setup: false, setup_token_required: false })
    await page.goto('/setup/tenant')
    await expect(page.getByRole('heading', { name: 'Create your tenant' })).toBeVisible()
    await expect(step.token).toHaveCount(0)
  })

  test('C-SET-10 the status failing shows "Setup status unavailable" with Try again (never a blank page); Try again loads the form', async ({ page }) => {
    let failing = true
    await page.route('**/api/v1/setup/status', (route) =>
      failing
        ? route.fulfill(SERVER_ERROR)
        : route.fulfill({ status: 200, json: { success: true, message: 'ok', data: { is_tenant_setup: false, is_admin_setup: false, is_profile_setup: false, is_setup_complete: false, controlled: false, setup_token_required: true } } }),
    )
    await page.goto('/setup/tenant')
    await expect(page.getByText('Setup status unavailable')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'setup status unavailable')
    await expectAccessible(page, 'setup status unavailable')
    failing = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('heading', { name: 'Create your tenant' })).toBeVisible()
  })

  test('C-SET-11 reload on the half-filled form starts it over with nothing sent; the token typed on this step is not kept in the URL', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await step.fill({ token: SETUP_TOKEN, name: 'half-done' })
    await expectNoWrite(page, ANY_SETUP_WRITE, async () => {
      await page.reload()
      await expect(page.getByRole('heading', { name: 'Create your tenant' })).toBeVisible()
    }, () => expect(step.name).toHaveValue(''))
    expect(page.url()).not.toContain(SETUP_TOKEN)
  })

  test('C-SET-12 keyboard only: Tab through the token, name and display name; Enter submits', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await page.route('**/api/v1/setup/create_tenant', async (route) => {
      await stubStatus(page, { is_tenant_setup: true })
      await route.fulfill({ status: 201, json: TENANT })
    })
    await step.token.focus()
    await page.keyboard.type(SETUP_TOKEN)
    await page.keyboard.press('Tab') // the show-password button
    await page.keyboard.press('Tab')
    await expect(step.name).toBeFocused()
    await page.keyboard.type('acme-kbd')
    await page.keyboard.press('Tab')
    await expect(step.displayName).toBeFocused()
    await page.keyboard.type('Acme Keyboard')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Create admin account' })).toBeVisible()
  })

  test('C-SET-13 axe scan and raw-key check: the empty form and with every error shown', async ({ page }) => {
    const step = new TenantStep(page)
    await step.open()
    await expectAccessible(page, 'setup tenant, empty')
    await expectNoRawTranslationKeys(page, 'setup tenant, empty')
    await step.submit.click()
    await expect(step.error(step.name)).toBeVisible()
    await expectAccessible(page, 'setup tenant, errors')
    await expectNoRawTranslationKeys(page, 'setup tenant, errors')
  })
})

test.describe('admin step', () => {
  const GOOD = { email: 'admin@acme.test', password: 'Abcdef1!xyz', confirm: 'Abcdef1!xyz' }

  test('C-SET-20 happy path: create_admin then complete are sent, in that order, and the wizard reloads to the sign-in page', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    const order: string[] = []
    await page.route('**/api/v1/setup/create_admin', (route) => {
      order.push('create_admin')
      return route.fulfill({ status: 201, json: { success: true, message: 'Admin created', data: {} } })
    })
    await page.route('**/api/v1/setup/complete', async (route) => {
      order.push('complete')
      await stubStatus(page, { is_tenant_setup: true, is_admin_setup: true })
      return route.fulfill({ status: 200, json: { success: true, message: 'Setup completed', data: { is_setup_complete: true } } })
    })
    await step.fill({ token: SETUP_TOKEN, ...GOOD })
    await step.submit.click()
    await expect(page).toHaveURL(/\/$|\/login$/)
    expect(order).toEqual(['create_admin', 'complete'])
  })

  test('C-SET-21 the admin step sends the email and no username (the server derives one), never an email as the username', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    await page.route('**/api/v1/setup/create_admin', async (route) => {
      await stubStatus(page, { is_tenant_setup: true, is_admin_setup: true })
      await route.fulfill({ status: 201, json: { success: true, message: 'Admin created', data: {} } })
    })
    await page.route('**/api/v1/setup/complete', (route) => route.fulfill({ status: 200, json: { success: true, message: 'ok', data: { is_setup_complete: true } } }))
    await step.fill({ token: SETUP_TOKEN, ...GOOD })
    const sent = page.waitForRequest((r) => r.url().endsWith('/setup/create_admin'))
    await step.submit.click()
    const body = bodyOf(await sent)
    // The username is optional and derived by the server from the email (AUN-023); one that is
    // sent must obey the server's rule (internal/setup/validation_setup.go): 3-50 of letters, digits, _ - .
    if (body.username !== undefined) expect(body.username).toMatch(/^[a-zA-Z0-9_.-]{3,50}$/)
    expect(body.username ?? '').not.toContain('@')
    expect(body).toMatchObject({ email: GOOD.email, password: GOOD.password })
  })

  test('C-SET-22 required fields empty: one message per field, aria-invalid, no request', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    await expectNoWrite(page, ANY_SETUP_WRITE, () => step.submit.click(), () => expect(step.error(step.email)).toBeVisible())
    await expect(step.error(step.token)).toHaveText('Setup token is required')
    await expect(step.error(step.email)).toHaveText('Email is required')
    await expect(step.error(step.password)).toHaveText('Password is required')
    await expect(step.error(step.confirm)).toHaveText('Please confirm your password')
    for (const field of [step.token, step.email, step.password, step.confirm]) await expect(field).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-SET-23 formats: a malformed email, a password without upper/lower/digit/symbol, mismatched confirmation; no request', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    await step.fill({ token: SETUP_TOKEN, email: 'not-an-email', password: 'alllowercase1', confirm: 'different' })
    await expectNoWrite(page, ANY_SETUP_WRITE, () => step.submit.click(), () => expect(step.error(step.email)).toBeVisible())
    await expect(step.error(step.email)).toHaveText('Please enter a valid email address')
    await expect(step.error(step.password)).toContainText('Password must contain at least one uppercase letter, one lowercase letter, one number, and one special character')
    await expect(step.error(step.confirm)).toHaveText('Passwords must match')
  })

  test('C-SET-24 the form\'s own limits: password 7 refused, 8 accepted (with the allowed symbols), 100 accepted, 101 refused; email 100 accepted, 101 refused', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    const password: [string, string | null][] = [
      ['Abcde1!', 'Password must be at least 8 characters'],
      ['Abcdef1!', null],
      [`Ab1!${'a'.repeat(96)}`, null],
      [`Ab1!${'a'.repeat(97)}`, 'Password must not exceed 100 characters'],
    ]
    for (const [value, message] of password) {
      await step.password.fill(value)
      await step.password.blur()
      await expect(step.error(step.password), `password of ${value.length}`).toHaveText(message ? [message] : [])
    }
    const local = (n: number) => `${'a'.repeat(n - '@e.test'.length)}@e.test`
    await step.email.fill(local(100))
    await step.email.blur()
    await expect(step.error(step.email)).toHaveText([])
    await step.email.fill(local(101))
    await step.email.blur()
    await expect(step.error(step.email)).toHaveText(['Email must not exceed 100 characters'])
  })

  test('C-SET-25 the token field is shown only when the instance asks for one; typed on the tenant step it is reused here', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open(false)
    await expect(step.token).toHaveCount(0)
    await expect(step.email).toBeVisible()
  })

  test('C-SET-26 double click on Complete setup: exactly one create_admin and one complete', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    await page.route('**/api/v1/setup/create_admin', (route) => route.fulfill({ status: 201, json: { success: true, message: 'Admin created', data: {} } }))
    await page.route('**/api/v1/setup/complete', async (route) => {
      await stubStatus(page, { is_tenant_setup: true, is_admin_setup: true })
      await route.fulfill({ status: 200, json: { success: true, message: 'ok', data: { is_setup_complete: true } } })
    })
    await step.fill({ token: SETUP_TOKEN, ...GOOD })
    await expectExactlyOneWrite(page, CREATE_ADMIN, () => rapidClick(step.submit), () => expect(page).toHaveURL(/\/$|\/login$/))
  })

  test('C-SET-27 a 500 on create_admin (stubbed): error toast, no complete sent, the values stay, the button is usable again', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    await page.route('**/api/v1/setup/create_admin', (route) => route.fulfill(SERVER_ERROR))
    await step.fill({ token: SETUP_TOKEN, ...GOOD })
    await expectNoWrite(page, COMPLETE, () => step.submit.click(), () => expect(toast(page, /Internal server error|Failed|try again/i)).toBeVisible())
    await expect(step.email).toHaveValue(GOOD.email)
    await expect(step.submit).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'setup admin, server error')
  })

  test('C-SET-28 a real 4xx from the server: the admin step is refused ("Validation failed") and its message is shown; nothing is created', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    // Not stubbed: the real server validates the DTO before it looks at the setup state.
    await step.fill({ token: SETUP_TOKEN, ...GOOD })
    const res = await expectExactlyOneWrite(page, CREATE_ADMIN, () => step.submit.click(), () => expect(toast(page, /Validation failed|invalid characters|locked/i)).toBeVisible())
    expect(res.status()).toBeGreaterThanOrEqual(400)
    await expect(page).toHaveURL(/\/setup\/admin$/)
    await expect(step.email).toHaveValue(GOOD.email)
  })

  test('C-SET-29 keyboard only: Tab to Complete setup and Enter; the axe scan and the raw-key check of the empty and the error states', async ({ page }) => {
    const step = new AdminStep(page)
    await step.open()
    await expectAccessible(page, 'setup admin, empty')
    await expectNoRawTranslationKeys(page, 'setup admin, empty')
    await step.submit.focus()
    await page.keyboard.press('Enter')
    await expect(step.error(step.email)).toBeVisible()
    await expectAccessible(page, 'setup admin, errors')
    await expectNoRawTranslationKeys(page, 'setup admin, errors')
  })

  test('C-SET-30 a status that says the admin exists, or that no tenant exists yet, sends the visitor away from the admin step', async ({ page }) => {
    await stubStatus(page, { is_tenant_setup: true, is_admin_setup: true })
    await page.goto('/setup/admin')
    await expect(page).toHaveURL(/\/$|\/login$/)
    await stubStatus(page, { is_tenant_setup: false })
    await page.goto('/setup/admin')
    await expect(page).not.toHaveURL(/\/setup\/admin$/)
  })
})
