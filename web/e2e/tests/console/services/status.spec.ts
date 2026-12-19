import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getService, headerAction, openDetails, openListingFor, openSystemRow, policyUrl, rowAction, seedPolicy, seedService, SERVER_ERROR, SERVER_ERROR_TEXT, systemService } from './services'

// Console › Services › status changes and delete (docs/qa/README.md, console/services C-SVC-30…59).

test.describe.configure({ timeout: 90_000 })

const status = (id: string) => ({ method: 'PUT', path: `/api/v1/services/${id}/status` }) as const
const del = (id: string) => ({ method: 'DELETE', path: `/api/v1/services/${id}` }) as const

test.describe('service status', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SVC-30 every transition from the list row: confirm, toast, badge, saved', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const steps = [
      ['Set Maintenance', 'Maintenance', 'maintenance'],
      ['Deprecate Service', 'Deprecated', 'deprecated'],
      ['Deactivate Service', 'Inactive', 'inactive'],
      ['Activate Service', 'Active', 'active'],
    ] as const
    for (const [action, label, api] of steps) {
      await rowAction(page, svc.name, action)
      const dialog = page.getByRole('dialog', { name: new RegExp(action === 'Set Maintenance' ? 'Set Maintenance Mode' : action) })
      await expect(dialog).toBeVisible()
      await dialog.getByRole('button', { name: action }).click()
      await expect(toast(page, `Service status updated to ${label}`)).toBeVisible()
      await expect(page.getByRole('row').filter({ hasText: svc.name })).toContainText(new RegExp(label, 'i'))
      expect((await getService(operator, svc.id)).status).toBe(api)
    }
  })

  test('C-SVC-31 the row and header menus offer every status except the current one, and never Activate on an active service', async ({ page, operator }) => {
    const svc = await seedService(operator, { status: 'maintenance' })
    const row = await openListingFor(page, svc.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details', 'Edit Service', 'Activate Service', 'Deprecate Service', 'Deactivate Service', 'Delete Service'])
    await page.keyboard.press('Escape')
    await openDetails(page, svc)
    await page.getByRole('button', { name: 'Open actions' }).click()
    const items = await page.getByRole('menuitem').allTextContents()
    expect(items.map((t) => t.trim())).toEqual(expect.arrayContaining(['Activate Service', 'Deprecate Service', 'Deactivate Service']))
    expect(items.map((t) => t.trim())).not.toContain('Set Maintenance')
  })

  test('C-SVC-32 from the details page: Deactivate, then Activate; the badge follows', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await openDetails(page, svc)
    await headerAction(page, 'Deactivate Service')
    await page.getByRole('dialog', { name: 'Deactivate Service' }).getByRole('button', { name: 'Deactivate Service' }).click()
    await expect(toast(page, 'Service status updated to Inactive')).toBeVisible()
    expect((await getService(operator, svc.id)).status).toBe('inactive')
    await headerAction(page, 'Activate Service')
    await page.getByRole('dialog', { name: 'Activate Service' }).getByRole('button', { name: 'Activate Service' }).click()
    await expect(toast(page, 'Service status updated to Active')).toBeVisible()
    expect((await getService(operator, svc.id)).status).toBe('active')
  })

  test('C-SVC-33 the confirm dialogs explain the effect (Deactivate is destructive, Activate restorative)', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await rowAction(page, svc.name, 'Deactivate Service')
    await expect(page.getByRole('dialog')).toContainText('Its APIs and policies will no longer be available.')
  })

  test('C-SVC-34 double click on the confirm button: exactly one PUT', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await rowAction(page, svc.name, 'Deprecate Service')
    const dialog = page.getByRole('dialog', { name: 'Deprecate Service' })
    await expectExactlyOneWrite(page, status(svc.id), () => rapidClick(dialog.getByRole('button', { name: 'Deprecate Service' })), () => expect(dialog).toBeHidden())
  })

  test('C-SVC-35 Cancel and Escape send nothing and leave the status', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await rowAction(page, svc.name, 'Deactivate Service')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Service' })
    await expectNoWrite(page, status(svc.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, svc.name, 'Deactivate Service')
    await expectNoWrite(page, status(svc.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await getService(operator, svc.id)).status).toBe('active')
  })

  test('C-SVC-36 PUT answers 500: error toast, no success toast, the badge is unchanged', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await page.route(`**/api/v1/services/${svc.id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await rowAction(page, svc.name, 'Deactivate Service')
    await page.getByRole('dialog', { name: 'Deactivate Service' }).getByRole('button', { name: 'Deactivate Service' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Service status updated')).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: svc.name })).toContainText(/active/i)
    expect((await getService(operator, svc.id)).status).toBe('active')
  })

  test('C-SVC-37 keyboard only: open the row menu, pick Deprecate, confirm with Enter', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const row = await openListingFor(page, svc.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Deprecate Service' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menu')).toBeHidden()
    const dialog = page.getByRole('dialog', { name: 'Deprecate Service' })
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Deprecate Service' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Service status updated to Deprecated')).toBeVisible()
    expect((await getService(operator, svc.id)).status).toBe('deprecated')
  })

  test('C-SVC-38 axe and raw-key scan: the status confirm dialog and the toast', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await rowAction(page, svc.name, 'Set Maintenance')
    const dialog = page.getByRole('dialog', { name: 'Set Maintenance Mode' })
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'status dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'status dialog')
    await dialog.getByRole('button', { name: 'Set Maintenance' }).click()
    await expect(toast(page, 'Service status updated to Maintenance')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
  })

  test('C-SVC-39 a system service offers no status change, edit or delete; the API refuses them', async ({ page, operator }) => {
    const sys = await systemService(operator)
    await (await openSystemRow(page, sys)).getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await page.goto(`/services/${sys.service_id}`)
    await expect(page.getByText('System Service', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    expect((await operator.raw('PUT', `/api/v1/services/${sys.service_id}/status`, { status: 'inactive' })).status()).toBe(400)
    expect((await operator.raw('DELETE', `/api/v1/services/${sys.service_id}`)).status()).toBe(400)
    expect((await operator.raw('PUT', `/api/v1/services/${sys.service_id}`, { name: sys.name, display_name: 'Hacked', version: sys.version, status: sys.status })).status()).toBe(400)
    expect((await getService(operator, sys.service_id)).status).toBe(sys.status)
  })

  test('C-SVC-40 the status transition is refused by the server for an unknown value; nothing changes', async ({ operator }) => {
    const svc = await seedService(operator)
    expect((await operator.raw('PUT', `/api/v1/services/${svc.id}/status`, { status: 'suspended' })).status()).toBe(400)
    expect((await operator.raw('PUT', `/api/v1/services/${svc.id}/status`, {})).status()).toBe(400)
    expect((await getService(operator, svc.id)).status).toBe('active')
  })
})

test.describe('delete service', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SVC-50 from the details page: type-to-confirm, toast, back on the list, gone', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await openDetails(page, svc)
    await headerAction(page, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${svc.name}x`)
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(svc.name)
    await confirm.click()
    await expect(toast(page, 'Service deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/services(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/services/${svc.id}`)).status()).toBe(404)
  })

  test('C-SVC-51 from the list row; the service disappears from the listing', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await rowAction(page, svc.name, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    await dialog.getByRole('textbox').fill(svc.name)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Service deleted successfully')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: svc.name })).toHaveCount(0)
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/services?page=1&limit=10&name=${svc.name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-SVC-52 double click on Delete: exactly one DELETE', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await openDetails(page, svc)
    await headerAction(page, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    await dialog.getByRole('textbox').fill(svc.name)
    await expectExactlyOneWrite(page, del(svc.id), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () => expect(page).toHaveURL(/\/services(\?|$)/))
  })

  test('C-SVC-53 typing the name then Cancel sends nothing; the service stays', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await openDetails(page, svc)
    await headerAction(page, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    await dialog.getByRole('textbox').fill(svc.name)
    await expectNoWrite(page, del(svc.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await getService(operator, svc.id)).name).toBe(svc.name)
  })

  test('C-SVC-54 DELETE answers 500: error toast, still on the details page, service kept', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await openDetails(page, svc)
    await page.route(`**/api/v1/services/${svc.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await headerAction(page, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    await dialog.getByRole('textbox').fill(svc.name)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Service deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/services/${svc.id}`))
    expect((await getService(operator, svc.id)).name).toBe(svc.name)
  })

  test('C-SVC-55 deleting a service that has a policy assigned removes the service; the policy survives', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    await operator.api('POST', policyUrl(svc.id, pol.id), {})
    await rowAction(page, svc.name, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    await dialog.getByRole('textbox').fill(svc.name)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Service deleted successfully')).toBeVisible()
    expect((await operator.api<{ policy_id: string }>('GET', `/api/v1/policies/${pol.id}`)).policy_id).toBe(pol.id)
  })

  test('C-SVC-56 keyboard only: type the name, Tab to Delete, Enter', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await openDetails(page, svc)
    await headerAction(page, 'Delete Service')
    const dialog = page.getByRole('dialog', { name: 'Delete Service' })
    await dialog.getByRole('textbox').fill(svc.name)
    await dialog.getByRole('textbox').press('Tab')
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Service deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `/api/v1/services/${svc.id}`)).status()).toBe(404)
  })

  test('C-SVC-57 axe and raw-key scan: the delete dialog', async ({ page, operator }) => {
    const svc = await seedService(operator)
    await rowAction(page, svc.name, 'Delete Service')
    await expect(page.getByRole('dialog', { name: 'Delete Service' })).toBeVisible()
    await expectAccessible(page, 'delete service dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete service dialog')
  })
})
