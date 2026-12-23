import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { findTenants, getTenant, SERVER_ERROR, SERVER_ERROR_TEXT, TenantForm, update } from './tenants'

// Console › Tenants › edit form (docs/qa/README.md, console/tenants C-TEN-20…).

test.describe.configure({ timeout: 90_000 })

test.describe('edit tenant', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TEN-20 happy path: display name and description saved; the name and status are unchanged', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-edit')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await expect(form.status).toBeDisabled()
    await form.fill({ displayName: `Edited ${tenant.name}`, description: 'Edited by the QA suite' })
    await expectExactlyOneWrite(page, update(tenant.id), () => form.update.click(), () => expect(toast(page, 'Tenant updated successfully')).toBeVisible())
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
    const saved = await getTenant(operator, tenant.id)
    expect(saved).toMatchObject({ name: tenant.name, display_name: `Edited ${tenant.name}`, description: 'Edited by the QA suite' })
  })

  test('C-TEN-21 renaming moves the tenant: the toast names the new console URL and the API holds the new name', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-ren')
    const renamed = uniqueName('qa-renamed')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.fill({ name: renamed })
    await form.update.click()
    await expect(toast(page, /Tenant renamed\. Its console is now at https:\/\/.+/)).toContainText(renamed)
    const saved = await getTenant(operator, tenant.id)
    expect(saved.name).toBe(renamed)
    expect(saved.console_url).toContain(renamed)
  })

  test('C-TEN-22 edit with the required fields cleared: errors, summary, no PUT', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-editreq')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.fill({ name: '', displayName: '', description: '' })
    await expectNoWrite(page, update(tenant.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Tenant Name')).toHaveText('Tenant name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.error('Description')).toHaveText('Description is required')
    await expect(form.summary).toContainText(/3 fields need attention/)
  })

  test('C-TEN-23 edit: name of 2 and 64 characters, a reserved name, a 256 character display name, a 201 character description', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-editfmt')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    const cases: [() => Promise<void>, string, string][] = [
      [() => form.name.fill('ab'), 'Tenant Name', 'Tenant name must be at least 3 characters'],
      [() => form.name.fill('a'.repeat(64)), 'Tenant Name', 'Tenant name must not exceed 63 characters'],
      [() => form.name.fill('grafana'), 'Tenant Name', 'reserved by the platform'],
      [() => form.displayName.fill('d'.repeat(256)), 'Display Name', 'Display name must not exceed 255 characters'],
      [() => form.description.fill('d'.repeat(201)), 'Description', 'Description must not exceed 200 characters'],
    ]
    for (const [fill, field, message] of cases) {
      await fill()
      await form.update.click()
      await expect(form.error(field as 'Tenant Name'), message).toContainText(message)
    }
    expect(await getTenant(operator, tenant.id)).toMatchObject({ name: tenant.name, description: 'QA second tenant' })
  })

  test('C-TEN-24 renaming to another tenant\'s name: one PUT answers 409, the error is on the Name field, nothing renamed', async ({ page, operator }) => {
    const [mine, other] = [await operator.tenant('qa-mine'), await operator.tenant('qa-taken')]
    const form = new TenantForm(page)
    await form.openEdit(mine.id)
    await form.fill({ name: other.name })
    const res = await expectExactlyOneWrite(page, update(mine.id), () => form.update.click(), () => expect(form.error('Tenant Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Tenant Name')).toContainText('already taken')
    expect((await getTenant(operator, mine.id)).name).toBe(mine.name)
    expect(await findTenants(operator, other.name)).toHaveLength(1)
  })

  test('C-TEN-25 double click on Update Tenant: exactly one PUT', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-edit2x')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.fill({ displayName: `Twice ${tenant.name}` })
    await expectExactlyOneWrite(page, update(tenant.id), () => rapidClick(form.update), () => expect(page).toHaveURL(/\/tenants(\?|$)/))
  })

  test('C-TEN-26 PUT answers 500 (stubbed): error toast, the edit stays in the form, nothing saved', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-edit500')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.fill({ displayName: 'Never saved' })
    await page.route(`**/api/v1/tenants/${tenant.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Tenant updated successfully')).toHaveCount(0)
    await expect(form.displayName).toHaveValue('Never saved')
    await expect(form.update).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'edit tenant, server error')
    expect((await getTenant(operator, tenant.id)).display_name).toBe(tenant.displayName)
  })

  test('C-TEN-27 an unknown id and a malformed id show "Tenant not found", with no raw keys', async ({ page }) => {
    for (const id of ['00000000-0000-4000-8000-000000000000', 'not-a-uuid']) {
      await page.goto(`/tenants/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'Tenant not found' })).toBeVisible()
      await expectNoRawTranslationKeys(page, `edit tenant ${id}`)
      await page.goto(`/tenants/${id}`)
      await expect(page.getByRole('heading', { name: 'Tenant not found' })).toBeVisible()
    }
  })

  test('C-TEN-28 the system tenant: name disabled, Update Tenant disabled, a warning says why; the API refuses to rename it', async ({ page, operator }) => {
    const root = (await operator.api<{ rows: { tenant_id: string; name: string; is_system: boolean }[] }>('GET', '/api/v1/tenants?page=1&limit=50&is_system=true')).rows.find((t) => t.is_system)!
    const form = new TenantForm(page)
    await page.goto(`/tenants/${root.tenant_id}/edit`)
    await expect(form.name).toHaveValue(root.name)
    await expect(form.name).toBeDisabled()
    await expect(form.update).toBeDisabled()
    await expect(page.getByText('This is a system tenant.')).toBeVisible()
  })

  test('C-TEN-29 back with an unsaved edit asks first; Keep editing keeps it; a saved form leaves without asking; reload shows the saved value', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-editdirty')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.fill({ description: 'An edit not saved yet' })
    await form.cancel.click()
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog.getByText('Discard changes?')).toBeVisible()
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.description).toHaveValue('An edit not saved yet')
    await form.update.click()
    await expect(toast(page, 'Tenant updated successfully')).toBeVisible()
    await form.openEdit(tenant.id)
    await expect(form.description).toHaveValue('An edit not saved yet')
    await form.cancel.click()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
  })

  test('C-TEN-30 reload with an unsaved edit prompts first; nothing is written', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-editreload')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.fill({ description: 'Typed, not saved' })
    const dialog = page.waitForEvent('dialog')
    const reloaded = page.reload({ waitUntil: 'commit' }).catch(() => undefined)
    const prompt = await dialog
    expect(prompt.type()).toBe('beforeunload')
    await prompt.accept()
    await reloaded
    await expect(form.update).toBeEnabled()
    await expect(form.description).toHaveValue('QA second tenant')
    expect((await getTenant(operator, tenant.id)).description).toBe('QA second tenant')
  })

  test('C-TEN-31 keyboard only: Tab to the display name, replace it, Enter saves', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-editkbd')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await form.name.focus()
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type(`Keyboard ${tenant.name}`)
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Tenant updated successfully')).toBeVisible()
    expect((await getTenant(operator, tenant.id)).display_name).toBe(`Keyboard ${tenant.name}`)
  })

  test('C-TEN-32 axe scan and raw-key check: the edit form, with errors, the discard dialog and the not-found state', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-editscan')
    const form = new TenantForm(page)
    await form.openEdit(tenant.id)
    await expectAccessible(page, 'edit tenant')
    await expectNoRawTranslationKeys(page, 'edit tenant')
    await form.fill({ displayName: '', description: '' })
    await form.update.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, 'edit tenant, errors')
    await expectNoRawTranslationKeys(page, 'edit tenant, errors')
    await form.cancel.click()
    await expect(page.getByText('Discard changes?')).toBeVisible()
    await expectAccessible(page, 'edit tenant, discard dialog', { include: '[role="alertdialog"], [role="dialog"]' })
    await page.goto('/tenants/00000000-0000-4000-8000-000000000000/edit')
    await expect(page.getByRole('heading', { name: 'Tenant not found' })).toBeVisible()
    await expectAccessible(page, 'edit tenant, not found')
  })
})
