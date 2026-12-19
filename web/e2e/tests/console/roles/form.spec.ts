import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { HEADER_KBD, RoleForm, SERVER_ERROR, SERVER_ERROR_TEXT } from './roles'

// Console › Roles › create and edit form (docs/qa/README.md, console/roles C-ROL-01…).

const CREATE = { method: 'POST', path: '/api/v1/roles' } as const
const update = (id: string) => ({ method: 'PUT', path: `/api/v1/roles/${id}` }) as const

/** A valid role name of `n` characters that no other test uses. */
const nameOf = (n: number) => `${uniqueName('q')}-`.padEnd(n, 'x').slice(0, n)

test.describe.configure({ timeout: 90_000 })

test.describe('create role', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-01 happy path: every field, saved as entered', async ({ page, operator }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    const name = uniqueName('qa-new')
    await form.name.fill(name)
    await form.description.fill('Created by the QA suite')
    await form.chooseStatus('Inactive')
    await form.create.click()

    await expect(toast(page, 'Role created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/roles(\?|$)/)
    const found = await operator.api<{ rows: { role_id: string; name: string; description: string; status: string; is_system: boolean; is_default: boolean }[] }>(
      'GET',
      `/api/v1/roles?page=1&limit=10&name=${name}`,
    )
    expect(found.rows).toHaveLength(1)
    expect(found.rows[0]).toMatchObject({ name, description: 'Created by the QA suite', status: 'inactive', is_system: false, is_default: false })
    await page.getByRole('textbox', { name: /Search roles/ }).fill(name)
    await expect(page.getByRole('row').filter({ hasText: name })).toContainText(/inactive/i)
  })

  test('C-ROL-02 required fields empty: inline error, summary, no request', async ({ page }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Name')).toHaveText('Role name is required')
    await expect(form.summary).toContainText(/1 field needs attention/)
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-ROL-03 the name field only lets slug characters in; what it keeps is lowercase', async ({ page }) => {
    knownBug('UIX-223', 'FormSlugField strips capital letters before lower-casing, so typing "read:Users" gives "read:sers"')
    const form = new RoleForm(page)
    await form.openCreate()
    // Whitespace and symbols are dropped as you type; a role named by what the
    // person typed must not lose its letters.
    await form.name.pressSequentially('has space!')
    await expect(form.name).toHaveValue('hasspace')
    await form.name.fill('')
    await form.name.pressSequentially('read:Users')
    await expect(form.name).toHaveValue('read:users')
  })

  test('C-ROL-04 boundaries: name 2/3/20/21, unicode, whitespace-only; description 100/101', async ({ page }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    const cases: [string, string | null][] = [
      ['ab', 'Role name must be at least 3 characters'],
      ['abc', null],
      ['a'.repeat(20), null],
      ['a'.repeat(21), 'Role name must not exceed 20 characters'],
    ]
    for (const [value, message] of cases) {
      await form.name.fill(value)
      await form.name.blur()
      await expect(form.error('Name'), `name ${JSON.stringify(value)}`).toHaveText(message ? [message] : [])
    }
    // Unicode and whitespace never reach the value: the field drops them, so the
    // length rule sees what is left.
    for (const value of ['józef', '   ', ' padded ']) {
      await form.name.fill('')
      await form.name.pressSequentially(value)
      await form.name.blur()
      await expect(form.name, `name ${JSON.stringify(value)}`).toHaveValue(value.replace(/[^a-z0-9:-]/g, ''))
    }
    await form.description.fill('d'.repeat(100))
    await form.description.blur()
    await expect(form.error('Description')).toHaveCount(0)
    await form.description.fill('d'.repeat(101))
    await form.description.blur()
    await expect(form.error('Description')).toHaveText('Description must not exceed 100 characters')
  })

  test('C-ROL-05 boundaries saved by the server: 3 and 20 character names, 100 character description', async ({ page, operator }) => {
    const form = new RoleForm(page)
    const names = [nameOf(3), nameOf(20)]
    for (const name of names) {
      await form.openCreate()
      await form.name.fill(name)
      await form.description.fill('d'.repeat(100))
      await form.create.click()
      await expect(toast(page, 'Role created successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/roles(\?|$)/)
      const found = await operator.api<{ rows: { name: string; description: string }[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
      expect(found.rows.map((r) => r.name)).toContain(name)
      expect(found.rows.find((r) => r.name === name)?.description).toHaveLength(100)
    }
  })

  test('C-ROL-06 the server enforces the same limits as the form (crafted requests)', async ({ operator }) => {
    const bad = [
      { name: 'ab', status: 'active' },
      { name: 'a'.repeat(21), status: 'active' },
      { name: 'Has-Capitals', status: 'active' },
      { name: 'has space', status: 'active' },
      { name: 'józef', status: 'active' },
      { name: '   ', status: 'active' },
      { name: nameOf(10), status: 'active', description: 'd'.repeat(101) },
      { name: nameOf(10), status: 'suspended' },
      { name: nameOf(10) },
    ]
    for (const body of bad) {
      expect((await operator.raw('POST', '/api/v1/roles', body)).status(), JSON.stringify(body).slice(0, 80)).toBe(400)
    }
  })

  test('C-ROL-07 duplicate name: refused on the field, nothing created', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate role name is answered 409 but shown only as a toast: the Name field carries no error')
    const existing = await operator.role([], 'qa-dup')
    const form = new RoleForm(page)
    await form.openCreate()
    await form.name.fill(existing.name)
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Name')).toContainText(/already|exist|taken/i)
    await expect(page).toHaveURL(/\/roles\/create$/)
    const found = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${existing.name}`)
    expect(found.rows.filter((r) => r.name === existing.name)).toHaveLength(1)
  })

  test('C-ROL-08 a name differing only by case is the same role: the API refuses it', async ({ operator }) => {
    const existing = await operator.role([], 'qa-case')
    // The form cannot produce capitals, so this is a crafted request.
    const res = await operator.raw('POST', '/api/v1/roles', { name: existing.name.toUpperCase(), status: 'active' })
    expect([400, 409]).toContain(res.status())
  })

  test('C-ROL-09 double submit: one POST, one role', async ({ page, operator }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    const name = uniqueName('qa-dbl')
    await form.name.fill(name)
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'Role created successfully')).toBeVisible())
    const found = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-ROL-10 server error: the message is shown, the form keeps its values', async ({ page }) => {
    await page.route('**/api/v1/roles', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new RoleForm(page)
    await form.openCreate()
    const name = uniqueName('qa-500')
    await form.name.fill(name)
    await form.description.fill('kept')
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /created successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(/\/roles\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.description).toHaveValue('kept')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'create form after a 500')
  })

  test('C-ROL-11 refresh mid-form: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    const name = uniqueName('qa-reload')
    await form.name.fill(name)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-ROL-12 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST', async ({ page, operator }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    const name = uniqueName('qa-back')
    await form.name.fill(name)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await page.getByRole('button', { name: 'Back to Roles' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/roles(\?|$)/)

    await form.openCreate()
    await form.name.fill(name)
    await form.create.click()
    await expect(toast(page, 'Role created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/roles\/create$/))
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-ROL-13 keyboard only: fill the form and submit without a pointer', async ({ page, operator }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    const name = uniqueName('qa-kbd')
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.type('by keyboard')
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Role created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { name: string; description: string }[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
    expect(found.rows[0]).toMatchObject({ name, description: 'by keyboard' })
  })

  test('C-ROL-14 keyboard only: choosing a status keeps focus on the field', async ({ page }) => {
    knownBug('UIX-221', 'picking an option in a select with the keyboard drops focus to <body>')
    const form = new RoleForm(page)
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
    await expect(form.description).toBeFocused()
  })

  test('C-ROL-15 axe scan and raw-key check: empty form, then with the error shown', async ({ page }) => {
    const form = new RoleForm(page)
    await form.openCreate()
    await expectAccessible(page, '/roles/create', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/roles/create')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/roles/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/roles/create with errors')
  })
})

test.describe('edit role', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-20 happy path: change the description and status, saved', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-edit')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await expect(form.name).toHaveValue(role.name)
    await form.description.fill('Edited by the QA suite')
    await form.chooseStatus('Inactive')
    await form.update.click()
    await expect(toast(page, 'Role updated successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/roles(\?|$)/)
    const saved = await operator.api<{ description: string; status: string; name: string }>('GET', `/api/v1/roles/${role.id}`)
    expect(saved).toMatchObject({ name: role.name, description: 'Edited by the QA suite', status: 'inactive' })
  })

  test('C-ROL-21 rename: the new name is saved', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-rename')
    const next = uniqueName('qa-renamed')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.name.fill(next)
    await form.update.click()
    await expect(toast(page, 'Role updated successfully')).toBeVisible()
    expect((await operator.api<{ name: string }>('GET', `/api/v1/roles/${role.id}`)).name).toBe(next)
  })

  test('C-ROL-22 clear the description: saved empty', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-clear')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await expect(form.description).toHaveValue('QA seeded role')
    await form.description.fill('')
    await form.update.click()
    await expect(toast(page, 'Role updated successfully')).toBeVisible()
    expect((await operator.api<{ description: string }>('GET', `/api/v1/roles/${role.id}`)).description).toBe('')
  })

  test('C-ROL-23 required and boundary rules on edit: empty name, 21 characters, 101-character description; no PUT', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-editbad')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.name.fill('')
    await form.description.fill('d'.repeat(101))
    await expectNoWrite(page, update(role.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Name')).toHaveText('Role name is required')
    await expect(form.error('Description')).toHaveText('Description must not exceed 100 characters')
    await form.name.fill('a'.repeat(21))
    await expect(form.error('Name')).toHaveText('Role name must not exceed 20 characters')
    expect((await operator.api<{ name: string }>('GET', `/api/v1/roles/${role.id}`)).name).toBe(role.name)
  })

  test('C-ROL-24 renaming onto another role\'s name: 409 on the field, role unchanged', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate role name is answered 409 but shown only as a toast: the Name field carries no error')
    const [role, other] = [await operator.role([], 'qa-own'), await operator.role([], 'qa-taken')]
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.name.fill(other.name)
    const res = await expectExactlyOneWrite(page, update(role.id), () => form.update.click(), () => expect(form.error('Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(page).toHaveURL(new RegExp(`/roles/${role.id}/edit$`))
    expect((await operator.api<{ name: string }>('GET', `/api/v1/roles/${role.id}`)).name).toBe(role.name)
  })

  test('C-ROL-25 saving a role under its own name is not a duplicate', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-self')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.description.fill('same name, new text')
    await form.update.click()
    await expect(toast(page, 'Role updated successfully')).toBeVisible()
  })

  test('C-ROL-26 double click Update Role: one PUT', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-editdbl')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.description.fill('once')
    await expectExactlyOneWrite(page, update(role.id), () => rapidClick(form.update), () => expect(toast(page, 'Role updated successfully')).toBeVisible())
  })

  test('C-ROL-27 server error on update: shown, the edit stays in the form', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-edit500')
    await page.route(`**/api/v1/roles/${role.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.description.fill('not saved')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.description).toHaveValue('not saved')
    await expect(form.update).toBeEnabled()
  })

  test('C-ROL-28 an unknown role id shows "Role not found", no crash, no raw keys', async ({ page }) => {
    const form = new RoleForm(page)
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/roles/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'Role not found' })).toBeVisible()
      await expect(form.update).toHaveCount(0)
      await expectNoRawTranslationKeys(page, `/roles/${id}/edit`)
      await page.goto(`/roles/${id}`)
      await expect(page.getByRole('heading', { name: 'Role not found' })).toBeVisible()
    }
  })

  test('C-ROL-29 back with an unsaved edit asks first; saving, then reloading shows the saved value', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-editback')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.description.fill('draft')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.description).toHaveValue('draft')
    await form.update.click()
    await expect(toast(page, 'Role updated successfully')).toBeVisible()
    await form.openEdit(role.id)
    await expect(form.description).toHaveValue('draft')
    // Clean again: Cancel leaves without a prompt.
    await form.cancel.click()
    await expect(page).toHaveURL(/\/roles(\?|$)/)
  })

  test('C-ROL-30 keyboard only: Tab to Description, replace, Enter on Update Role', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-editkbd')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await form.description.focus()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('typed by keyboard')
    await form.update.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Role updated successfully')).toBeVisible()
    expect((await operator.api<{ description: string }>('GET', `/api/v1/roles/${role.id}`)).description).toBe('typed by keyboard')
  })

  test('C-ROL-31 axe scan and raw-key check: the edit form and the discard dialog', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-edita11y')
    const form = new RoleForm(page)
    await form.openEdit(role.id)
    await expectAccessible(page, '/roles/:id/edit', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/roles/:id/edit')
    await form.description.fill('dirty')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})
