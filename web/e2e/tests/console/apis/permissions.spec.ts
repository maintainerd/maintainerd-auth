import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { apiPermissions, hex, HEADER_KBD, openDetails, PermissionDialog, permissionAction, permissionItem, seedApi, seedPermission, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName } from './apis'

// Console › APIs › permission management on the details Permissions tab
// (docs/qa/README.md, console/apis C-API-70…89).

test.describe.configure({ timeout: 90_000 })
const CREATE = { method: 'POST', path: '/api/v1/permissions' } as const
const one = (id: string) => ({ method: 'PUT', path: `/api/v1/permissions/${id}` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/permissions/${id}` }) as const
const newName = () => `qa${hex(6)}:read`

test.describe('api permissions', () => {
  test.beforeEach(async ({ page, admin }) => { await signInToConsole(page, admin) })

  test('C-API-70 add a permission: saved as entered, listed on the tab, owned by the API', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    const name = newName()
    await dialog.fill({ name, description: 'read things' })
    await dialog.chooseStatus('Inactive')
    await dialog.create.click()
    await expect(toast(page, 'Permission created successfully')).toBeVisible()
    await expect(dialog.dialog).toBeHidden()
    const item = permissionItem(page, name)
    await expect(item).toContainText('read things')
    await expect(item).toContainText(/inactive/i)
    expect(await apiPermissions(operator, api.id)).toMatchObject([{ name, description: 'read things', status: 'inactive', is_system: false }])
  })

  test('C-API-71 edit a permission: the dialog is pre-filled; name, description and status are saved', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await openDetails(page, api)
    await permissionAction(page, permission.name, 'Edit Permission')
    const dialog = new PermissionDialog(page)
    await expect(dialog.name).toHaveValue(permission.name)
    await expect(dialog.description).toHaveValue(permission.description)
    const renamed = newName()
    await dialog.fill({ name: renamed, description: 'edited' })
    await dialog.chooseStatus('Inactive')
    await dialog.update.click()
    await expect(toast(page, 'Permission updated successfully')).toBeVisible()
    await expect(permissionItem(page, renamed)).toContainText('edited')
    expect(await apiPermissions(operator, api.id)).toMatchObject([{ permission_id: permission.permission_id, name: renamed, description: 'edited', status: 'inactive' }])
  })

  test('C-API-72 delete a permission: type-to-confirm its name, toast, gone from the tab and the API', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const [keep, drop] = [await seedPermission(operator, api.id), await seedPermission(operator, api.id)]
    await openDetails(page, api)
    await permissionAction(page, drop.name, 'Delete Permission')
    const dialog = page.getByRole('dialog', { name: 'Delete Permission' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(dialog).toContainText(drop.name)
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(keep.name)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await confirm.click()
    await expect(toast(page, 'Permission deleted successfully')).toBeVisible()
    await expect(permissionItem(page, drop.name)).toHaveCount(0)
    await expect(permissionItem(page, keep.name)).toHaveCount(1)
    expect((await apiPermissions(operator, api.id)).map((p) => p.name)).toEqual([keep.name])
  })

  test('C-API-73 required fields empty: inline errors, no request', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    await expectNoWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.error('Permission Name')).toBeVisible())
    await expect(dialog.error('Permission Name')).toHaveText('Permission name is required')
    await expect(dialog.error('Description')).toHaveText('Description is required')
    await expect(dialog.name).toHaveAttribute('aria-invalid', 'true')
    await expect(dialog.description).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-API-74 invalid names: capitals, no colon, empty segment, spaces, double separators', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    const pattern = 'Permission name must be lowercase colon-separated segments, e.g. users:read or users:read:own'
    for (const value of ['Users:Read', 'noseparator', 'users:', ':read', 'users::read', 'users read:x', 'users:read:', 'us--ers:read', '-users:read']) {
      await dialog.name.fill(value)
      await dialog.name.blur()
      await expect(dialog.error('Permission Name'), `name ${JSON.stringify(value)}`).toHaveText(pattern)
    }
    for (const value of ['users:read', 'users:read:own', 'billing-api:invoice_line:write']) {
      await dialog.name.fill(value)
      await dialog.name.blur()
      await expect(dialog.error('Permission Name'), `name ${value}`).toHaveCount(0)
    }
  })

  test('C-API-75 a name the form accepts but the server refuses (5 segments, reserved namespace) is explained on the field', async ({ page, operator }) => {
    knownBug('UIX-224', 'a server refusal of a form value is shown only as a toast, not on the field')
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    for (const value of ['a:b:c:d:e', 'user:read']) {
      await dialog.fill({ name: value, description: 'refused by the server' })
      const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(toast(page, /.+/)).toBeVisible())
      expect(res.status(), value).toBe(400)
      await expect(dialog.error('Permission Name'), value).toBeVisible()
      await expect(dialog.dialog).toBeVisible()
      await expect(dialog.name).toHaveValue(value)
    }
    expect(await apiPermissions(operator, api.id)).toEqual([])
  })

  test('C-API-76 boundaries: name 2/3/50/51, description 200/201', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    const name = async (value: string, message: string | null) => {
      await dialog.name.fill(value)
      await dialog.name.blur()
      await expect(dialog.error('Permission Name'), `name of ${value.length}`).toHaveText(message ? [message] : [])
    }
    await name('a:', 'Permission name must be at least 3 characters')
    await name('a:b', null)
    await name(`${'a'.repeat(48)}:b`, null)
    await name(`${'a'.repeat(49)}:b`, 'Permission name must not exceed 50 characters')
    await dialog.description.fill('x'.repeat(200))
    await dialog.description.blur()
    await expect(dialog.error('Description')).toHaveCount(0)
    await dialog.description.fill('x'.repeat(201))
    await expect(dialog.error('Description')).toHaveText('Description must not exceed 200 characters')
  })

  test('C-API-77 boundaries saved by the server: 3 and 50 character names, a 200 character description', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    // The first segment must stay out of the reserved namespaces.
    const short = `${hex(1)}:${hex(1)}`.slice(0, 3)
    const long = `${hex(6)}${'z'.repeat(50 - 6 - 5)}:read`
    for (const name of [short, long]) {
      await dialog.openAdd()
      await dialog.fill({ name, description: 'x'.repeat(200) })
      await dialog.create.click()
      await expect(toast(page, 'Permission created successfully')).toBeVisible()
      await expect(dialog.dialog).toBeHidden()
    }
    expect((await apiPermissions(operator, api.id)).map((p) => p.name).sort()).toEqual([short, long].sort())
  })

  test('C-API-78 the server refuses names and descriptions beyond the limits and a system namespace', async ({ operator }) => {
    const api = await seedApi(operator)
    const base = { name: newName(), description: 'd', status: 'active', api_id: api.id }
    for (const [label, patch] of [
      ['name 51', { name: `${'a'.repeat(49)}:b` }],
      ['name 2', { name: 'a:' }],
      ['5 segments', { name: 'a:b:c:d:e' }],
      ['capitals', { name: 'Users:Read' }],
      ['reserved', { name: 'tenant:read' }],
      ['description 201', { description: 'x'.repeat(201) }],
      ['status', { status: 'maintenance' }],
    ] as const) {
      expect((await operator.raw('POST', '/api/v1/permissions', { ...base, ...patch })).status(), label).toBe(400)
    }
    expect(await apiPermissions(operator, api.id)).toEqual([])
  })

  test('C-API-79 the form requires a description, the server does not', async ({ operator }) => {
    const api = await seedApi(operator)
    const res = await operator.raw('POST', '/api/v1/permissions', { name: newName(), description: '', status: 'active', api_id: api.id })
    expect(res.status()).toBe(201)
  })

  test('C-API-80 a name another permission of the same API holds is refused on the field, nothing is created', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate 409 is shown only as a toast, not on the field')
    const api = await seedApi(operator)
    const existing = await seedPermission(operator, api.id)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    await dialog.fill({ name: existing.name, description: 'again' })
    const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(toast(page, /already exists/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(dialog.error('Permission Name')).toContainText(/already exists/)
    expect(await apiPermissions(operator, api.id)).toHaveLength(1)
  })

  test('C-API-81 permission names are unique per service: refused in a sibling API, allowed in another service; renaming onto a sibling is refused', async ({ operator }) => {
    const first = await seedApi(operator)
    const sibling = await seedApi(operator, { service: { id: first.serviceId, name: first.serviceName, displayName: first.serviceDisplayName } })
    const elsewhere = await seedApi(operator)
    const existing = await seedPermission(operator, first.id)
    const make = (apiId: string, name: string) => operator.raw('POST', '/api/v1/permissions', { name, description: 'd', status: 'active', api_id: apiId })
    expect((await make(sibling.id, existing.name)).status()).toBe(409)
    expect((await make(elsewhere.id, existing.name)).status()).toBe(201)
    const other = await seedPermission(operator, sibling.id)
    expect((await operator.raw('PUT', `/api/v1/permissions/${other.permission_id}`, { name: existing.name, description: 'd', status: 'active' })).status()).toBe(409)
  })

  test('C-API-82 double click on Create Permission, Update Permission: one write each', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    await dialog.fill({ name: newName(), description: 'once' })
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(dialog.create), () => expect(dialog.dialog).toBeHidden())
    expect(await apiPermissions(operator, api.id)).toHaveLength(1)
  })

  test('C-API-83 double click on Update Permission: one PUT', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await openDetails(page, api)
    await permissionAction(page, permission.name, 'Edit Permission')
    const dialog = new PermissionDialog(page)
    await dialog.fill({ description: 'once' })
    await expectExactlyOneWrite(page, one(permission.permission_id), () => rapidClick(dialog.update), () => expect(dialog.dialog).toBeHidden())
  })

  test('C-API-84 double click on the delete confirm: one DELETE', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await openDetails(page, api)
    await permissionAction(page, permission.name, 'Delete Permission')
    const dialog = page.getByRole('dialog', { name: 'Delete Permission' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(permission.permission_id), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () => expect(toast(page, 'Permission deleted successfully')).toBeVisible())
  })

  test('C-API-85 server error on create, update and delete: error toast, the dialog keeps its values, nothing claims success', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await page.route(/\/api\/v1\/permissions(\/[^/?]+)?(\?.*)?$/, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    const name = newName()
    await dialog.fill({ name, description: 'kept' })
    await dialog.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(dialog.name).toHaveValue(name)
    await expect(dialog.create).toBeEnabled()
    await dialog.cancel.click()
    await permissionAction(page, permission.name, 'Edit Permission')
    await dialog.fill({ description: 'kept too' })
    await dialog.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT).last()).toBeVisible()
    await expect(dialog.description).toHaveValue('kept too')
    await dialog.cancel.click()
    await permissionAction(page, permission.name, 'Delete Permission')
    const confirm = page.getByRole('dialog', { name: 'Delete Permission' })
    await typeConfirmName(confirm)
    await confirm.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT).last()).toBeVisible()
    await expect(toast(page, /created|updated|deleted successfully/)).toHaveCount(0)
    expect((await apiPermissions(operator, api.id)).map((p) => p.name)).toEqual([permission.name])
    await expectNoRawTranslationKeys(page, 'permission tab after 500s')
  })

  test('C-API-91 reopening Add Permission after Cancel starts with an empty form', async ({ page, operator }) => {
    knownBug('UIX-238', 'the Add Permission dialog still holds the values typed before Cancel')
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    await dialog.fill({ name: newName(), description: 'abandoned' })
    await dialog.cancel.click()
    await expect(dialog.dialog).toBeHidden()
    await dialog.openAdd()
    await expect(dialog.name).toHaveValue('')
    await expect(dialog.description).toHaveValue('')
  })

  test('C-API-86 Cancel and Escape drop an edit and send nothing; the tab survives a reload', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    await dialog.fill({ name: newName(), description: 'abandoned' })
    await expectNoWrite(page, CREATE, () => dialog.cancel.click(), () => expect(dialog.dialog).toBeHidden())
    await dialog.openAdd()
    await dialog.fill({ name: newName() })
    await expectNoWrite(page, CREATE, () => page.keyboard.press('Escape'), () => expect(dialog.dialog).toBeHidden())
    await page.reload()
    await expect(page.getByRole('button', { name: 'Add Permission' })).toBeVisible()
    expect(await apiPermissions(operator, api.id)).toEqual([])
  })

  test('C-API-87 keyboard only: open the dialog, fill it, Enter creates; Delete from the row menu', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await openDetails(page, api)
    await page.getByRole('button', { name: 'Add Permission' }).focus()
    await page.keyboard.press('Enter')
    const dialog = new PermissionDialog(page)
    await expect(dialog.name).toBeFocused()
    const name = newName()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(dialog.description).toBeFocused()
    await page.keyboard.type('by keyboard')
    await page.keyboard.press('Tab')
    await expect(dialog.status).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(dialog.status).toBeFocused()
    await dialog.description.focus()
    await page.keyboard.press('Control+Enter')
    await dialog.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Permission created successfully')).toBeVisible()
    expect((await apiPermissions(operator, api.id)).map((p) => p.name)).toContain(name)

    const item = permissionItem(page, permission.name)
    await item.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Delete Permission' }).focus()
    await page.keyboard.press('Enter')
    const confirm = page.getByRole('dialog', { name: 'Delete Permission' })
    await expect(confirm.getByRole('textbox')).toBeFocused()
    await page.keyboard.type(permission.name)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Permission deleted successfully')).toBeVisible()
  })

  test('C-API-88 after the Add Permission dialog closes, focus returns to the button that opened it', async ({ page, operator }) => {
    knownBug('UIX-236', 'closing a state-opened dialog leaves focus on the page body')
    const api = await seedApi(operator)
    await openDetails(page, api)
    const add = page.getByRole('button', { name: 'Add Permission' })
    await add.focus()
    await page.keyboard.press('Enter')
    await page.keyboard.press('Escape')
    await expect(new PermissionDialog(page).dialog).toBeHidden()
    await expect(add).toBeFocused()
  })

  test('C-API-89 axe scan and raw-key check: the tab, the add and edit dialogs with errors, the delete dialog', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await openDetails(page, api)
    await expect(permissionItem(page, permission.name)).toBeVisible()
    await expectAccessible(page, 'permissions tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'permissions tab')
    const dialog = new PermissionDialog(page)
    await dialog.openAdd()
    await dialog.create.click()
    await expect(dialog.error('Permission Name')).toBeVisible()
    await expectAccessible(page, 'add dialog with errors', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'add dialog with errors')
    await dialog.cancel.click()
    await permissionAction(page, permission.name, 'Edit Permission')
    await expectAccessible(page, 'edit dialog', { include: '[role="dialog"]' })
    await dialog.cancel.click()
    await permissionAction(page, permission.name, 'Delete Permission')
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })

  test('C-API-90 a system permission offers no Edit or Delete, and the server refuses both', async ({ page, operator }) => {
    const auth = (await operator.api<{ rows: { api_id: string; name: string; display_name: string }[] }>('GET', '/api/v1/apis?page=1&limit=10&name=auth&is_system=true')).rows.find((a) => a.name === 'auth')!
    const system = (await apiPermissions(operator, auth.api_id)).find((p) => p.is_system)!
    await openDetails(page, { id: auth.api_id, displayName: auth.display_name })
    const search = permissionItem(page, system.name).first()
    await expect(search.getByRole('button', { name: 'Open menu' })).toHaveCount(0)
    expect((await operator.raw('PUT', `/api/v1/permissions/${system.permission_id}`, { name: 'zz:renamed', description: 'x', status: 'active' })).status()).toBeGreaterThanOrEqual(400)
    expect((await operator.raw('DELETE', `/api/v1/permissions/${system.permission_id}`)).status()).toBeGreaterThanOrEqual(400)
  })
})
