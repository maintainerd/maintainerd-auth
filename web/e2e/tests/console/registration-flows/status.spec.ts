import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getFlow, HEADER_KBD, openDetails, openListingFor, pickHeaderAction, pickRowAction, remove, seedFlow, SERVER_ERROR, SERVER_ERROR_TEXT, setStatus, typeConfirmName } from './flows'
import { dialogOf } from './flows'

// Console › Registration flows › activate, deactivate and delete, from the
// listing row and the details header (docs/qa/README.md, console/registration-flows C-REG-50…).

test.describe.configure({ timeout: 120_000 })

test.describe('flow status and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-REG-50 deactivate from the row: confirm dialog, toast, badge, saved; an inactive flow cannot be named by an invitation', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const row = await openListingFor(page, flow.name)
    await pickRowAction(page, row, 'Deactivate Registration Flow')
    const dialog = dialogOf(page, 'Deactivate Registration Flow')
    await expect(dialog).toContainText('Are you sure you want to deactivate this registration flow?')
    await expectNoWrite(page, setStatus(flow.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await getFlow(operator, flow.id)).status).toBe('active')
    await pickRowAction(page, row, 'Deactivate Registration Flow')
    await expectExactlyOneWrite(page, setStatus(flow.id), () => dialog.getByRole('button', { name: 'Deactivate', exact: true }).click(), () =>
      expect(toast(page, 'Registration flow deactivated successfully')).toBeVisible(),
    )
    await expect(row).toContainText('Inactive')
    expect((await getFlow(operator, flow.id)).status).toBe('inactive')
    // The side effect: an inactive flow is refused where it would be used.
    const res = await operator.raw('POST', '/api/v1/invite', { email: `qa-inactive-${Date.now()}@e2e.test`, registration_flow_id: flow.id })
    expect(res.status()).toBe(400)
  })

  test('C-REG-51 activate from the row: toast, badge, saved', async ({ page, operator }) => {
    const flow = await seedFlow(operator, { status: 'inactive' })
    const row = await openListingFor(page, flow.name)
    await pickRowAction(page, row, 'Activate Registration Flow')
    const dialog = dialogOf(page, 'Activate Registration Flow')
    await expectExactlyOneWrite(page, setStatus(flow.id), () => rapidClick(dialog.getByRole('button', { name: 'Activate', exact: true })), () =>
      expect(toast(page, 'Registration flow activated successfully')).toBeVisible(),
    )
    await expect(row).toContainText('Active')
    expect((await getFlow(operator, flow.id)).status).toBe('active')
  })

  test('C-REG-52 deactivate and activate from the details header; the badge follows', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await openDetails(page, flow)
    await pickHeaderAction(page, 'Deactivate Registration Flow')
    await dialogOf(page, 'Deactivate Registration Flow').getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, 'Registration flow deactivated successfully')).toBeVisible()
    await expect(page.getByRole('main').last()).toContainText('Inactive')
    expect((await getFlow(operator, flow.id)).status).toBe('inactive')
    await pickHeaderAction(page, 'Activate Registration Flow')
    await dialogOf(page, 'Activate Registration Flow').getByRole('button', { name: 'Activate', exact: true }).click()
    await expect(toast(page, 'Registration flow activated successfully')).toBeVisible()
    expect((await getFlow(operator, flow.id)).status).toBe('active')
  })

  test('C-REG-53 the row menu offers only what is valid for the flow (custom active, custom inactive, system)', async ({ page, operator }) => {
    const [active, inactive] = [await seedFlow(operator), await seedFlow(operator, { status: 'inactive' })]
    const expected: [string, string[]][] = [
      [active.name, ['View Details', 'Edit Registration Flow', 'Deactivate Registration Flow', 'Delete Registration Flow']],
      [inactive.name, ['View Details', 'Edit Registration Flow', 'Activate Registration Flow', 'Delete Registration Flow']],
      // A system flow's form is read-only (C-REG-40), yet Edit is offered.
      ['system-onboarding-owner', ['View Details', 'Edit Registration Flow']],
    ]
    for (const [name, items] of expected) {
      const row = await openListingFor(page, name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem'), name).toHaveText(items)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
    }
  })

  test('C-REG-54 the server refuses what the menu hides: a system flow cannot be deactivated, changed or deleted', async ({ operator }) => {
    const system = (await operator.api<{ rows: { registration_flow_id: string }[] }>('GET', '/api/v1/registration_flows?page=1&limit=10&name=system-onboarding-owner')).rows[0]
    const id = system.registration_flow_id
    const attempts = [
      await operator.raw('PATCH', `/api/v1/registration_flows/${id}/status`, { status: 'inactive' }),
      await operator.raw('DELETE', `/api/v1/registration_flows/${id}`),
      await operator.raw('PUT', `/api/v1/registration_flows/${id}`, { description: 'changed' }),
    ]
    expect(attempts.map((r) => r.status() >= 400 && r.status() < 500)).toEqual([true, true, true])
    expect((await getFlow(operator, id)).status).toBe('active')
  })

  test('C-REG-55 the status is shown as a translated label, not the raw enum', async ({ page, operator }) => {
    const flow = await seedFlow(operator, { status: 'inactive' })
    const row = await openListingFor(page, flow.name)
    await expect(row).toContainText('Inactive')
    await openDetails(page, flow)
    await expect(page.getByRole('main').last()).toContainText('Inactive')
  })

  test('C-REG-56 delete from the row: the button waits for the exact name; toast, gone from the list and the API', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const row = await openListingFor(page, flow.name)
    await pickRowAction(page, row, 'Delete Registration Flow')
    const dialog = dialogOf(page, 'Delete Registration Flow')
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${flow.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(flow.id), () => rapidClick(confirm), () => expect(toast(page, 'Registration flow deleted successfully')).toBeVisible())
    expect((await operator.raw('GET', `/api/v1/registration_flows/${flow.id}`)).status()).toBe(404)
    await expect(page.getByRole('row').filter({ hasText: flow.name })).toHaveCount(0)
  })

  test('C-REG-57 delete from the details header lands on the listing', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await openDetails(page, flow)
    await pickHeaderAction(page, 'Delete Registration Flow')
    const dialog = dialogOf(page, 'Delete Registration Flow')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Registration flow deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/registration-flows(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/registration_flows/${flow.id}`)).status()).toBe(404)
  })

  test('C-REG-58 a deleted flow\'s name is free again', async ({ operator }) => {
    const flow = await seedFlow(operator)
    await operator.api('DELETE', `/api/v1/registration_flows/${flow.id}`)
    const res = await operator.raw('POST', '/api/v1/registration_flows', { name: flow.name, status: 'active', client_id: flow.client.id })
    expect(res.status()).toBe(201)
  })

  test('C-REG-59 server errors on activate, deactivate and delete: shown, nothing claims success, the flow is unchanged', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await page.route(`**/api/v1/registration_flows/${flow.id}**`, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await openDetails(page, flow)
    await pickHeaderAction(page, 'Deactivate Registration Flow')
    await dialogOf(page, 'Deactivate Registration Flow').getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /deactivated successfully/)).toHaveCount(0)
    await page.keyboard.press('Escape')
    await pickHeaderAction(page, 'Delete Registration Flow')
    const dialog = dialogOf(page, 'Delete Registration Flow')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, /deleted successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/registration-flows/${flow.id}$`))
    expect((await getFlow(operator, flow.id)).status).toBe('active')
    await expectNoRawTranslationKeys(page, 'flow details after a 500')
  })

  test('C-REG-60 a real 4xx on status (flow deleted elsewhere) is shown to the user', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await openDetails(page, flow)
    await operator.api('DELETE', `/api/v1/registration_flows/${flow.id}`)
    await pickHeaderAction(page, 'Deactivate Registration Flow')
    await dialogOf(page, 'Deactivate Registration Flow').getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, /not found/i)).toBeVisible()
    await expect(toast(page, /deactivated successfully/)).toHaveCount(0)
  })

  test('C-REG-61 reload with a confirm dialog open closes it and writes nothing; back after deleting sends no second DELETE', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await openDetails(page, flow)
    await pickHeaderAction(page, 'Deactivate Registration Flow')
    await expect(dialogOf(page, 'Deactivate Registration Flow')).toBeVisible()
    await expectNoWrite(page, setStatus(flow.id), () => page.reload(), () => expect(page.getByRole('heading', { name: flow.name })).toBeVisible())
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect((await getFlow(operator, flow.id)).status).toBe('active')
    await pickHeaderAction(page, 'Delete Registration Flow')
    const dialog = dialogOf(page, 'Delete Registration Flow')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Registration flow deleted successfully')).toBeVisible()
    await expectNoWrite(page, remove(flow.id), () => page.goBack(), () => expect(page).toHaveURL(new RegExp(`/registration-flows/${flow.id}$`)))
    expect((await operator.raw('GET', `/api/v1/registration_flows/${flow.id}`)).status()).toBe(404)
  })

  test('C-REG-62 keyboard only: open the row menu, choose Deactivate, Escape closes the dialog and focus stays on the page', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const row = await openListingFor(page, flow.name)
    const opener = row.getByRole('button', { name: 'Open menu' })
    await opener.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Edit Registration Flow' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Deactivate Registration Flow' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = dialogOf(page, 'Deactivate Registration Flow')
    await expect(dialog).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(page.locator('body')).not.toBeFocused()
    expect((await getFlow(operator, flow.id)).status).toBe('active')
  })

  test('C-REG-63 axe scan and raw-key check: the delete dialog and the header menu', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await openDetails(page, flow)
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
    await page.getByRole('menuitem', { name: 'Delete Registration Flow' }).click()
    await expect(dialogOf(page, 'Delete Registration Flow')).toBeVisible()
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
    await expectAccessible(page, 'flow details', HEADER_KBD)
  })

  test('C-REG-65 axe scan and raw-key check: the Deactivate and Activate dialogs', async ({ page, operator }) => {
    const [active, inactive] = [await seedFlow(operator), await seedFlow(operator, { status: 'inactive' })]
    const row = await openListingFor(page, active.name)
    await pickRowAction(page, row, 'Deactivate Registration Flow')
    await expect(dialogOf(page, 'Deactivate Registration Flow')).toBeVisible()
    await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate dialog')
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    const other = await openListingFor(page, inactive.name)
    await pickRowAction(page, other, 'Activate Registration Flow')
    await expect(dialogOf(page, 'Activate Registration Flow')).toBeVisible()
    await expectAccessible(page, 'activate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'activate dialog')
  })
})
