import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { CREATE, findTenants, nameOf, SERVER_ERROR, SERVER_ERROR_TEXT, TenantForm } from './tenants'

// Console › Tenants › create form (docs/qa/README.md, console/tenants C-TEN-01…).

test.describe.configure({ timeout: 90_000 })

test.describe('create tenant', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TEN-01 happy path: name, display name and description saved as entered; the new tenant is listed', async ({ page, operator }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-new')
    await form.fill({ name, displayName: `QA ${name} ✓ Ünïcode`, description: 'Created by the QA suite' })
    await form.create.click()

    await expect(toast(page, 'Tenant created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
    const [created] = await findTenants(operator, name)
    expect(created).toMatchObject({ name, display_name: `QA ${name} ✓ Ünïcode`, description: 'Created by the QA suite', is_system: false })
    await page.getByRole('textbox', { name: /Search tenants/ }).fill(name)
    await expect(page.getByRole('row').filter({ hasText: name })).toHaveCount(1)
  })

  test('C-TEN-02 the Status chosen on the create form is the status the tenant gets', async ({ page, operator }) => {
    knownBug('UIX-245', 'the create form offers a Status the server ignores: every tenant is created pending')
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-stat')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Status chosen on create' })
    await form.chooseStatus('Inactive')
    await form.create.click()
    await expect(toast(page, 'Tenant created successfully')).toBeVisible()
    const [created] = await findTenants(operator, name)
    expect(created.status).toBe('inactive')
  })

  test('C-TEN-03 required fields empty: one error per field, summary, aria-invalid, no request', async ({ page }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Tenant Name')).toHaveText('Tenant name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.error('Description')).toHaveText('Description is required')
    await expect(form.summary).toContainText(/3 fields need attention/)
    for (const field of [form.name, form.displayName, form.description]) await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(page).toHaveURL(/\/tenants\/create$/)
  })

  test('C-TEN-04 the name field only lets slug characters in, lowercased; the pattern and reserved rules refuse the rest', async ({ page }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    await form.name.pressSequentially('Has Space_!')
    await expect(form.name).toHaveValue('hasspace')
    const refused: [string, string][] = [
      ['-leading', 'Tenant name must start and end with a letter or number'],
      ['trailing-', 'Tenant name must start and end with a letter or number'],
      ['admin', 'This tenant name is reserved by the platform. Choose a different name.'],
      ['control-api', 'This tenant name is reserved by the platform. Choose a different name.'],
    ]
    for (const [value, message] of refused) {
      await form.name.fill('')
      await form.name.pressSequentially(value)
      await form.name.blur()
      await expect(form.error('Tenant Name'), `name ${value}`).toContainText(message)
    }
  })

  test('C-TEN-05 boundaries: name 2/3/63/64, unicode and whitespace-only; display name 255/256; description 7/8/200/201', async ({ page }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name: [string, string | null][] = [
      ['ab', 'Tenant name must be at least 3 characters'],
      ['abc', null],
      ['a'.repeat(63), null],
      ['a'.repeat(64), 'Tenant name must not exceed 63 characters'],
    ]
    for (const [value, message] of name) {
      await form.name.fill(value)
      await form.name.blur()
      await expect(form.error('Tenant Name'), `name of ${value.length}`).toHaveText(message ? [message] : [])
    }
    // Unicode, whitespace and spaces never reach the value: the field drops them.
    for (const value of ['józef', '   ', ' padded ']) {
      await form.name.fill('')
      await form.name.pressSequentially(value)
      await expect(form.name, JSON.stringify(value)).toHaveValue(value.replace(/[^a-z0-9-]/g, ''))
    }
    const display: [string, string | null][] = [
      ['d'.repeat(255), null],
      ['d'.repeat(256), 'Display name must not exceed 255 characters'],
      // 255 two-byte characters are within the limit: it counts characters, not bytes.
      ['é'.repeat(255), null],
      ['é'.repeat(256), 'Display name must not exceed 255 characters'],
    ]
    for (const [value, message] of display) {
      await form.displayName.fill(value)
      await form.displayName.blur()
      await expect(form.error('Display Name'), `display name of ${value.length}`).toHaveText(message ? [message] : [])
    }
    const description: [string, string | null][] = [
      ['d'.repeat(7), 'Description must be at least 8 characters'],
      ['d'.repeat(8), null],
      ['d'.repeat(200), null],
      ['d'.repeat(201), 'Description must not exceed 200 characters'],
      ['       ', 'Description must be at least 8 characters'],
    ]
    for (const [value, message] of description) {
      await form.description.fill(value)
      await form.description.blur()
      await expect(form.error('Description'), `description ${JSON.stringify(value.slice(0, 12))}`).toHaveText(message ? [message] : [])
    }
  })

  test('C-TEN-06 boundaries saved by the server: 3 and 63 character names, 255 character display name, 8 and 200 character descriptions', async ({ page, operator }) => {
    const form = new TenantForm(page)
    const cases = [
      { name: nameOf(3), displayName: 'é'.repeat(255), description: 'd'.repeat(8) },
      { name: nameOf(63), displayName: 'd', description: 'd'.repeat(200) },
    ]
    for (const c of cases) {
      await form.openCreate()
      await form.fill(c)
      await form.create.click()
      await expect(toast(page, 'Tenant created successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/tenants(\?|$)/)
      const [saved] = await findTenants(operator, c.name)
      expect(saved, c.name).toMatchObject({ display_name: c.displayName, description: c.description })
    }
  })

  test('C-TEN-19 a 200 character description of multi-byte characters is saved', async ({ page, operator }) => {
    knownBug('IAM-040', 'the server counts the description in bytes, so 200 characters of ü are refused')
    const form = new TenantForm(page)
    const name = nameOf(12)
    await form.openCreate()
    await form.fill({ name, displayName: 'Multi-byte description', description: 'ü'.repeat(200) })
    await form.create.click()
    await expect(toast(page, 'Tenant created successfully')).toBeVisible()
    expect((await findTenants(operator, name))[0].description).toBe('ü'.repeat(200))
  })

  test('C-TEN-07 the server enforces the same limits as the form (crafted requests)', async ({ operator }) => {
    const ok = { description: 'Crafted request body', status: 'active' }
    const bad: Record<string, unknown>[] = [
      { ...ok, name: 'ab' },
      { ...ok, name: 'a'.repeat(64) },
      { ...ok, name: 'Has-Capitals' },
      { ...ok, name: 'has space' },
      { ...ok, name: 'józef' },
      { ...ok, name: '-leading' },
      { ...ok, name: 'trailing-' },
      { ...ok, name: 'admin' },
      { ...ok, name: 'system' },
      { ...ok, name: nameOf(10), description: 'short' },
      { ...ok, name: nameOf(10), description: 'd'.repeat(201) },
      { ...ok, name: nameOf(10), description: '' },
      { ...ok, name: nameOf(10), status: 'deleted' },
    ]
    for (const body of bad) {
      expect((await operator.raw('POST', '/api/v1/tenants', body)).status(), JSON.stringify(body).slice(0, 90)).toBe(400)
    }
  })

  test('C-TEN-08 a display name past the 255 column is refused by the server, not stored cut or answered 500', async ({ operator }) => {
    knownBug('TEN-029', 'a tenant display name over 255 characters is answered 500: the DTO has no length rule')
    const res = await operator.raw('POST', '/api/v1/tenants', {
      name: nameOf(12),
      display_name: 'd'.repeat(256),
      description: 'Display name too long',
      status: 'active',
    })
    expect(res.status()).toBe(400)
  })

  test('C-TEN-09 duplicate name: refused on the field, one POST answers 409, nothing created', async ({ page, operator }) => {
    const existing = await operator.tenant('qa-dup')
    const form = new TenantForm(page)
    await form.openCreate()
    await form.fill({ name: existing.name, displayName: `Again ${existing.name}`, description: 'A second tenant, same name' })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Tenant Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Tenant Name')).toContainText('already taken')
    await expect(page).toHaveURL(/\/tenants\/create$/)
    expect(await findTenants(operator, existing.name)).toHaveLength(1)
  })

  test('C-TEN-10 a reserved name typed past the form is refused by the server on the Name field', async ({ page, operator }) => {
    // Reaching the server with a reserved slug takes a request the form never
    // sends: the form blocks it first. The server answer is shown on the API.
    const res = await operator.raw('POST', '/api/v1/tenants', { name: 'console', description: 'Reserved name attempt', status: 'active' })
    expect(res.status()).toBe(400)
    expect(JSON.stringify(await res.json())).toMatch(/reserved/i)
    const form = new TenantForm(page)
    await form.openCreate()
    await form.name.fill('console')
    await form.name.blur()
    await expect(form.error('Tenant Name')).toContainText('reserved')
  })

  test('C-TEN-11 a name released by a deleted tenant stays reserved for it: refused on the Name field', async ({ page, operator }) => {
    const gone = await operator.tenant('qa-gone')
    await operator.api('DELETE', `/api/v1/tenants/${gone.id}`, { confirm_name: gone.name })
    const form = new TenantForm(page)
    await form.openCreate()
    await form.fill({ name: gone.name, displayName: 'Taking a released name', description: 'Reuse of a deleted name' })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Tenant Name')).toBeVisible())
    expect(res.status()).toBe(409)
    expect(await findTenants(operator, gone.name)).toHaveLength(0)
  })

  test('C-TEN-12 double click on Create Tenant: exactly one POST, one tenant', async ({ page, operator }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-twice')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Double click on create' })
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(page).toHaveURL(/\/tenants(\?|$)/))
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-13 POST answers 500 (stubbed): error toast, the form keeps its values and is usable again', async ({ page, operator }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-500')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Server error on create' })
    await page.route('**/api/v1/tenants', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Tenant created successfully')).toHaveCount(0)
    await expect(page).toHaveURL(/\/tenants\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.description).toHaveValue('Server error on create')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'create tenant, server error')
    expect(await findTenants(operator, name)).toHaveLength(0)
  })

  test('C-TEN-14 reload with a half-filled form prompts first; the reloaded form is empty and nothing was created', async ({ page, operator }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-reload')
    await form.fill({ name, description: 'Half way through' })
    const dialog = page.waitForEvent('dialog')
    const reloaded = page.reload({ waitUntil: 'commit' }).catch(() => undefined)
    const prompt = await dialog
    expect(prompt.type()).toBe('beforeunload')
    await prompt.accept()
    await reloaded
    await expect(form.name).toHaveValue('')
    await expect(form.description).toHaveValue('')
    expect(await findTenants(operator, name)).toHaveLength(0)
  })

  test('C-TEN-15 Cancel with edits asks first: Keep editing keeps them, Discard changes leaves; a clean form leaves without asking', async ({ page }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    await form.cancel.click()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
    await form.openCreate()
    await form.fill({ name: uniqueName('qa-dirty') })
    await form.cancel.click()
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog.getByText('Discard changes?')).toBeVisible()
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(dialog).toBeHidden()
    await expect(form.name).not.toHaveValue('')
    await form.cancel.click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
  })

  test('C-TEN-16 after a successful create, browser Back sends no POST and leaves one tenant', async ({ page, operator }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-back')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Create, then Back' })
    await form.create.click()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
    // Whether Back then shows an empty form or the submitted values varies from run to run (the UIX-239
    // class); what must hold every time is that Back writes nothing.
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(form.create).toBeVisible())
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-17 keyboard only: Tab through name, display name, description and status; Enter creates the tenant', async ({ page, operator }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    const name = uniqueName('qa-kbd')
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.type(`QA ${name}`)
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.type('Created with the keyboard only')
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Enter') // opens the select
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(form.status).toBeFocused()
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Tenant created successfully')).toBeVisible()
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-18 axe scan and raw-key check: the empty form, every error shown, the discard dialog', async ({ page }) => {
    const form = new TenantForm(page)
    await form.openCreate()
    await expectAccessible(page, 'create tenant, empty')
    await expectNoRawTranslationKeys(page, 'create tenant, empty')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, 'create tenant, errors')
    await expectNoRawTranslationKeys(page, 'create tenant, errors')
    await form.name.fill('')
    await form.name.pressSequentially('admin')
    await form.name.blur()
    await expectNoRawTranslationKeys(page, 'create tenant, reserved name')
    await form.cancel.click()
    await expect(page.getByText('Discard changes?')).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="alertdialog"], [role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })

  test('C-TEN-90 a display name or a description of nothing but spaces is refused on the field; no request', async ({ page }) => {
    knownBug('UIX-261', 'the tenant form and the server accept a display name and a description made only of spaces (the TEN-028 class)')
    const form = new TenantForm(page)
    await form.openCreate()
    await form.fill({ name: nameOf(12), displayName: '     ', description: '        ' })
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Display Name')).toBeVisible()
    await expect(form.error('Description')).toBeVisible()
  })
})
