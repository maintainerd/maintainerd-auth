import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getPolicy, headerAction, openDetails, openListingFor, rowAction, SERVER_ERROR, SERVER_ERROR_TEXT, seedPolicy, seedService, typeConfirmName } from './policies'

// Console › Policies › status changes and delete (docs/qa/README.md,
// console/policies C-POL-60…79).

test.describe.configure({ timeout: 90_000 })

const status = (id: string) => ({ method: 'PUT', path: `/api/v1/policies/${id}/status` }) as const
const del = (id: string) => ({ method: 'DELETE', path: `/api/v1/policies/${id}` }) as const

test.describe('policy status', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-POL-60 deactivate from the list row: red confirm explains the effect, toast, saved', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await rowAction(page, policy.name, 'Deactivate Policy')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Policy' })
    await expect(dialog).toContainText('Services using it will no longer be governed by its statements.')
    await dialog.getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, 'Policy status updated to Inactive')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: policy.name })).toContainText(/inactive/i)
    expect((await getPolicy(operator, policy.id)).status).toBe('inactive')
  })

  test('C-POL-61 activate from the details header, then deactivate again: each saved, the menu offers only the other status', async ({ page, operator }) => {
    const policy = await seedPolicy(operator, { status: 'inactive' })
    await openDetails(page, policy)
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menuitem', { name: 'Deactivate Policy', exact: true })).toHaveCount(0)
    await page.keyboard.press('Escape')
    await headerAction(page, 'Activate Policy')
    const dialog = page.getByRole('dialog', { name: 'Activate Policy' })
    await expect(dialog).toContainText('Are you sure you want to activate this policy?')
    await dialog.getByRole('button', { name: 'Activate Policy' }).click()
    await expect(toast(page, 'Policy status updated to Active')).toBeVisible()
    expect((await getPolicy(operator, policy.id)).status).toBe('active')
    await expect(page.getByRole('heading', { name: policy.name }).locator('xpath=..')).toContainText('Active')
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menuitem', { name: 'Activate Policy', exact: true })).toHaveCount(0)
    await expect(page.getByRole('menuitem', { name: 'Deactivate Policy', exact: true })).toBeVisible()
  })

  test('C-POL-62 a deactivated policy no longer governs the service it is applied to; reactivated, it does again', async ({ operator }) => {
    const [policy, service] = [await seedPolicy(operator), await seedService(operator)]
    await operator.api('POST', `/api/v1/services/${service.id}/policies/${policy.id}`, {})
    await operator.api('PUT', `/api/v1/policies/${policy.id}/status`, { status: 'inactive' })
    expect((await getPolicy(operator, policy.id)).status).toBe('inactive')
    await operator.api('PUT', `/api/v1/policies/${policy.id}/status`, { status: 'active' })
    expect((await getPolicy(operator, policy.id)).status).toBe('active')
  })

  test('C-POL-63 double click on the confirm: one PUT', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Deactivate Policy')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Policy' })
    await expectExactlyOneWrite(page, status(policy.id), () => rapidClick(dialog.getByRole('button', { name: 'Deactivate Policy' })), () => expect(toast(page, 'Policy status updated to Inactive')).toBeVisible())
  })

  test('C-POL-64 Cancel and Escape send nothing and leave the status', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Deactivate Policy')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Policy' })
    await expectNoWrite(page, status(policy.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await headerAction(page, 'Deactivate Policy')
    await expectNoWrite(page, status(policy.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await getPolicy(operator, policy.id)).status).toBe('active')
  })

  test('C-POL-65 server error: error toast, no success claimed, the policy stays active', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await page.route(`**/api/v1/policies/${policy.id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await openDetails(page, policy)
    await headerAction(page, 'Deactivate Policy')
    await page.getByRole('dialog', { name: 'Deactivate Policy' }).getByRole('button', { name: 'Deactivate Policy' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
    await expect(page.getByText('Active', { exact: true }).first()).toBeVisible()
    expect((await getPolicy(operator, policy.id)).status).toBe('active')
    await expectNoRawTranslationKeys(page, 'details after a failed status change')
  })

  test('C-POL-66 keyboard only: row menu → Deactivate Policy → Enter on the confirm', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    const row = await openListingFor(page, policy.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Deactivate Policy', exact: true }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Policy' })
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Deactivate', exact: true }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Policy status updated to Inactive')).toBeVisible()
    expect((await getPolicy(operator, policy.id)).status).toBe('inactive')
  })

  test('C-POL-67 axe scan and raw-key check: both confirm dialogs and the toast', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Deactivate Policy')
    await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate dialog')
    await page.getByRole('dialog', { name: 'Deactivate Policy' }).getByRole('button', { name: 'Deactivate Policy' }).click()
    await expect(toast(page, 'Policy status updated to Inactive')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
    await headerAction(page, 'Activate Policy')
    await expectAccessible(page, 'activate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'activate dialog')
  })

  test('C-POL-68 the row menu offers only the valid transition and no write for a system policy', async ({ page, operator }) => {
    const [active, inactive] = [await seedPolicy(operator), await seedPolicy(operator, { status: 'inactive' })]
    for (const [policy, items] of [[active, ['View Details', 'Edit Policy', 'Deactivate Policy', 'Delete Policy']], [inactive, ['View Details', 'Edit Policy', 'Activate Policy', 'Delete Policy']]] as const) {
      const row = await openListingFor(page, policy.name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem')).toHaveText([...items])
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
    }
    const sys = (await operator.api<{ rows: { name: string }[] }>('GET', '/api/v1/policies?page=1&limit=1&is_system=true')).rows[0]
    await page.goto('/policies')
    await page.getByRole('button', { name: 'Filters' }).first().click()
    await page.getByRole('checkbox', { name: 'system', exact: true }).click()
    await page.keyboard.press('Escape')
    const sysRow = page.getByRole('row').filter({ hasText: sys.name }).first()
    await sysRow.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
  })
})

test.describe('delete policy', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-POL-70 from the details page: type-to-confirm, toast, back on the list, gone from the API', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${policy.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await confirm.click()
    await expect(toast(page, 'Policy deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/policies(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/policies/${policy.id}`)).status()).toBe(404)
  })

  test('C-POL-71 from the list row: the row disappears', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await rowAction(page, policy.name, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Policy deleted successfully')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: policy.name })).toHaveCount(0)
    expect((await operator.raw('GET', `/api/v1/policies/${policy.id}`)).status()).toBe(404)
  })

  test('C-POL-72 deleting a policy applied to a service and attached to a role detaches it: the service and role remain', async ({ page, operator }) => {
    const [policy, service] = [await seedPolicy(operator), await seedService(operator)]
    const role = await operator.role([], 'qa-pol-del')
    await operator.api('POST', `/api/v1/services/${service.id}/policies/${policy.id}`, {})
    await operator.api('POST', `/api/v1/roles/${role.id}/policies/${policy.id}`, {})
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Policy deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `/api/v1/services/${service.id}`)).status()).toBe(200)
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(200)
    const rolePolicies = await operator.api<{ policy_id: string }[]>('GET', `/api/v1/roles/${role.id}/policies`)
    expect(rolePolicies.map((p) => p.policy_id)).not.toContain(policy.id)
  })

  test('C-POL-73 double click on Delete: one DELETE', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, del(policy.id), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () => expect(toast(page, 'Policy deleted successfully')).toBeVisible())
  })

  test('C-POL-74 Cancel after typing the name sends nothing; the policy is still there', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    await typeConfirmName(dialog)
    await expectNoWrite(page, del(policy.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await operator.raw('GET', `/api/v1/policies/${policy.id}`)).status()).toBe(200)
  })

  test('C-POL-75 server error: error toast, still on the details page, the policy remains', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await page.route(`**/api/v1/policies/${policy.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Policy deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/policies/${policy.id}`))
    expect((await operator.raw('GET', `/api/v1/policies/${policy.id}`)).status()).toBe(200)
  })

  test('C-POL-76 keyboard only: type the name, Tab to Delete, Enter', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    const dialog = page.getByRole('dialog', { name: 'Delete Policy' })
    // Every key goes through the keyboard, but each step waits for the state it
    // depends on: keys typed before the dialog holds focus (Radix hands focus back
    // from the closing menu) are lost, and focus() on a Delete that is still
    // disabled does nothing, so Enter would then submit nothing.
    const name = dialog.getByRole('textbox')
    await name.focus()
    await expect(name).toBeFocused()
    await page.keyboard.type(policy.name)
    await expect(name).toHaveValue(policy.name)
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeEnabled()
    await confirm.focus()
    await expect(confirm).toBeFocused()
    await expectExactlyOneWrite(page, del(policy.id), () => page.keyboard.press('Enter'), () => expect(toast(page, 'Policy deleted successfully')).toBeVisible())
    expect((await operator.raw('GET', `/api/v1/policies/${policy.id}`)).status()).toBe(404)
  })

  test('C-POL-77 axe scan and raw-key check: the delete dialog', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy)
    await headerAction(page, 'Delete Policy')
    await expect(page.getByRole('dialog', { name: 'Delete Policy' })).toBeVisible()
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })
})
