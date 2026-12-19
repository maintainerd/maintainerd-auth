import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { ApiForm, getApi, HEADER_KBD, hex, openDetails, seedApi, seedService, SERVER_ERROR, SERVER_ERROR_TEXT } from './apis'

// Console › APIs › edit (docs/qa/README.md, console/apis C-API-30…41).

test.describe.configure({ timeout: 90_000 })
const update = (id: string) => ({ method: 'PUT', path: `/api/v1/apis/${id}` }) as const

test.describe('edit api', () => {
  test.beforeEach(async ({ page, admin }) => { await signInToConsole(page, admin) })

  test('C-API-30 happy path from the details header: edit fields, service, status and the token switch; saved as entered', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const other = await seedService(operator)
    await openDetails(page, api)
    await page.getByRole('button', { name: 'Edit', exact: true }).click()
    const form = new ApiForm(page)
    await expect(form.update).toBeEnabled()
    await expect(form.name).toHaveValue(api.name)
    await expect(form.includePermissions).toBeChecked()
    await form.fill({ displayName: 'Edited by QA', description: 'edited description' })
    await form.chooseService(other.displayName)
    await form.chooseStatus('Inactive')
    await form.includePermissions.click()
    await form.update.click()
    await expect(toast(page, 'API updated successfully')).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`/apis/${api.id}$`))
    expect(await getApi(operator, api.id)).toMatchObject({
      name: api.name,
      display_name: 'Edited by QA',
      description: 'edited description',
      status: 'inactive',
      identifier: api.identifier,
      include_permissions_in_token: false,
      service: { service_id: other.id },
    })
  })

  test('C-API-31 the Identifier is read-only on edit and is not changed by an edit', async ({ page, operator }) => {
    const api = await seedApi(operator, { identifier: `https://api.example.com/${hex(8)}` })
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await expect(form.identifier).toBeDisabled()
    await expect(form.identifier).toHaveValue(api.identifier)
    await form.fill({ description: 'identifier stays' })
    await form.update.click()
    await expect(toast(page, 'API updated successfully')).toBeVisible()
    expect((await getApi(operator, api.id)).identifier).toBe(api.identifier)
  })

  test('C-API-32 the server ignores an identifier sent on update', async ({ operator }) => {
    const api = await seedApi(operator)
    await operator.api('PUT', `/api/v1/apis/${api.id}`, {
      name: api.name, display_name: api.displayName, description: '', status: 'active', service_id: api.serviceId, identifier: 'https://api.example.com/changed',
    })
    expect((await getApi(operator, api.id)).identifier).toBe(api.identifier)
  })

  test('C-API-33 required fields cleared: inline errors, summary, no request', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.name.fill('')
    await form.displayName.fill('')
    await expectNoWrite(page, update(api.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('API Name')).toHaveText('API name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.summary).toContainText('2 fields need attention')
  })

  test('C-API-34 boundaries on edit: name 2 and 51, display name 51, description 201', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.name.fill('ab')
    await form.displayName.fill('d'.repeat(51))
    await form.description.fill('x'.repeat(201))
    await expectNoWrite(page, update(api.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('API Name')).toHaveText('API name must be at least 3 characters')
    await expect(form.error('Display Name')).toHaveText('Display name must not exceed 50 characters')
    await expect(form.error('Description')).toHaveText('API description must not exceed 200 characters')
    await form.name.fill('a'.repeat(51))
    await expect(form.error('API Name')).toHaveText('API name must not exceed 50 characters')
  })

  test('C-API-35 renaming to a name another API holds is refused on the field; the API is unchanged', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate-name 409 is shown only as a toast, not on the field')
    const [api, other] = [await seedApi(operator), await seedApi(operator)]
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.name.fill(other.name)
    const res = await expectExactlyOneWrite(page, update(api.id), () => form.update.click(), () => expect(toast(page, /already exists/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('API Name')).toContainText(/already exists/)
    expect((await getApi(operator, api.id)).name).toBe(api.name)
  })

  test('C-API-36 double click Update API: one PUT', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.fill({ description: 'once' })
    await expectExactlyOneWrite(page, update(api.id), () => rapidClick(form.update), () => expect(toast(page, 'API updated successfully')).toBeVisible())
  })

  test('C-API-37 server error on update: error toast, the edit stays in the form', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await page.route(`**/api/v1/apis/${api.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.fill({ description: 'kept after a 500' })
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'API updated successfully')).toHaveCount(0)
    await expect(form.description).toHaveValue('kept after a 500')
    await expect(form.update).toBeEnabled()
    expect((await getApi(operator, api.id)).description).toBe('QA seeded API')
  })

  test('C-API-38 unknown and malformed ids show "API not found", no raw keys', async ({ page }) => {
    for (const id of ['01a28c29-9977-7385-bf0d-000000000000', 'not-a-uuid']) {
      await page.goto(`/apis/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'API not found' })).toBeVisible()
      await expectNoRawTranslationKeys(page, `/apis/${id}/edit`)
      await page.goto(`/apis/${id}`)
      await expect(page.getByRole('heading', { name: 'API not found' })).toBeVisible()
    }
  })

  test('C-API-39 Back with an unsaved edit asks first; Keep editing keeps it; after saving, Cancel leaves without a prompt; reload keeps the saved value', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.fill({ description: 'unsaved' })
    await page.getByRole('button', { name: 'Back to APIs' }).click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.description).toHaveValue('unsaved')
    await form.update.click()
    await expect(toast(page, 'API updated successfully')).toBeVisible()
    await form.openEdit(api.id)
    await expect(form.description).toHaveValue('unsaved')
    await form.cancel.click()
    await expect(page).toHaveURL(/\/apis(\?|$)/)
    await expect(dialog).toHaveCount(0)
  })

  test('C-API-40 keyboard only: Tab to Display Name, replace, Enter saves', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await form.name.focus()
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.press('Control+a')
    await page.keyboard.type('Keyboard edit')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'API updated successfully')).toBeVisible()
    expect((await getApi(operator, api.id)).display_name).toBe('Keyboard edit')
  })

  test('C-API-41 axe scan and raw-key check: the edit form, with errors, and the discard dialog', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const form = new ApiForm(page)
    await form.openEdit(api.id)
    await expectAccessible(page, 'edit form', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'edit form')
    await form.displayName.fill('')
    await form.update.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, 'edit form with errors', HEADER_KBD)
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })

  test('C-API-42 a system API: form is read-only, no Edit on its header, no actions in its row menu', async ({ page, operator }) => {
    const auth = (await operator.api<{ rows: { api_id: string; name: string; display_name: string; is_system: boolean }[] }>('GET', '/api/v1/apis?page=1&limit=10&name=auth&is_system=true')).rows.find((a) => a.name === 'auth')!
    const form = new ApiForm(page)
    await page.goto(`/apis/${auth.api_id}/edit`)
    await expect(form.name).toBeDisabled()
    await expect(form.update).toBeDisabled()
    await expect(page.getByText(/This is a system API/)).toBeVisible()
    await openDetails(page, { id: auth.api_id, displayName: auth.display_name })
    await expect(page.getByText('System API')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
  })
})
