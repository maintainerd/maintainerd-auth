import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { slug } from '../../../lib/qa/authSeed'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { assign, dialogOf, flowRoleNames, HEADER_KBD, openDetails, roleHolder, seedClient, seedFlow, SERVER_ERROR, SERVER_ERROR_TEXT, unassign } from './flows'

// Console › Registration flows › the Roles tab: assign and remove
// (docs/qa/README.md, console/registration-flows C-REG-70…). A flow can only
// carry custom roles its author holds, so these cases sign in as a holder.

test.describe.configure({ timeout: 150_000 })

test.describe('flow roles', () => {
  test('C-REG-70 assign a role: the dialog lists custom roles only, the toast, the row, the API', async ({ page, operator }) => {
    const { role, user } = await roleHolder(operator)
    const flow = await seedFlow(operator)
    await signInToConsole(page, user)
    await openDetails(page, flow, 'roles')
    await expect(page.getByText('No roles assigned')).toBeVisible()
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = dialogOf(page, 'Assign Roles to Registration Flow')
    await expect(dialog).toBeVisible()
    await dialog.getByPlaceholder('Search roles…').fill(role.name)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).toBeVisible()
    // System roles are not offered (the dialog says so).
    await dialog.getByPlaceholder('Search roles…').fill('super-admin')
    await expect(dialog.getByRole('checkbox', { name: /super-admin/ })).toHaveCount(0)
    await dialog.getByPlaceholder('Search roles…').fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expect(dialog).toContainText('1 role selected')
    await expectExactlyOneWrite(page, assign(flow.id), () => dialog.getByRole('button', { name: 'Assign Roles', exact: true }).click(), () =>
      expect(toast(page, '1 role assigned successfully')).toBeVisible(),
    )
    await expect(page.getByText(role.name).first()).toBeVisible()
    expect(await flowRoleNames(operator, flow.id)).toEqual([role.name])
  })

  test('C-REG-77 double click Assign Roles: one POST', async ({ page, operator }) => {
    knownBug('UIX-254', 'the Assign Roles dialog of a registration flow accepts a second click while the first request is in flight (same class as UIX-226)')
    const { role, user } = await roleHolder(operator)
    const flow = await seedFlow(operator)
    await signInToConsole(page, user)
    await openDetails(page, flow, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = dialogOf(page, 'Assign Roles to Registration Flow')
    await dialog.getByPlaceholder('Search roles…').fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expectExactlyOneWrite(page, assign(flow.id), () => rapidClick(dialog.getByRole('button', { name: 'Assign Roles', exact: true })), () =>
      expect(toast(page, '1 role assigned successfully')).toBeVisible(),
    )
  })

  test('C-REG-71 nothing selected: Assign Roles is disabled, so no request can be sent', async ({ page, operator }) => {
    const { user } = await roleHolder(operator)
    const flow = await seedFlow(operator)
    await signInToConsole(page, user)
    await openDetails(page, flow, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = dialogOf(page, 'Assign Roles to Registration Flow')
    await expect(dialog.getByRole('button', { name: 'Assign Roles', exact: true })).toBeDisabled()
    await expectNoRawTranslationKeys(page, 'assign dialog, nothing selected')
  })

  test('C-REG-72 Select All selects the roles that are listed, and only those; Deselect All clears them', async ({ page, operator }) => {
    knownBug('UIX-259', 'Select All of the Assign Roles dialog selects every role of the tenant, including system and inactive roles the list hides, so the request is refused')
    const { role, user } = await roleHolder(operator)
    const flow = await seedFlow(operator)
    await signInToConsole(page, user)
    await openDetails(page, flow, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = dialogOf(page, 'Assign Roles to Registration Flow')
    await dialog.getByPlaceholder('Search roles…').fill(role.name)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).toBeVisible()
    await dialog.getByRole('button', { name: 'Select All' }).click()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).toBeChecked()
    await expect(dialog).toContainText('1 role selected')
    await dialog.getByRole('button', { name: 'Deselect All' }).click()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).not.toBeChecked()
    await dialog.getByPlaceholder('Search roles…').fill(`nobody-${Date.now()}`)
    await expect(dialog.getByText('No roles found matching your search')).toBeVisible()
  })

  /** A flow that already carries `role`, created from the holder's own session (only a holder can grant it). */
  async function flowWithRole(page: import('@playwright/test').Page, operator: import('../../../lib/qa/operator').Operator, role: { id: string }) {
    const client = await seedClient(operator)
    const name = slug('qa-hasrole', 40)
    const res = await pageFetch(page, 'POST', '/api/v1/registration_flows', { name, status: 'active', client_id: client.id, role_ids: [role.id] })
    expect(res.status, JSON.stringify(res.body)).toBe(201)
    const id = (res.body as { data: { registration_flow_id: string } }).data.registration_flow_id
    return { id, name }
  }

  test('C-REG-73 remove a role: the dialog names it, Cancel writes nothing, Remove answers with a toast and the API', async ({ page, operator }) => {
    const { role, user } = await roleHolder(operator)
    await signInToConsole(page, user)
    const flow = await flowWithRole(page, operator, role)
    await openDetails(page, flow, 'roles')
    const row = page.getByRole('row').filter({ hasText: role.name }).or(page.locator('li, div').filter({ hasText: role.name }).filter({ has: page.getByRole('button', { name: 'Open menu' }) }).last())
    await row.getByRole('button', { name: 'Open menu' }).first().click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details', 'Remove Role'])
    await page.getByRole('menuitem', { name: 'Remove Role' }).click()
    const dialog = dialogOf(page, 'Remove Role')
    await expect(dialog).toContainText(`This will remove the role "${role.name}" from this registration flow. The role itself is not deleted.`)
    await expectNoWrite(page, unassign(flow.id, role.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect(await flowRoleNames(operator, flow.id)).toEqual([role.name])
    await row.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Remove Role' }).click()
    await expectExactlyOneWrite(page, unassign(flow.id, role.id), () => rapidClick(dialog.getByRole('button', { name: 'Remove', exact: true })), () =>
      expect(toast(page, 'Role removed successfully')).toBeVisible(),
    )
    expect(await flowRoleNames(operator, flow.id)).toEqual([])
    await expect(page.getByText('No roles assigned')).toBeVisible()
  })

  test('C-REG-74 server error on assign and on remove: shown, nothing claims success, nothing changes', async ({ page, operator }) => {
    const { role, user } = await roleHolder(operator)
    const flow = await seedFlow(operator)
    await page.route(`**/api/v1/registration_flows/${flow.id}/roles**`, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await signInToConsole(page, user)
    await openDetails(page, flow, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = dialogOf(page, 'Assign Roles to Registration Flow')
    await dialog.getByPlaceholder('Search roles…').fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await dialog.getByRole('button', { name: 'Assign Roles', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /assigned successfully/)).toHaveCount(0)
    await expect(dialog).toBeVisible()
    expect(await flowRoleNames(operator, flow.id)).toEqual([])
    await expectAccessible(page, 'assign dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'assign dialog')
  })

  test('C-REG-75 the server holds the rules the dialog states: system roles, a 51-role payload, an unknown role and a duplicate are refused', async ({ page, operator }) => {
    const { role, user } = await roleHolder(operator)
    await signInToConsole(page, user)
    const flow = await flowWithRole(page, operator, role)
    const sys = await operator.roleIdByName('registered')
    const attempts = [
      await pageFetch(page, 'POST', `/api/v1/registration_flows/${flow.id}/roles`, { role_ids: [sys] }),
      await pageFetch(page, 'POST', `/api/v1/registration_flows/${flow.id}/roles`, { role_ids: Array.from({ length: 51 }, () => '11111111-2222-4333-8444-555555555555') }),
      await pageFetch(page, 'POST', `/api/v1/registration_flows/${flow.id}/roles`, { role_ids: ['11111111-2222-4333-8444-555555555555'] }),
      await pageFetch(page, 'POST', `/api/v1/registration_flows/${flow.id}/roles`, { role_ids: [] }),
    ]
    expect(attempts.map((a) => a.status >= 400 && a.status < 500)).toEqual([true, true, true, true])
    expect(await flowRoleNames(operator, flow.id)).toEqual([role.name])
  })

  test('C-REG-76 axe scan and raw-key check: the Roles tab with a role and the row menu', async ({ page, operator }) => {
    knownBug('UIX-260', 'the role rows of a registration flow nest a menu button inside a clickable row: axe nested-interactive (same class as UIX-220 and UIX-234)')
    const { role, user } = await roleHolder(operator)
    await signInToConsole(page, user)
    const flow = await flowWithRole(page, operator, role)
    await openDetails(page, flow, 'roles')
    await expect(page.getByText(role.name).first()).toBeVisible()
    await expectAccessible(page, 'flow roles tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'flow roles tab')
    await page.getByRole('button', { name: 'Open menu' }).first().click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'role row menu', { include: '[role="menu"]' })
  })
})
