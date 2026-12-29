import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { CREATE, findTenants, nameOf, SERVER_ERROR, SERVER_ERROR_TEXT, NewTenant } from './tenants'

// Console › Tenants › the steps of a new tenant (docs/qa/README.md, console/tenants C-TEN-01…).

test.describe.configure({ timeout: 90_000 })

test.describe('create tenant', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TEN-01 happy path: name, display name and description saved as entered; the new tenant is listed', async ({ page, operator }) => {
    const form = new NewTenant(page)
    const name = uniqueName('qa-new')
    const displayName = `QA ${name} ✓ Ünïcode`
    await form.submit({ name, displayName, description: 'Created by the QA suite' })

    await expect(form.done).toBeVisible()
    await expect(form.ready(displayName)).toBeVisible()
    const [created] = await findTenants(operator, name)
    expect(created).toMatchObject({ name, display_name: displayName, description: 'Created by the QA suite', is_system: false })
    await page.getByRole('button', { name: 'Open the tenant' }).click()
    await expect(page).toHaveURL(new RegExp(`/tenants/${created.tenant_id}`))
    await page.goto('/tenants')
    await page.getByRole('textbox', { name: /Search tenants/ }).fill(name)
    await expect(page.getByRole('row').filter({ hasText: name })).toHaveCount(1)
  })

  test('C-TEN-02 the steps offer no Status, say a tenant without an owner stays pending, and it is created pending', async ({ page, operator }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    const name = uniqueName('qa-stat')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Status chosen on create' })
    await expect(page.getByRole('combobox', { name: /Status/ })).toHaveCount(0)
    await form.toCreate()
    await expect(page.getByText(/stays pending until you choose an owner/)).toBeVisible()
    await form.create.click()
    await expect(form.done).toBeVisible()
    await expect(page.getByText(/It is pending\. Choose its first owner/)).toBeVisible()
    const [created] = await findTenants(operator, name)
    expect(created.status).toBe('pending')
  })

  test('C-TEN-20 the first owner is invited by email; an address that is none is refused first', async ({ page, operator }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    const name = uniqueName('qa-own')
    await form.fill({ name, displayName: `QA ${name}`, description: 'With an invited owner' })
    await form.next.click()
    await form.email.fill('not an address')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(page.getByRole('alert').filter({ hasText: 'Enter a valid email address' })).toBeVisible())
    await form.email.fill(`${name}@e2e.test`)
    await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.ready(`QA ${name}`)).toBeVisible())
    await expect(page.getByText(new RegExp(`waiting for ${name}@e2e\\.test|first owner was not set`))).toBeVisible()
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-21 the first owner is someone who has an account: the tenant is active at once', async ({ page, operator, readyUser }) => {
    const owner = await readyUser()
    const form = new NewTenant(page)
    await form.openCreate()
    const name = uniqueName('qa-act')
    await form.fill({ name, displayName: `QA ${name}`, description: 'With an owner from the list' })
    await form.next.click()
    await form.chooseOwner('Someone who has an account')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(page.getByRole('alert').filter({ hasText: 'Pick a person' })).toBeVisible())
    await page.getByRole('textbox', { name: 'Search people by name or email' }).fill(owner.username)
    const people = page.getByRole('group', { name: 'People' }).getByRole('checkbox')
    await expect(people).toHaveCount(1)
    await people.click()
    await form.create.click()
    await expect(page.getByText('It is active and its owner can sign in.')).toBeVisible()
    expect((await findTenants(operator, name))[0].status).toBe('active')
  })

  test('C-TEN-03 required fields empty: one error per field, aria-invalid, the step does not go on', async ({ page }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    await form.next.click()
    await expect(form.error('Tenant Name')).toHaveText('Tenant name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.error('Description')).toHaveText('Description is required')
    for (const field of [form.name, form.displayName, form.description]) await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(form.title('Name the organization')).toBeVisible()
  })

  test('C-TEN-04 the name field lower-cases what is typed; the pattern and reserved rules refuse the rest', async ({ page }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    await form.name.pressSequentially('Has Space_!')
    await expect(form.name).toHaveValue('has space_!')
    const refused: [string, string][] = [
      ['has space_!', 'can only contain lowercase letters, numbers, and hyphens'],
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
    const form = new NewTenant(page)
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
    // Unicode and spaces are kept and refused by the pattern.
    for (const value of ['józef', '   ', ' padded ']) {
      await form.name.fill('')
      await form.name.pressSequentially(value)
      await form.name.blur()
      await expect(form.name, JSON.stringify(value)).toHaveValue(value)
      await expect(form.error('Tenant Name'), JSON.stringify(value)).toContainText('can only contain lowercase letters, numbers, and hyphens')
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
      ['       ', 'Description is required'],
    ]
    for (const [value, message] of description) {
      await form.description.fill(value)
      await form.description.blur()
      await expect(form.error('Description'), `description ${JSON.stringify(value.slice(0, 12))}`).toHaveText(message ? [message] : [])
    }
  })

  test('C-TEN-06 boundaries saved by the server: 3 and 63 character names, 255 character display name, 8 and 200 character descriptions', async ({ page, operator }) => {
    const form = new NewTenant(page)
    const cases = [
      { name: nameOf(3), displayName: 'é'.repeat(255), description: 'd'.repeat(8) },
      { name: nameOf(63), displayName: 'd', description: 'd'.repeat(200) },
    ]
    for (const c of cases) {
      await form.submit(c)
      await expect(form.ready(c.displayName)).toBeVisible()
      const [saved] = await findTenants(operator, c.name)
      expect(saved, c.name).toMatchObject({ display_name: c.displayName, description: c.description })
    }
  })

  test('C-TEN-19 a 200 character description of multi-byte characters is saved', async ({ page, operator }) => {
    const form = new NewTenant(page)
    const name = nameOf(12)
    await form.submit({ name, displayName: 'Multi-byte description', description: 'ü'.repeat(200) })
    await expect(form.done).toBeVisible()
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
    const form = new NewTenant(page)
    await form.openCreate()
    await form.fill({ name: existing.name, displayName: `Again ${existing.name}`, description: 'A second tenant, same name' })
    await form.toCreate()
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
    const form = new NewTenant(page)
    await form.openCreate()
    await form.name.fill('console')
    await form.name.blur()
    await expect(form.error('Tenant Name')).toContainText('reserved')
  })

  test('C-TEN-11 a name released by a deleted tenant stays reserved for it: refused on the Name field', async ({ page, operator }) => {
    const gone = await operator.tenant('qa-gone')
    await operator.api('DELETE', `/api/v1/tenants/${gone.id}`, { confirm_name: gone.name })
    const form = new NewTenant(page)
    await form.openCreate()
    await form.fill({ name: gone.name, displayName: 'Taking a released name', description: 'Reuse of a deleted name' })
    await form.toCreate()
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Tenant Name')).toBeVisible())
    expect(res.status()).toBe(409)
    expect(await findTenants(operator, gone.name)).toHaveLength(0)
  })

  test('C-TEN-12 double click on Create tenant: exactly one POST, one tenant', async ({ page, operator }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    const name = uniqueName('qa-twice')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Double click on create' })
    await form.toCreate()
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(form.ready(`QA ${name}`)).toBeVisible())
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-13 POST answers 500 (stubbed): error toast, the form keeps its values and is usable again', async ({ page, operator }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    const name = uniqueName('qa-500')
    await form.fill({ name, displayName: `QA ${name}`, description: 'Server error on create' })
    await form.toCreate()
    await page.route('**/api/v1/tenants', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(form.done).toHaveCount(0)
    await expect(page).toHaveURL(/\/tenants\/create$/)
    // It is the first step that is asked again, with its values.
    await expect(form.next).toBeEnabled()
    await expect(form.name).toHaveValue(name)
    await expect(form.description).toHaveValue('Server error on create')
    await expectNoRawTranslationKeys(page, 'create tenant, server error')
    expect(await findTenants(operator, name)).toHaveLength(0)
  })

  test('C-TEN-14 reload with a half-filled form prompts first; the reloaded form is empty and nothing was created', async ({ page, operator }) => {
    const form = new NewTenant(page)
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

  test('C-TEN-15 Cancel with edits asks first: Keep editing keeps them, Leave drops them; a clean form leaves without asking', async ({ page }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    await form.cancel.click()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
    await form.openCreate()
    await form.fill({ name: uniqueName('qa-dirty') })
    await form.cancel.click()
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog.getByText('Leave without saving?')).toBeVisible()
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(dialog).toBeHidden()
    await expect(form.name).not.toHaveValue('')
    await form.cancel.click()
    await dialog.getByRole('button', { name: 'Leave', exact: true }).click()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
  })

  test('C-TEN-16 after a successful create, browser Back sends no POST and leaves one tenant', async ({ page, operator }) => {
    const form = new NewTenant(page)
    const name = uniqueName('qa-back')
    await form.submit({ name, displayName: `QA ${name}`, description: 'Create, then Back' })
    await page.getByRole('button', { name: 'Open the tenant' }).click()
    await expect(page).not.toHaveURL(/create/)
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/tenants\/create$/))
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-17 keyboard only: Tab through the first step, Enter goes on, the arrow keys choose, Enter creates', async ({ page, operator }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    const name = uniqueName('qa-kbd')
    await form.displayName.focus()
    await page.keyboard.type(`QA ${name}`)
    await page.keyboard.press('Tab')
    await expect(form.name).toBeFocused()
    await expect(form.name).toHaveValue(`qa-${name}`)
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.type('Created with the keyboard only')
    await form.next.focus()
    await page.keyboard.press('Enter')
    await expect(form.title('Who will run it?')).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('radio', { name: /^Decide later/ })).toBeChecked()
    await page.keyboard.press('Enter')
    await expect(form.done).toBeVisible()
    expect(await findTenants(operator, name)).toHaveLength(1)
  })

  test('C-TEN-18 axe scan and raw-key check: both steps, every error shown, the question before leaving, the last screen', async ({ page }) => {
    const form = new NewTenant(page)
    const scan = async (where: string) => {
      await expectAccessible(page, where)
      await expectNoRawTranslationKeys(page, where)
    }
    await form.openCreate()
    await scan('new tenant, empty')
    await form.next.click()
    await expect(form.error('Description')).toBeVisible()
    await scan('new tenant, errors')
    await form.name.pressSequentially('admin')
    await form.name.blur()
    await expectNoRawTranslationKeys(page, 'new tenant, reserved name')
    await form.cancel.click()
    await expect(page.getByText('Leave without saving?')).toBeVisible()
    await expectAccessible(page, 'question before leaving', { include: '[role="alertdialog"], [role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'question before leaving')
    await page.getByRole('button', { name: 'Keep editing' }).click()
    await form.fill({ name: uniqueName('qa-axe'), displayName: 'Scanned tenant', description: 'Scanned step by step' })
    await form.next.click()
    for (const owner of ['Invite by email', 'Someone who has an account'] as const) {
      await form.chooseOwner(owner)
      await form.create.click()
      await expect(page.getByRole('alert').first()).toBeVisible()
      await scan(`new tenant, first owner: ${owner}`)
    }
    await form.chooseOwner('Decide later')
    await form.create.click()
    await expect(form.ready('Scanned tenant')).toBeVisible()
    await scan('new tenant, created')
  })

  test('C-TEN-90 a display name or a description of nothing but spaces is refused on the field', async ({ page }) => {
    const form = new NewTenant(page)
    await form.openCreate()
    await form.fill({ name: nameOf(12), displayName: '     ', description: '        ' })
    await form.next.click()
    await expect(form.error('Display Name')).toBeVisible()
    await expect(form.error('Description')).toBeVisible()
  })
})
