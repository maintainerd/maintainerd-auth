import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getRole, headerAction, openDetails, openListingFor, rowAction, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName } from './roles'

// Console › Roles › activate, deactivate and delete, from the listing row and
// the details header (docs/qa/README.md, console/roles C-ROL-40…).

const setStatus = (id: string) => ({ method: 'PUT', path: `/api/v1/roles/${id}/status` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/roles/${id}` }) as const

test.describe.configure({ timeout: 90_000 })

test.describe('role status and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-40 deactivate from the row: the dialog explains the effect; toast, badge, saved', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-deact')
    await rowAction(page, role.name, 'Deactivate Role')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Role' })
    await expect(dialog).toContainText('It can no longer be assigned to users.')
    await dialog.getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Role status updated to inactive')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: role.name })).toContainText(/inactive/i)
    expect((await getRole(operator, role.id)).status).toBe('inactive')
  })

  test('C-ROL-56 a deactivated role can no longer be assigned to users, as the dialog promises', async ({ operator, seedUser }) => {
    knownBug('IAM-035', 'POST /users/{id}/roles accepts an inactive role, although "Deactivate Role" says it can no longer be assigned')
    const role = await operator.role([], 'qa-noassign')
    await operator.api('PUT', `/api/v1/roles/${role.id}/status`, { status: 'inactive' })
    const user = await seedUser()
    const res = await operator.raw('POST', `/api/v1/users/${user.id}/roles`, { role_ids: [role.id] })
    expect(res.status(), 'assigning an inactive role').toBeGreaterThanOrEqual(400)
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(role.id)
  })

  test('C-ROL-57 a deactivated role grants nothing: its holder loses the access on the next sign-in', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['user:read'], 'qa-inactgrant')
    const holder = await readyUser({ roleIds: [role.id] })
    await page.context().clearCookies()
    await signInToConsole(page, holder)
    expect((await pageFetch(page, 'GET', '/api/v1/users?page=1&limit=1')).status).toBe(200)
    await operator.api('PUT', `/api/v1/roles/${role.id}/status`, { status: 'inactive' })
    await page.context().clearCookies()
    await signInToConsole(page, holder)
    expect((await pageFetch(page, 'GET', '/api/v1/users?page=1&limit=1')).status).toBe(403)
  })

  test('C-ROL-41 activate from the row: toast, saved', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-act')
    await operator.api('PUT', `/api/v1/roles/${role.id}/status`, { status: 'inactive' })
    await rowAction(page, role.name, 'Activate Role')
    const dialog = page.getByRole('dialog', { name: 'Activate Role' })
    await dialog.getByRole('button', { name: 'Activate' }).click()
    await expect(toast(page, 'Role status updated to active')).toBeVisible()
    expect((await getRole(operator, role.id)).status).toBe('active')
  })

  test('C-ROL-42 the row menu offers only the actions valid for the role (custom, inactive, default, system)', async ({ page, operator }) => {
    const custom = await operator.role([], 'qa-menu-a')
    const inactive = await operator.role([], 'qa-menu-i')
    await operator.api('PUT', `/api/v1/roles/${inactive.id}/status`, { status: 'inactive' })
    const expected: [string, string[]][] = [
      [custom.name, ['View Details', 'Edit Role', 'Deactivate Role', 'Delete Role']],
      [inactive.name, ['View Details', 'Edit Role', 'Activate Role', 'Delete Role']],
      ['registered', ['View Details', 'Edit Role']], // the default role: not deactivatable, not deletable
      ['super-admin', ['View Details', 'Edit Role']], // a system role
    ]
    for (const [name, items] of expected) {
      const row = await openListingFor(page, name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem'), name).toHaveText(items)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
    }
  })

  test('C-ROL-43 the server refuses what the menu hides: system and default roles cannot be changed, deactivated or deleted', async ({ operator }) => {
    const system = await operator.roleIdByName('super-admin')
    const def = await operator.roleIdByName('registered')
    const attempts = [
      await operator.raw('PUT', `/api/v1/roles/${system}/status`, { status: 'inactive' }),
      await operator.raw('DELETE', `/api/v1/roles/${system}`),
      await operator.raw('PUT', `/api/v1/roles/${system}`, { name: 'super-admin', description: 'changed', status: 'active' }),
      await operator.raw('PUT', `/api/v1/roles/${def}/status`, { status: 'inactive' }),
      await operator.raw('DELETE', `/api/v1/roles/${def}`),
    ]
    expect(attempts.map((r) => r.status() >= 400 && r.status() < 500)).toEqual([true, true, true, true, true])
    expect((await getRole(operator, system)).description).toBe('Full system access with all permissions')
    expect((await getRole(operator, def)).status).toBe('active')
  })

  test('C-ROL-44 deactivate and activate from the details header', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-hdr')
    await openDetails(page, role)
    await headerAction(page, 'Deactivate Role')
    await page.getByRole('dialog', { name: 'Deactivate Role' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Role status updated to inactive')).toBeVisible()
    expect((await getRole(operator, role.id)).status).toBe('inactive')
    await headerAction(page, 'Activate Role')
    const dialog = page.getByRole('dialog', { name: 'Activate Role' })
    await expect(dialog).toContainText('It can be assigned to users again.')
    await dialog.getByRole('button', { name: 'Activate' }).click()
    await expect(toast(page, 'Role status updated to active')).toBeVisible()
    expect((await getRole(operator, role.id)).status).toBe('active')
  })

  test('C-ROL-45 status is shown as a translated label, not the raw enum', async ({ page, operator }) => {
    knownBug('UIX-218', 'status badges, the status filter and the status toast print the API enum ("inactive") instead of catalog copy')
    const role = await operator.role([], 'qa-badge')
    await operator.api('PUT', `/api/v1/roles/${role.id}/status`, { status: 'inactive' })
    const row = await openListingFor(page, role.name)
    await expect(row).toContainText('Inactive')
    await openDetails(page, role)
    await expect(page.getByRole('main').last()).toContainText('Inactive')
  })

  test('C-ROL-46 delete from the row: the button waits for the exact name; toast, gone from the list and the API', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-del')
    await rowAction(page, role.name, 'Delete Role')
    const dialog = page.getByRole('dialog', { name: 'Delete Role' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${role.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(role.id), () => confirm.click(), () => expect(toast(page, 'Role deleted successfully')).toBeVisible())
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(404)
    await expect(page.getByRole('row').filter({ hasText: role.name })).toHaveCount(0)
  })

  test('C-ROL-47 delete from the details header lands on /roles', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-delhdr')
    await openDetails(page, role)
    await headerAction(page, 'Delete Role')
    const dialog = page.getByRole('dialog', { name: 'Delete Role' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Role deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/roles(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(404)
  })

  test('C-ROL-48 deleting a role held by a user takes the access away from the user', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-delheld')
    const user = await seedUser({ roleIds: [role.id] })
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).toContain(role.id)
    await rowAction(page, role.name, 'Delete Role')
    const dialog = page.getByRole('dialog', { name: 'Delete Role' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Role deleted successfully')).toBeVisible()
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(role.id)
  })

  test('C-ROL-49 double click on the status confirm: one PUT', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-dblstat')
    await rowAction(page, role.name, 'Deactivate Role')
    const confirm = page.getByRole('dialog', { name: 'Deactivate Role' }).getByRole('button', { name: 'Deactivate' })
    await expectExactlyOneWrite(page, setStatus(role.id), () => rapidClick(confirm), () => expect(toast(page, 'Role status updated to inactive')).toBeVisible())
  })

  test('C-ROL-50 double click on Delete: one DELETE (row and header)', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-dbldel')
    await rowAction(page, role.name, 'Delete Role')
    const dialog = page.getByRole('dialog', { name: 'Delete Role' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(
      page,
      remove(role.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })),
      () => expect(toast(page, 'Role deleted successfully')).toBeVisible(),
    )
    const second = await operator.role([], 'qa-dbldel2')
    await openDetails(page, second)
    await headerAction(page, 'Delete Role')
    const headerDialog = page.getByRole('dialog', { name: 'Delete Role' })
    await typeConfirmName(headerDialog)
    await expectExactlyOneWrite(
      page,
      remove(second.id),
      () => rapidClick(headerDialog.getByRole('button', { name: 'Delete', exact: true })),
      () => expect(page).toHaveURL(/\/roles(\?|$)/),
    )
  })

  test('C-ROL-51 Cancel and Escape send nothing and leave the role as it was', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-cancel')
    await rowAction(page, role.name, 'Deactivate Role')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Role' })
    await expectNoWrite(page, setStatus(role.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, role.name, 'Deactivate Role')
    await expectNoWrite(page, setStatus(role.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    await rowAction(page, role.name, 'Delete Role')
    const del = page.getByRole('dialog', { name: 'Delete Role' })
    await typeConfirmName(del)
    await expectNoWrite(page, remove(role.id), () => del.getByRole('button', { name: 'Cancel' }).click(), () => expect(del).toBeHidden())
    expect((await getRole(operator, role.id)).status).toBe('active')
  })

  test('C-ROL-52 server error on status and on delete: shown, nothing claims success, the role stays', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-stat500')
    await page.route(`**/api/v1/roles/${role.id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await page.route(`**/api/v1/roles/${role.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, role)
    await headerAction(page, 'Deactivate Role')
    await page.getByRole('dialog', { name: 'Deactivate Role' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
    await expect(page.getByRole('dialog')).toBeHidden()
    await headerAction(page, 'Delete Role')
    const dialog = page.getByRole('dialog', { name: 'Delete Role' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT).last()).toBeVisible()
    await expect(toast(page, 'Role deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/roles/${role.id}`))
    expect((await getRole(operator, role.id)).status).toBe('active')
  })

  test('C-ROL-53 keyboard only: row menu, Deactivate, confirm with the keyboard', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-kbdstat')
    const row = await openListingFor(page, role.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Edit Role' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Deactivate Role' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Role' })
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Deactivate' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Role status updated to inactive')).toBeVisible()
    expect((await getRole(operator, role.id)).status).toBe('inactive')
  })

  test('C-ROL-54 keyboard only: type the name, Tab to Delete, Enter', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-kbddel')
    await openDetails(page, role)
    await page.getByRole('button', { name: 'Open actions' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Delete Role' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Delete Role' })
    await dialog.getByRole('textbox').focus()
    await page.keyboard.type(role.name)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Role deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(404)
  })

  test('C-ROL-55 axe scan and raw-key check: deactivate dialog, delete dialog and the toast', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-stata11y')
    await rowAction(page, role.name, 'Deactivate Role')
    await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate dialog')
    await page.getByRole('dialog', { name: 'Deactivate Role' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Role status updated to inactive')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
    await rowAction(page, role.name, 'Delete Role')
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })
})
