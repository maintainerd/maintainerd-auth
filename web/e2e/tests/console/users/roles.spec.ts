import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { openDetails } from './users'

// Console › Users › roles tab (docs/qa/README.md, console/users C-USR-50…59).

const assign = (id: string) => ({ method: 'POST', path: `/api/v1/users/${id}/roles` }) as const

test.describe('user roles', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-50 assign one role: toast, listed on the tab, saved', async ({ page, operator, seedUser }) => {
    const [user, role] = [await seedUser(), await operator.role([], 'qa-assign')]
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expect(dialog).toContainText('1 role selected')
    await dialog.getByRole('button', { name: 'Assign Roles' }).click()
    await expect(toast(page, '1 role assigned successfully')).toBeVisible()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('tabpanel', { name: 'Roles' })).toContainText(role.name)
    expect((await operator.userRoles(user.id)).map((r) => r.name)).toContain(role.name)
  })

  test('C-USR-51 nothing selected: Assign is disabled; already-assigned roles are not offered', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-held')
    const user = await seedUser({ roleIds: [role.id] })
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await expect(dialog.getByRole('button', { name: 'Assign Roles' })).toBeDisabled()
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await expect(dialog.getByRole('checkbox')).toHaveCount(0)
    await expect(dialog).toContainText('No roles found matching your search')
  })

  test('C-USR-52 double click on Assign: one POST', async ({ page, operator, seedUser }) => {
    knownBug('UIX-219', 'Assign Roles accepts a second click while the first POST is in flight')
    const [user, role] = [await seedUser(), await operator.role([], 'qa-dbl-role')]
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expectExactlyOneWrite(
      page,
      assign(user.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Assign Roles' })),
      () => expect(toast(page, '1 role assigned successfully')).toBeVisible(),
    )
  })

  test('C-USR-53 remove a role: confirm, toast, gone, the role itself kept', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-remove')
    const user = await seedUser({ roleIds: [role.id] })
    await openDetails(page, user, 'roles')
    const panel = page.getByRole('tabpanel', { name: 'Roles' })
    const item = panel.getByRole('button', { name: new RegExp(`^${role.name} `) })
    await item.getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Remove from User' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove Role from User' })
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: `/api/v1/users/${user.id}/roles/${role.id}` },
      () => rapidClick(dialog.getByRole('button', { name: 'Remove' })),
      () => expect(toast(page, `Role "${role.name}" removed successfully`)).toBeVisible(),
    )
    await expect(panel).not.toContainText(role.name)
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(200)
  })

  test('C-USR-54 more roles than one request allows (Select All over 10): the server\'s refusal is shown', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    // The dialog lists the first 100 roles; make sure at least 11 are on offer.
    for (let i = 0; i < 11; i++) await operator.role([], 'qa-bulk')
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await dialog.getByRole('button', { name: 'Select All' }).click()
    const res = await expectExactlyOneWrite(page, assign(user.id), () => dialog.getByRole('button', { name: 'Assign Roles' }).click(), () =>
      expect(page.locator('.Toastify__toast')).toBeVisible(),
    )
    expect(res.status()).toBe(400)
    await expect(dialog).toBeVisible()
    await expectNoRawTranslationKeys(page, 'assign-roles refusal')
    expect(await operator.userRoles(user.id)).toHaveLength(1) // only the default "registered"
  })

  test('C-USR-55 server error on assign: shown, the dialog keeps the selection', async ({ page, operator, seedUser }) => {
    const [user, role] = [await seedUser(), await operator.role([], 'qa-500-role')]
    await page.route(`**/api/v1/users/${user.id}/roles`, (route) =>
      route.request().method() === 'POST' ? route.fulfill({ status: 500, json: { success: false, error: 'Internal server error' } }) : route.fallback(),
    )
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await dialog.getByRole('button', { name: 'Assign Roles' }).click()
    await expect(toast(page, /Internal server error|went wrong|try again/i)).toBeVisible()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).toBeChecked()
  })

  test('C-USR-56 a role of another tenant cannot be assigned through the API', async ({ operator, seedUser, otherTenant }) => {
    const user = await seedUser()
    const foreign = await operator.api<{ rows: { role_id: string; name: string }[] }>(
      'GET',
      `/api/v1/admin/tenants/${otherTenant.tenant.id}/roles?page=1&limit=10`,
    )
    const res = await operator.raw('POST', `/api/v1/users/${user.id}/roles`, { role_ids: [foreign.rows[0].role_id] })
    expect([400, 404]).toContain(res.status())
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(foreign.rows[0].role_id)
  })

  test('C-USR-57 keyboard only: open the dialog, search, tick, assign', async ({ page, operator, seedUser }) => {
    const [user, role] = [await seedUser(), await operator.role([], 'qa-kbd-role')]
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).focus()
    await page.keyboard.type(role.name)
    const box = dialog.getByRole('checkbox', { name: new RegExp(role.name) })
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await dialog.getByRole('button', { name: 'Assign Roles' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, '1 role assigned successfully')).toBeVisible()
    expect((await operator.userRoles(user.id)).map((r) => r.name)).toContain(role.name)
  })

  test('C-USR-58 axe scan and raw-key check: roles tab and assign dialog', async ({ page, operator, seedUser }) => {
    knownBug('UIX-220', 'each role row is a role=button that contains the "Open menu" button (axe nested-interactive)')
    const role = await operator.role([], 'qa-a11y-role')
    const user = await seedUser({ roleIds: [role.id] })
    await openDetails(page, user, 'roles')
    await expect(page.getByRole('tabpanel', { name: 'Roles' })).toContainText(role.name)
    await expectAccessible(page, 'roles tab', { include: '[role="tabpanel"]' })
    await expectNoRawTranslationKeys(page, 'roles tab')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    await expect(page.getByRole('dialog', { name: 'Assign Roles to User' }).getByRole('checkbox').first()).toBeVisible()
    await expectAccessible(page, 'assign dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'assign dialog')
  })

  test('C-USR-59 closing the dialog sends nothing', async ({ page, operator, seedUser }) => {
    const [user, role] = [await seedUser(), await operator.role([], 'qa-close')]
    await openDetails(page, user, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to User' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expectNoWrite(page, assign(user.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
  })
})
