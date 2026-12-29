import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { chooseApi, permissionBox, HEADER_KBD, openDetails, rolePermissionNames, SERVER_ERROR, SERVER_ERROR_TEXT, seedApi, showPermissionNames } from './roles'

// Console › Roles › the Permissions tab: add and remove permissions
// (docs/qa/README.md, console/roles C-ROL-60…).

const add = (id: string) => ({ method: 'POST', path: `/api/v1/roles/${id}/permissions` }) as const

test.describe.configure({ timeout: 90_000 })

test.describe('role permissions', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-60 add two permissions of one API: toast, listed with the API, saved', async ({ page, operator }) => {
    const [role, api] = [await operator.role([], 'qa-addperm'), await seedApi(operator, 3)]
    await openDetails(page, role, 'permissions')
    await expect(page.getByRole('tabpanel', { name: 'Permissions' })).toContainText('No permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await chooseApi(page, dialog, api)
    for (const p of api.permissions.slice(0, 2)) await permissionBox(dialog, p.name).check()
    await expect(dialog).toContainText('2 permissions selected')
    await dialog.getByRole('button', { name: 'Add Permissions' }).click()
    await expect(toast(page, '2 permissions added successfully')).toBeVisible()
    await expect(dialog).toBeHidden()
    const panel = page.getByRole('tabpanel', { name: 'Permissions' })
    // The table says what the role can do; the list has the names and their API.
    for (const p of api.permissions.slice(0, 2)) await expect(panel.getByRole('table').getByRole('img', { name: p.name })).toBeVisible()
    await showPermissionNames(page)
    for (const p of api.permissions.slice(0, 2)) await expect(panel).toContainText(p.name)
    await expect(panel).not.toContainText(api.permissions[2].name)
    await expect(panel).toContainText(`API: ${api.displayName}`)
    expect(await rolePermissionNames(operator, role.id)).toEqual(api.permissions.slice(0, 2).map((p) => p.name).sort())
  })

  test('C-ROL-61 nothing ticked: Add Permissions is disabled and no request is sent; Select all ticks every offered permission', async ({ page, operator }) => {
    const [role, api] = [await operator.role([], 'qa-noperm'), await seedApi(operator, 3)]
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await expect(dialog.getByRole('button', { name: 'Add Permissions' })).toBeDisabled()
    await chooseApi(page, dialog, api)
    await expect(dialog.getByRole('button', { name: 'Add Permissions' })).toBeDisabled()
    await dialog.getByRole('checkbox', { name: 'Select all' }).check()
    await expect(dialog).toContainText('4 permissions selected')
    await expect(dialog.getByRole('button', { name: 'Add Permissions' })).toBeEnabled()
    await dialog.getByRole('checkbox', { name: 'Select all' }).uncheck()
    await expect(dialog.getByRole('button', { name: 'Add Permissions' })).toBeDisabled()
  })

  test('C-ROL-62 permissions the role already holds are not offered; the search narrows the list', async ({ page, operator }) => {
    const api = await seedApi(operator, 3)
    const role = await operator.role([], 'qa-held')
    await operator.api('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [api.permissions[0].id] })
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await chooseApi(page, dialog, api)
    await expect(permissionBox(dialog, api.permissions[1].name)).toBeVisible()
    await expect(permissionBox(dialog, api.permissions[0].name)).toHaveCount(0)
    await dialog.getByRole('textbox', { name: 'Search permissions…' }).fill('no-such-permission')
    await expect(dialog).toContainText('No permissions found matching your search')
  })

  test('C-ROL-63 double click on Add Permissions: one POST', async ({ page, operator }) => {
    const [role, api] = [await operator.role([], 'qa-dbladd'), await seedApi(operator, 1)]
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await chooseApi(page, dialog, api)
    await permissionBox(dialog, api.permissions[0].name).check()
    await expectExactlyOneWrite(
      page,
      add(role.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Add Permissions' })),
      () => expect(toast(page, '1 permission added successfully')).toBeVisible(),
    )
    expect(await rolePermissionNames(operator, role.id)).toEqual([api.permissions[0].name])
  })

  test('C-ROL-64 server error on add: shown, the dialog keeps the selection', async ({ page, operator }) => {
    const [role, api] = [await operator.role([], 'qa-add500'), await seedApi(operator, 1)]
    await page.route(`**/api/v1/roles/${role.id}/permissions`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await chooseApi(page, dialog, api)
    await permissionBox(dialog, api.permissions[0].name).check()
    await dialog.getByRole('button', { name: 'Add Permissions' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /added successfully/)).toHaveCount(0)
    await expect(permissionBox(dialog, api.permissions[0].name)).toBeChecked()
    await expect(dialog.getByRole('button', { name: 'Add Permissions' })).toBeEnabled()
    expect(await rolePermissionNames(operator, role.id)).toEqual([])
  })

  test('C-ROL-65 closing the dialog sends nothing, and reopening starts clean', async ({ page, operator }) => {
    const [role, api] = [await operator.role([], 'qa-closeperm'), await seedApi(operator, 1)]
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await chooseApi(page, dialog, api)
    await permissionBox(dialog, api.permissions[0].name).check()
    await expectNoWrite(page, add(role.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await page.getByRole('button', { name: 'Add Permission' }).click()
    await expect(dialog.getByRole('combobox').filter({ hasText: 'Select an API' })).toBeVisible()
    await expect(dialog.getByRole('checkbox')).toHaveCount(0)
  })

  test('C-ROL-66 remove a permission: confirm, toast, gone, the permission itself kept', async ({ page, operator }) => {
    const api = await seedApi(operator, 2)
    const role = await operator.role([], 'qa-rmperm')
    await operator.api('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: api.permissions.map((p) => p.id) })
    await openDetails(page, role, 'permissions')
    const panel = page.getByRole('tabpanel', { name: 'Permissions' })
    await showPermissionNames(page)
    await expect(panel).toContainText(api.permissions[0].name)
    await panel.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Remove Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove Permission' })
    const res = await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: new RegExp(`^/api/v1/roles/${role.id}/permissions/[0-9a-f-]+$`) },
      () => rapidClick(dialog.getByRole('button', { name: 'Remove' })),
      () => expect(toast(page, 'Permission removed from role successfully')).toBeVisible(),
    )
    expect(res.status()).toBe(200)
    expect(await rolePermissionNames(operator, role.id)).toHaveLength(1)
    await expect(panel.getByRole('button', { name: 'Open menu' })).toHaveCount(1)
    for (const permission of api.permissions) {
      expect((await operator.raw('GET', `/api/v1/permissions/${permission.id}`)).status()).toBe(200)
    }
  })

  test('C-ROL-67 server error on remove: shown, the permission stays listed', async ({ page, operator }) => {
    const api = await seedApi(operator, 1)
    const role = await operator.role([], 'qa-rm500')
    await operator.api('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [api.permissions[0].id] })
    await page.route(`**/api/v1/roles/${role.id}/permissions/*`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, role, 'permissions')
    const panel = page.getByRole('tabpanel', { name: 'Permissions' })
    await showPermissionNames(page)
    await panel.getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Remove Permission' }).click()
    await page.getByRole('dialog', { name: 'Remove Permission' }).getByRole('button', { name: 'Remove' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /removed from role successfully/)).toHaveCount(0)
    await expect(panel).toContainText(api.permissions[0].name)
    expect(await rolePermissionNames(operator, role.id)).toEqual([api.permissions[0].name])
  })

  test('C-ROL-68 cancelling the remove confirmation sends nothing', async ({ page, operator }) => {
    const api = await seedApi(operator, 1)
    const role = await operator.role([], 'qa-rmcancel')
    await operator.api('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [api.permissions[0].id] })
    await openDetails(page, role, 'permissions')
    const panel = page.getByRole('tabpanel', { name: 'Permissions' })
    await showPermissionNames(page)
    await panel.getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Remove Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove Permission' })
    await expectNoWrite(page, { method: 'DELETE', path: /\/permissions\// }, () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect(await rolePermissionNames(operator, role.id)).toEqual([api.permissions[0].name])
  })

  test('C-ROL-69 the API limits: an empty list, an invalid id and more than 200 ids are refused; adding a held permission again is harmless', async ({ operator }) => {
    const api = await seedApi(operator, 1)
    const role = await operator.role([], 'qa-permapi')
    const url = `/api/v1/roles/${role.id}/permissions`
    expect((await operator.raw('POST', url, { permissions: [] })).status()).toBe(400)
    expect((await operator.raw('POST', url, { permissions: ['not-a-uuid'] })).status()).toBe(400)
    const many = Array.from({ length: 201 }, () => api.permissions[0].id)
    expect((await operator.raw('POST', url, { permissions: many })).status()).toBe(400)
    expect((await operator.raw('POST', url, { permissions: [api.permissions[0].id] })).status()).toBe(200)
    expect([200, 409]).toContain((await operator.raw('POST', url, { permissions: [api.permissions[0].id] })).status())
    expect(await rolePermissionNames(operator, role.id)).toEqual([api.permissions[0].name])
  })

  test('C-ROL-70 a system role\'s permissions cannot be changed', async ({ operator }) => {
    const api = await seedApi(operator, 1)
    const system = await operator.roleIdByName('super-admin')
    const before = await rolePermissionNames(operator, system)
    const res = await operator.raw('POST', `/api/v1/roles/${system}/permissions`, { permissions: [api.permissions[0].id] })
    expect(res.status()).toBeGreaterThanOrEqual(400)
    expect(await rolePermissionNames(operator, system)).toEqual(before)
  })

  test('C-ROL-71 a permission granted to a role reaches the user holding it, and is gone once removed', async ({ page, operator, readyUser }) => {
    const role = await operator.role([], 'qa-effect')
    const holder = await readyUser({ roleIds: [role.id] })
    const apiPermission = await operator.api<{ rows: { permission_id: string }[] }>('GET', '/api/v1/permissions?page=1&limit=10&name=user:read')
    const readUsers = apiPermission.rows[0].permission_id
    await operator.api('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [readUsers] })
    // A fresh sign-in after the change carries the new access.
    await page.context().clearCookies()
    await signInToConsole(page, holder)
    expect((await pageFetch(page, 'GET', '/api/v1/users?page=1&limit=1')).status).toBe(200)
    await operator.api('DELETE', `/api/v1/roles/${role.id}/permissions/${readUsers}`)
    await page.context().clearCookies()
    await signInToConsole(page, holder)
    expect((await pageFetch(page, 'GET', '/api/v1/users?page=1&limit=1')).status).toBe(403)
  })

  test('C-ROL-72 keyboard only: open the dialog, pick the API, tick a permission, add', async ({ page, operator }) => {
    const [role, api] = [await operator.role([], 'qa-kbdperm'), await seedApi(operator, 1)]
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    const picker = dialog.getByRole('combobox').filter({ hasText: 'Select an API' })
    await picker.focus()
    await page.keyboard.press('Enter')
    await page.keyboard.type(api.displayName)
    // The search runs on the server: wait until the list has narrowed to the API typed.
    await expect(page.getByRole('option')).toHaveCount(1)
    await expect(page.getByRole('option', { name: new RegExp(api.displayName) })).toBeVisible()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await dialog.getByPlaceholder('Search permissions…').fill('webhook-endpoint')
    const box = permissionBox(dialog, api.permissions[0].name)
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await dialog.getByRole('button', { name: 'Add Permissions' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, '1 permission added successfully')).toBeVisible()
    expect(await rolePermissionNames(operator, role.id)).toEqual([api.permissions[0].name])
  })

  test('C-ROL-74 the API picker of the add dialog has an accessible name', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-pickername')
    await openDetails(page, role, 'permissions')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await expect(dialog.getByRole('combobox', { name: /Select API/ })).toBeVisible()
  })

  test('C-ROL-73 axe scan and raw-key check: the Permissions tab, the add dialog and the remove dialog', async ({ page, operator }) => {
    const api = await seedApi(operator, 2)
    const role = await operator.role([], 'qa-perma11y')
    await operator.api('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [api.permissions[0].id] })
    await openDetails(page, role, 'permissions')
    await expect(page.getByRole('tabpanel', { name: 'Permissions' }).getByRole('table')).toBeVisible()
    await expectAccessible(page, 'permissions tab, table', { ...HEADER_KBD })
    await expectNoRawTranslationKeys(page, 'permissions tab, table')
    await showPermissionNames(page)
    await expect(page.getByRole('tabpanel', { name: 'Permissions' })).toContainText(api.permissions[0].name)
    await expectAccessible(page, 'permissions tab, list', { ...HEADER_KBD })
    await expectNoRawTranslationKeys(page, 'permissions tab, list')
    await page.getByRole('button', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Permissions to Role' })
    await chooseApi(page, dialog, api)
    await expect(permissionBox(dialog, api.permissions[1].name)).toBeVisible()
    await expectAccessible(page, 'add permissions dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'add permissions dialog')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await page.getByRole('tabpanel', { name: 'Permissions' }).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Remove Permission' }).click()
    await expectAccessible(page, 'remove permission dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'remove permission dialog')
  })
})
