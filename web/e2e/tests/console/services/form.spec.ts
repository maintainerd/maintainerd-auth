import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getService, HEADER_KBD, seedService, SERVER_ERROR, SERVER_ERROR_TEXT, ServiceForm, serviceName } from './services'

// Console › Services › create and edit form (docs/qa/README.md, console/services C-SVC-01…29).

test.describe.configure({ timeout: 90_000 })

const CREATE = { method: 'POST', path: '/api/v1/services' } as const
const update = (id: string) => ({ method: 'PUT', path: `/api/v1/services/${id}` }) as const

test.describe('create service', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SVC-01 happy path: every field, saved as entered', async ({ page, operator }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    const name = serviceName()
    await form.fill({ name, displayName: 'QA Payments', description: 'Handles payments', version: 'v2.3.4' })
    await form.chooseStatus('Maintenance')
    await form.create.click()
    await expect(toast(page, 'Service created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/services(\?|$)/)
    const found = await operator.api<{ rows: { service_id: string }[] }>('GET', `/api/v1/services?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
    expect(await getService(operator, found.rows[0].service_id)).toMatchObject({
      name,
      display_name: 'QA Payments',
      description: 'Handles payments',
      version: 'v2.3.4',
      status: 'maintenance',
      is_system: false,
    })
  })

  test('C-SVC-02 required fields empty: inline errors, summary, no request', async ({ page }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toContainText('2 fields need attention'))
    // The version defaults to v0.1.0: clearing it adds the third error. The summary changes size on blur,
    // which moves the button, so the second submit is made with Enter.
    await form.version.fill('')
    await form.version.press('Enter')
    await expect(form.summary).toContainText('3 fields need attention')
    await expect(form.error('Service Name')).toHaveText('Service name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.error('Version')).toHaveText('Version is required')
    await expect(form.summary).toContainText('3 fields need attention')
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
    await expect(form.displayName).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-SVC-03 invalid characters in the name are stripped as typed, so no pattern error can be reached; the server is the only gate', async ({ page }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    await form.name.fill('bad name!_ü')
    await expect(form.name).toHaveValue('badname')
    await form.name.blur()
    await expect(form.error('Service Name')).toHaveCount(0)
    await form.displayName.fill('x')
    await form.displayName.blur()
    await expect(form.error('Display Name')).toHaveText('Display name must be at least 3 characters')
  })

  test('C-SVC-04 a service name typed with capitals keeps every letter', async ({ page }) => {
    knownBug('UIX-223', 'the slug input drops capital letters instead of lowercasing them')
    const form = new ServiceForm(page)
    await form.openCreate()
    await form.name.fill('Payments')
    await expect(form.name).toHaveValue('payments')
  })

  test('C-SVC-05 boundaries: name 2/3/50/51 and whitespace-only, display 2/3/100/101, version 20/21, description 255/256', async ({ page }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    const check = async (field: 'Service Name' | 'Display Name' | 'Version' | 'Description', value: string, message: string | null) => {
      const input = { 'Service Name': form.name, 'Display Name': form.displayName, Version: form.version, Description: form.description }[field]
      await input.fill(value)
      await input.blur()
      await expect(form.error(field), `${field} ${JSON.stringify(value.slice(0, 12))}(${value.length})`).toHaveText(message ? [message] : [])
    }
    await check('Service Name', 'ab', 'Service name must be at least 3 characters')
    await check('Service Name', 'abc', null)
    await check('Service Name', 'a'.repeat(50), null)
    await check('Service Name', 'a'.repeat(51), 'Service name must not exceed 50 characters')
    await check('Service Name', '   ', 'Service name is required')
    await check('Display Name', 'ab', 'Display name must be at least 3 characters')
    await check('Display Name', 'abc', null)
    await check('Display Name', 'd'.repeat(100), null)
    await check('Display Name', 'd'.repeat(101), 'Display name must not exceed 100 characters')
    await check('Version', 'v'.repeat(20), null)
    await check('Version', 'v'.repeat(21), 'Version must not exceed 20 characters')
    await check('Description', 'x'.repeat(255), null)
    await check('Description', 'x'.repeat(256), 'Description must not exceed 255 characters')
  })

  test('C-SVC-06 boundaries saved by the server: 3 and 50 character names, 20 character version, 255 description', async ({ page, operator }) => {
    const form = new ServiceForm(page)
    const names = [`a${serviceName('x').slice(-2)}`, `qa-max-${serviceName('x')}`.padEnd(50, 'z')]
    for (const name of names) {
      await form.openCreate()
      await form.fill({ name, displayName: 'Boundary', version: 'v'.repeat(20), description: 'x'.repeat(255) })
      await form.create.click()
      await expect(toast(page, 'Service created successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/services(\?|$)/)
      const found = await operator.api<{ rows: { name: string; version: string; description: string }[] }>('GET', `/api/v1/services?page=1&limit=10&name=${name}`)
      expect(found.rows.find((r) => r.name === name)).toMatchObject({ version: 'v'.repeat(20), description: 'x'.repeat(255) })
    }
  })

  test('C-SVC-06b multi-byte text at the character limit is saved (a 255-character description of é)', async ({ page, operator }) => {
    knownBug('IAM-040', 'the server counts bytes, so 255 multi-byte characters are refused although the form allows them')
    const form = new ServiceForm(page)
    await form.openCreate()
    const name = serviceName()
    await form.fill({ name, displayName: 'é'.repeat(100), version: 'v1', description: 'é'.repeat(255) })
    await form.create.click()
    await expect(toast(page, 'Service created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { description: string }[] }>('GET', `/api/v1/services?page=1&limit=10&name=${name}`)
    expect(found.rows[0].description).toBe('é'.repeat(255))
  })

  test('C-SVC-07 the server refuses what the console refuses: a name with spaces or capitals, a blank version', async ({ operator }) => {
    knownBug('IAM-041', 'POST /services accepts a name with spaces/capitals and a blank version; only the console enforces the slug rule')
    for (const body of [
      { name: 'Has Spaces And Caps', display_name: 'Bad', version: 'v1', status: 'active' },
      { name: serviceName(), display_name: 'Bad version', version: '   ', status: 'active' },
    ]) {
      const res = await operator.raw('POST', '/api/v1/services', body)
      expect(res.status(), JSON.stringify(body)).toBe(400)
    }
  })

  test('C-SVC-08 duplicate name: 409 shown on the field, one service remains', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate-name 409 is shown only as a toast, not on the Service Name field')
    const existing = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openCreate()
    await form.fill({ name: existing.name, displayName: 'Dup', version: 'v1' })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(page.getByText(/already exists/).first()).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Service Name')).toContainText('already exists')
    await expect(page).toHaveURL(/\/services\/create/)
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/services?page=1&limit=10&name=${existing.name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-SVC-09 a name differing only by case is a duplicate', async ({ operator }) => {
    knownBug('IAM-041', 'a service whose name differs only by case from an existing one is accepted')
    const existing = await seedService(operator)
    const res = await operator.raw('POST', '/api/v1/services', { name: existing.name.toUpperCase(), display_name: 'Upper', version: 'v1', status: 'active' })
    expect([400, 409]).toContain(res.status())
  })

  test('C-SVC-09b uniqueness is per tenant: the same name is free in another tenant', async ({ operator, otherTenant }) => {
    const existing = await seedService(operator)
    const other = await operator.raw('POST', `/api/v1/admin/tenants/${otherTenant.tenant.id}/services`, { name: existing.name, display_name: 'Other', version: 'v1', status: 'active' })
    expect(other.status()).toBe(201)
  })

  test('C-SVC-10 double click Create Service: exactly one POST, one service', async ({ page, operator }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    const name = serviceName()
    await form.fill({ name, displayName: 'Double', version: 'v1' })
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(page).toHaveURL(/\/services(\?|$)/))
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/services?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-SVC-11 POST answers 500: error shown, values kept, form re-enabled, no raw keys', async ({ page }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    await page.route('**/api/v1/services', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.continue()))
    const name = serviceName()
    await form.fill({ name, displayName: 'Stubbed', version: 'v9' })
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(page).toHaveURL(/\/services\/create/)
    await expect(form.name).toHaveValue(name)
    await expect(form.displayName).toHaveValue('Stubbed')
    await expect(form.create).toBeEnabled()
    await expect(toast(page, 'Service created successfully')).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'create service, server error')
  })

  test('C-SVC-12 a real 4xx from the server (409) keeps the values and re-enables the form', async ({ page, operator }) => {
    const existing = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openCreate()
    await form.fill({ name: existing.name, displayName: 'Keep me', version: 'v7' })
    await form.create.click()
    await expect(page.getByText(/already exists/).first()).toBeVisible()
    await expect(form.displayName).toHaveValue('Keep me')
    await expect(form.version).toHaveValue('v7')
    await expect(form.create).toBeEnabled()
  })

  test('C-SVC-13 reload on a dirty form prompts; the form is empty afterwards and nothing is created', async ({ page, operator }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    const name = serviceName()
    await form.fill({ name, displayName: 'Half done' })
    let prompted = false
    page.once('dialog', (d) => {
      prompted = d.type() === 'beforeunload'
      void d.accept()
    })
    await page.reload()
    await expect(form.create).toBeEnabled()
    expect(prompted).toBe(true)
    await expect(form.name).toHaveValue('')
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/services?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-SVC-14 Cancel with edits asks first (Keep editing, then Discard); Back after a create sends no write', async ({ page }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    await form.name.fill('discard-me')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(dialog).toBeHidden()
    await expect(form.name).toHaveValue('discard-me')
    await form.cancel.click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/services(\?|$)/)

    await form.openCreate()
    await form.fill({ name: serviceName(), displayName: 'Then back', version: 'v1' })
    await form.create.click()
    await expect(page).toHaveURL(/\/services(\?|$)/)
    // Back re-opens the create form (it keeps the submitted values); the browser sends no write.
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(form.create).toBeEnabled())
    await expect(page).toHaveURL(/\/services\/create/)
  })

  test('C-SVC-15 keyboard only: Tab through the fields in order, Enter submits', async ({ page, operator }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    const name = serviceName()
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.type('Keyboard Service')
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.version).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await form.version.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Service created successfully')).toBeVisible()
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/services?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-SVC-16 axe and raw-key scan: the empty form, every error shown, the discard dialog', async ({ page }) => {
    const form = new ServiceForm(page)
    await form.openCreate()
    await expectAccessible(page, 'create service form', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'create service form')
    await form.version.fill('')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, 'create service form with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'create service form with errors')
    await form.name.fill('x')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})

test.describe('edit service', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SVC-20 happy path: change display name, description, version and status; saved', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await form.fill({ displayName: 'Renamed Service', description: 'New description', version: 'v3' })
    await form.chooseStatus('Deprecated')
    await form.update.click()
    await expect(toast(page, 'Service updated successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/services(\?|$)/)
    expect(await getService(operator, svc.id)).toMatchObject({ name: svc.name, display_name: 'Renamed Service', description: 'New description', version: 'v3', status: 'deprecated' })
  })

  test('C-SVC-21 empty required fields: errors, summary, no PUT', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await form.fill({ name: '', displayName: '', version: '' })
    await expectNoWrite(page, update(svc.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Service Name')).toHaveText('Service name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.error('Version')).toHaveText('Version is required')
  })

  test('C-SVC-22 51-character name and 21-character version: errors, no PUT', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await form.fill({ name: 'a'.repeat(51), version: 'v'.repeat(21) })
    await expectNoWrite(page, update(svc.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Service Name')).toHaveText('Service name must not exceed 50 characters')
    await expect(form.error('Version')).toHaveText('Version must not exceed 20 characters')
  })

  test('C-SVC-23 renaming onto another service\'s name: 409 on the field, the service is unchanged', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate-name 409 is shown only as a toast, not on the Service Name field')
    const [a, b] = [await seedService(operator), await seedService(operator)]
    const form = new ServiceForm(page)
    await form.openEdit(b.id)
    await form.fill({ name: a.name })
    const res = await expectExactlyOneWrite(page, update(b.id), () => form.update.click(), () => expect(page.getByText(/already exists/).first()).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Service Name')).toContainText('already exists')
    expect((await getService(operator, b.id)).name).toBe(b.name)
  })

  test('C-SVC-24 double click Update Service: exactly one PUT', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await form.fill({ displayName: 'Twice' })
    await expectExactlyOneWrite(page, update(svc.id), () => rapidClick(form.update), () => expect(page).toHaveURL(/\/services(\?|$)/))
  })

  test('C-SVC-25 PUT answers 500: error toast, the edit stays in the form, service unchanged', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await page.route(`**/api/v1/services/${svc.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await form.fill({ displayName: 'Never saved' })
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(form.displayName).toHaveValue('Never saved')
    await expect(form.update).toBeEnabled()
    expect((await getService(operator, svc.id)).display_name).toBe(svc.displayName)
  })

  test('C-SVC-26 an unknown or malformed id shows "Service not found"; no raw keys', async ({ page }) => {
    for (const id of ['00000000-0000-4000-8000-000000000000', 'not-a-uuid']) {
      await page.goto(`/services/${id}`)
      await expect(page.getByRole('heading', { name: 'Service not found' })).toBeVisible()
      await expectNoRawTranslationKeys(page, `/services/${id}`)
      await page.goto(`/services/${id}/edit`)
      await expect(page.getByRole('heading', { name: /Edit|Service not found|not found/i }).first()).toBeVisible()
      await expectNoRawTranslationKeys(page, `/services/${id}/edit`)
    }
  })

  test('C-SVC-27 Back with an unsaved edit asks first; saving then reloading shows the saved value', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await form.fill({ displayName: 'Dirty edit' })
    await form.cancel.click()
    await page.getByRole('dialog', { name: 'Discard changes?' }).getByRole('button', { name: 'Keep editing' }).click()
    await form.update.click()
    await expect(page).toHaveURL(/\/services(\?|$)/)
    await form.openEdit(svc.id)
    await expect(form.displayName).toHaveValue('Dirty edit')
    await form.cancel.click()
    await expect(page).toHaveURL(/\/services(\?|$)/)
  })

  test('C-SVC-28 keyboard only: Tab to Display Name, replace, Enter', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await form.name.focus()
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.press('Control+A')
    await page.keyboard.type('Keyboard Edit')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Service updated successfully')).toBeVisible()
    expect((await getService(operator, svc.id)).display_name).toBe('Keyboard Edit')
  })

  test('C-SVC-29 axe and raw-key scan: the edit form', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const form = new ServiceForm(page)
    await form.openEdit(svc.id)
    await expect(form.name).toHaveValue(svc.name)
    await expectAccessible(page, 'edit service form', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'edit service form')
  })
})
