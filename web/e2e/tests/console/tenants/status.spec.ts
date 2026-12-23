import { expectAccessible, settleAnimations } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import {
  confirmName,
  findTenants,
  getTenant,
  headerAction,
  openDetails,
  openListingFor,
  remove,
  rowAction,
  SERVER_ERROR,
  SERVER_ERROR_TEXT,
  setStatus,
  type ApiTenant,
} from './tenants'

// Console › Tenants › status changes and delete, from the row menu and the
// details header (docs/qa/README.md, console/tenants C-TEN-40…).

test.describe.configure({ timeout: 90_000 })

type Status = ApiTenant['status']

/** A tenant in `status` (create makes it pending; the status endpoint moves it). */
async function tenantIn(operator: import('../../../lib/qa/operator').Operator, status: Status, label = 'qa-st') {
  const tenant = await operator.tenant(label)
  if (status !== 'pending') await operator.api('PUT', `/api/v1/tenants/${tenant.id}/status`, { status })
  expect((await getTenant(operator, tenant.id)).status).toBe(status)
  return tenant
}

test.describe('tenant status and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TEN-40 the row menu offers only the transitions valid for the status (pending, active, inactive, suspended)', async ({ page, operator }) => {
    const expected: Record<Status, string[]> = {
      pending: ['View Details', 'Edit Tenant', 'Activate Tenant', 'Suspend Tenant', 'Delete Tenant'],
      active: ['View Details', 'Edit Tenant', 'Deactivate Tenant', 'Suspend Tenant', 'Delete Tenant'],
      inactive: ['View Details', 'Edit Tenant', 'Activate Tenant', 'Delete Tenant'],
      suspended: ['View Details', 'Edit Tenant', 'Activate Tenant', 'Delete Tenant'],
    }
    for (const status of Object.keys(expected) as Status[]) {
      const tenant = await tenantIn(operator, status)
      const row = await openListingFor(page, tenant.name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem'), status).toHaveText(expected[status])
      await page.keyboard.press('Escape')
    }
  })

  test('C-TEN-41 Deactivate from the row: the dialog explains the effect; toast, the row says Inactive, the API agrees', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    await rowAction(page, tenant.name, 'Deactivate Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog).toContainText('Users will no longer be able to sign in.')
    await expectExactlyOneWrite(page, setStatus(tenant.id), () => dialog.getByRole('button', { name: 'Deactivate Tenant' }).click(), () =>
      expect(toast(page, 'Tenant status updated to Inactive')).toBeVisible(),
    )
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toContainText('Inactive')
    expect((await getTenant(operator, tenant.id)).status).toBe('inactive')
  })

  test('C-TEN-42 Suspend from the details header (sign-in of a suspended tenant is covered by suspended-tenant.spec.ts); after a reload the badge says Suspended and Activate is offered', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    await openDetails(page, tenant)
    await headerAction(page, 'Suspend Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog).toContainText('All active sessions will be terminated.')
    await expectExactlyOneWrite(page, setStatus(tenant.id), () => dialog.getByRole('button', { name: 'Suspend Tenant' }).click(), () =>
      expect(toast(page, 'Tenant status updated to Suspended')).toBeVisible(),
    )
    expect((await getTenant(operator, tenant.id)).status).toBe('suspended')
    await openDetails(page, tenant)
    await expect(page.getByText('Suspended', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Activate Tenant', 'Delete Tenant'])
    await page.keyboard.press('Escape')
    await headerAction(page, 'Activate Tenant')
    await dialog.getByRole('button', { name: 'Activate Tenant' }).click()
    await expect(toast(page, 'Tenant status updated to Active')).toBeVisible()
    expect((await getTenant(operator, tenant.id)).status).toBe('active')
  })

  test('C-TEN-58 after a status change the details header shows the new status and offers the transitions of the new status', async ({ page, operator }) => {
    knownBug('UIX-265', 'the tenant details header keeps the old status and its old menu after a status change')
    const tenant = await tenantIn(operator, 'active')
    await openDetails(page, tenant)
    await headerAction(page, 'Suspend Tenant')
    await page.getByRole('alertdialog').or(page.getByRole('dialog')).getByRole('button', { name: 'Suspend Tenant' }).click()
    await expect(toast(page, 'Tenant status updated to Suspended')).toBeVisible()
    await expect(page.getByText('Suspended', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Activate Tenant', 'Delete Tenant'])
  })

  test('C-TEN-43 Activate a pending tenant from the row', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'pending')
    await rowAction(page, tenant.name, 'Activate Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog).toContainText('pending tenant')
    await dialog.getByRole('button', { name: 'Activate Tenant' }).click()
    await expect(toast(page, 'Tenant status updated to Active')).toBeVisible()
    expect((await getTenant(operator, tenant.id)).status).toBe('active')
  })

  test('C-TEN-44 double click on the status confirm: exactly one PUT', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    await rowAction(page, tenant.name, 'Suspend Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expectExactlyOneWrite(page, setStatus(tenant.id), () => rapidClick(dialog.getByRole('button', { name: 'Suspend Tenant' })), () =>
      expect(toast(page, 'Tenant status updated to Suspended')).toBeVisible(),
    )
  })

  test('C-TEN-45 Cancel and Escape on the status confirm send nothing and leave the status', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await rowAction(page, tenant.name, 'Suspend Tenant')
    await expectNoWrite(page, setStatus(tenant.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, tenant.name, 'Suspend Tenant')
    await expectNoWrite(page, setStatus(tenant.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await getTenant(operator, tenant.id)).status).toBe('active')
  })

  test('C-TEN-46 PUT /status answers 500 (stubbed): error toast, no success claimed, the status stays', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    await page.route(`**/api/v1/tenants/${tenant.id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await rowAction(page, tenant.name, 'Deactivate Tenant')
    await page.getByRole('alertdialog').or(page.getByRole('dialog')).getByRole('button', { name: 'Deactivate Tenant' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toContainText('Active')
    await expectNoRawTranslationKeys(page, 'tenant status, server error')
    expect((await getTenant(operator, tenant.id)).status).toBe('active')
  })

  test('C-TEN-47 delete from the row: the button waits for the exact name; toast, gone from the list and the API', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-del')
    await rowAction(page, tenant.name, 'Delete Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog).toContainText('permanently delete this tenant')
    expect(await confirmName(dialog)).toBe(tenant.name)
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(tenant.name.slice(0, -1))
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(tenant.name)
    await expectExactlyOneWrite(page, remove(tenant.id), () => confirm.click(), () => expect(toast(page, 'Tenant deleted successfully')).toBeVisible())
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toHaveCount(0)
    expect(await findTenants(operator, tenant.name)).toHaveLength(0)
    expect((await operator.raw('GET', `/api/v1/tenants/${tenant.id}`)).status()).toBe(404)
  })

  test('C-TEN-48 delete from the details header lands on /tenants', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-delhdr')
    await openDetails(page, tenant)
    await headerAction(page, 'Delete Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dialog.getByRole('textbox').fill(tenant.name)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Tenant deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/tenants(\?|$)/)
    expect(await findTenants(operator, tenant.name)).toHaveLength(0)
  })

  test('C-TEN-49 double click on Delete: exactly one DELETE', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-del2x')
    await rowAction(page, tenant.name, 'Delete Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dialog.getByRole('textbox').fill(tenant.name)
    await expectExactlyOneWrite(page, remove(tenant.id), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () =>
      expect(toast(page, 'Tenant deleted successfully')).toBeVisible(),
    )
  })

  test('C-TEN-50 Cancel with the name typed sends no DELETE; the tenant stays', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-delcancel')
    await rowAction(page, tenant.name, 'Delete Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dialog.getByRole('textbox').fill(tenant.name)
    await expectNoWrite(page, remove(tenant.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect(await findTenants(operator, tenant.name)).toHaveLength(1)
  })

  test('C-TEN-51 DELETE answers 500 (stubbed): error toast, the tenant stays listed', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-del500')
    await page.route(`**/api/v1/tenants/${tenant.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await rowAction(page, tenant.name, 'Delete Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dialog.getByRole('textbox').fill(tenant.name)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Tenant deleted successfully')).toHaveCount(0)
    expect(await findTenants(operator, tenant.name)).toHaveLength(1)
  })

  test('C-TEN-52 the server checks confirm_name: a wrong or missing name is refused (crafted requests), the tenant stays', async ({ operator }) => {
    const tenant = await operator.tenant('qa-delname')
    for (const body of [{ confirm_name: 'not-the-name' }, { confirm_name: tenant.name.toUpperCase() }, {}, { confirm_name: '' }]) {
      const res = await operator.raw('DELETE', `/api/v1/tenants/${tenant.id}`, body)
      expect(res.status(), JSON.stringify(body)).toBe(400)
    }
    expect(await findTenants(operator, tenant.name)).toHaveLength(1)
  })

  test('C-TEN-53 the status endpoint refuses a value outside the four statuses (crafted request)', async ({ operator }) => {
    const tenant = await operator.tenant('qa-badstatus')
    for (const status of ['deleted', 'Active', '', 'ACTIVE ']) {
      expect((await operator.raw('PUT', `/api/v1/tenants/${tenant.id}/status`, { status })).status(), JSON.stringify(status)).toBe(400)
    }
    expect((await getTenant(operator, tenant.id)).status).toBe('pending')
  })

  test('C-TEN-54 the root (system) tenant has no status actions and no Delete, in the row or the header; the API refuses both', async ({ page, operator }) => {
    const root = (await operator.api<{ rows: ApiTenant[] }>('GET', '/api/v1/tenants?page=1&limit=50&is_system=true')).rows.find((t) => t.is_system)!
    const row = await openListingFor(page, root.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details', 'Edit Tenant'])
    await page.keyboard.press('Escape')
    await page.goto(`/tenants/${root.tenant_id}`)
    await expect(page.getByRole('heading', { name: root.display_name })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    expect((await operator.raw('PUT', `/api/v1/tenants/${root.tenant_id}/status`, { status: 'suspended' })).status()).toBeGreaterThanOrEqual(400)
    expect((await operator.raw('DELETE', `/api/v1/tenants/${root.tenant_id}`, { confirm_name: root.name })).status()).toBeGreaterThanOrEqual(400)
    expect((await getTenant(operator, root.tenant_id)).status).not.toBe('suspended')
  })

  test('C-TEN-55 keyboard only: row menu, Suspend Tenant, confirm with the keyboard', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    const row = await openListingFor(page, tenant.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Suspend Tenant' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menu')).toBeHidden()
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Suspend Tenant' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Tenant status updated to Suspended')).toBeVisible()
    expect((await getTenant(operator, tenant.id)).status).toBe('suspended')
  })

  test('C-TEN-56 keyboard only: type the name, Tab to Delete, Enter', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-delkbd')
    await rowAction(page, tenant.name, 'Delete Tenant')
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await settleAnimations(page)
    await dialog.getByRole('textbox').focus()
    await page.keyboard.type(tenant.name)
    await expect(dialog.getByRole('textbox')).toHaveValue(tenant.name)
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeEnabled()
    await page.keyboard.press('Tab') // Cancel
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Tenant deleted successfully')).toBeVisible()
    expect(await findTenants(operator, tenant.name)).toHaveLength(0)
  })

  test('C-TEN-57 axe scan and raw-key check: the row menu, the status dialog, the delete dialog and the toast', async ({ page, operator }) => {
    const tenant = await tenantIn(operator, 'active')
    const row = await openListingFor(page, tenant.name)
    await expectAccessible(page, '/tenants')
    await expectNoRawTranslationKeys(page, '/tenants')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'tenant row menu', { include: '[role="menu"]' })
    await page.getByRole('menuitem', { name: 'Deactivate Tenant' }).click()
    const dialog = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'deactivate tenant dialog', { include: '[role="alertdialog"], [role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate tenant dialog')
    await dialog.getByRole('button', { name: 'Deactivate Tenant' }).click()
    await expect(toast(page, 'Tenant status updated to Inactive')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
    await rowAction(page, tenant.name, 'Delete Tenant')
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'delete tenant dialog', { include: '[role="alertdialog"], [role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete tenant dialog')
  })
})
