import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { findPermissions, permissionName, PermissionDialog, seedApi, seedPermission, SERVER_ERROR, SERVER_ERROR_TEXT } from './permissions'

// Console › Permissions › the Add Permission dialog on /permissions
// (docs/qa/README.md, console/permissions C-PRM-01…18).

test.describe.configure({ timeout: 90_000 })

const CREATE = { method: 'POST', path: '/api/v1/permissions' } as const
const CREATED = 'Permission created successfully'

test.describe('add permission', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-PRM-01 happy path: API, name, description, saved as entered and with its API', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = permissionName('read')
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'Read the reports' })
    await dialog.create.click()

    await expect(toast(page, CREATED)).toBeVisible()
    await expect(dialog.dialog).toBeHidden()
    const [saved] = await findPermissions(operator, name)
    expect(saved).toMatchObject({ name, description: 'Read the reports', status: 'active', is_system: false, api: { api_id: api.id } })
  })

  test('C-PRM-02 a permission created as Inactive is saved inactive', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = permissionName('write')
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'Write, but off' })
    await dialog.chooseStatus('Inactive')
    await dialog.create.click()
    await expect(toast(page, CREATED)).toBeVisible()
    const [saved] = await findPermissions(operator, name)
    expect(saved.status).toBe('inactive')
  })

  test('C-PRM-03 required fields empty: an error on API, Permission Name and Description, no request', async ({ page }) => {
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await expectNoWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.error('name')).toBeVisible())
    await expect(dialog.error('api')).toHaveText('API is required')
    await expect(dialog.error('name')).toHaveText('Permission name is required')
    await expect(dialog.error('description')).toHaveText('Description is required')
    await expect(dialog.api).toHaveAttribute('aria-invalid', 'true')
    await expect(dialog.name).toHaveAttribute('aria-invalid', 'true')
    await expect(dialog.description).toHaveAttribute('aria-invalid', 'true')
    await expect(dialog.dialog).toBeVisible()
  })

  test('C-PRM-04 invalid names: capitals, no colon, empty segments, spaces, other characters', async ({ page }) => {
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const pattern = 'Permission name must be lowercase colon-separated segments, e.g. users:read or users:read:own'
    await dialog.fill({ description: 'x' })
    for (const bad of ['Users:read', 'users', 'users:', ':read', 'users::read', 'users read:all', 'users:read:', 'users:-read', 'users:re ad', 'ünï:cödé', 'users.read:all', 'users:read_', '-users:read']) {
      await dialog.name.fill(bad)
      await dialog.name.blur()
      await expect(dialog.error('name'), `name ${JSON.stringify(bad)}`).toHaveText(pattern)
    }
    for (const good of ['users:read', 'users:read:own', 'a1:b2', 'billing-api:invoice_line:write', 'a:b:c:d']) {
      await dialog.name.fill(good)
      await dialog.name.blur()
      await expect(dialog.error('name'), `name ${JSON.stringify(good)}`).toHaveCount(0)
    }
  })

  test('C-PRM-05 a five-segment name passes the form but the server refuses it: the refusal is shown on the Permission Name field', async ({ page, operator }) => {
    knownBug('UIX-224', 'a server validation refusal of the permission name is shown only as a toast, never on the field')
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = `qa${randomBytes(3).toString('hex')}:a:b:c:d`
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'too deep' })
    const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.dialog).toBeVisible())
    expect(res.status()).toBe(400)
    await expect(dialog.error('name')).toContainText(/2 to 4 lowercase colon-separated segments/)
    expect(await findPermissions(operator, name)).toEqual([])
  })

  test('C-PRM-06 a reserved namespace (tenant:delete) is refused by the server and shown on the Permission Name field', async ({ page, operator }) => {
    knownBug('UIX-224', 'a server validation refusal of the permission name is shown only as a toast, never on the field')
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await dialog.chooseApi(api)
    await dialog.fill({ name: 'tenant:delete', description: 'escalation attempt' })
    const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.dialog).toBeVisible())
    expect(res.status()).toBe(400)
    await expect(dialog.error('name')).toContainText(/reserved 'tenant:' namespace/)
    const mine = await findPermissions(operator, 'tenant:delete')
    expect(mine.filter((p) => !p.is_system)).toEqual([])
  })

  test('C-PRM-07 boundaries in the form: name 2/3/50/51, description 200/201, whitespace-only and padded values', async ({ page }) => {
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const segment = (total: number) => `a:${'b'.repeat(total - 2)}`
    const names: [string, RegExp | null][] = [
      ['a:', /lowercase colon-separated|at least 3/],
      [segment(3), null],
      [segment(50), null],
      [segment(51), /must not exceed 50 characters/],
      ['   ', /lowercase colon-separated/],
      [' users:read ', /lowercase colon-separated/],
    ]
    for (const [value, message] of names) {
      await dialog.name.fill(value)
      await dialog.name.blur()
      await expect(dialog.error('name'), `name ${JSON.stringify(value)}`).toHaveText(message ?? [])
    }
    await dialog.name.fill('ab')
    await dialog.name.blur()
    await expect(dialog.error('name')).toHaveText(/at least 3 characters/)
    for (const [value, message] of [
      ['d'.repeat(200), null],
      ['d'.repeat(201), 'Description must not exceed 200 characters'],
      ['é'.repeat(200), null],
      ['é'.repeat(201), 'Description must not exceed 200 characters'],
    ] as const) {
      await dialog.description.fill(value)
      await dialog.description.blur()
      await expect(dialog.error('description'), `description of ${[...value].length}`).toHaveText(message ? [message] : [])
    }
    await dialog.description.fill('')
    await dialog.description.blur()
    await expect(dialog.error('description')).toHaveText('Description is required')
  })

  test('C-PRM-08 boundaries saved by the server: 3 and 50 character names, a 200 character description', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    const hex = randomBytes(3).toString('hex')
    const cases = [
      { name: `${hex.slice(0, 1)}:${hex.slice(1, 2)}`, description: 'd'.repeat(200) },
      { name: `${hex}:${'x'.repeat(50 - hex.length - 1)}`, description: 'd'.repeat(199) },
    ]
    for (const { name, description } of cases) {
      await dialog.open()
      await dialog.chooseApi(api)
      await dialog.fill({ name, description })
      await dialog.create.click()
      await expect(toast(page, CREATED)).toBeVisible()
      await expect(dialog.dialog).toBeHidden()
      const saved = (await findPermissions(operator, name)).find((p) => p.name === name)
      expect(saved?.description).toBe(description)
    }
  })

  test('C-PRM-18 a description of 200 multi-byte characters passes the form and is saved by the server', async ({ page, operator }) => {
    knownBug('IAM-040', 'the server counts the description in bytes, so 200 characters of é are refused')
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = permissionName('utf8')
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'é'.repeat(200) })
    await dialog.create.click()
    await expect(toast(page, CREATED)).toBeVisible()
    expect((await findPermissions(operator, name))[0]?.description).toBe('é'.repeat(200))
  })

  test('C-PRM-09 a name the same service already uses is refused on the Permission Name field (409), whichever of its APIs holds it', async ({ page, operator }) => {
    knownBug('UIX-224', 'a 409 duplicate name is shown only as a toast, never on the field')
    const api = await seedApi(operator)
    const second = await operator.api<{ api_id: string }>('POST', '/api/v1/apis', {
      name: `${api.name}-2`,
      display_name: `${api.displayName} two`,
      description: 'second API of the same service',
      status: 'active',
      service_id: api.serviceId,
    })
    const existing = await seedPermission(operator, api)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await dialog.chooseApi({ displayName: `${api.displayName} two` })
    await dialog.fill({ name: existing.name, description: 'same name, sibling API' })
    const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.dialog).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(dialog.error('name')).toContainText(/already exists/)
    expect((await findPermissions(operator, existing.name)).map((p) => p.api?.api_id)).toEqual([api.id])
    expect(second.api_id).toBeTruthy()
  })

  test('C-PRM-10 the same name under another service is allowed: uniqueness is per service', async ({ page, operator }) => {
    const [api, other] = [await seedApi(operator), await seedApi(operator)]
    const existing = await seedPermission(operator, api)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await dialog.chooseApi(other)
    await dialog.fill({ name: existing.name, description: 'same name, other service' })
    await dialog.create.click()
    await expect(toast(page, CREATED)).toBeVisible()
    expect((await findPermissions(operator, existing.name)).map((p) => p.api?.api_id).sort()).toEqual([api.id, other.id].sort())
  })

  test('C-PRM-11 double click Create Permission: exactly one POST, one permission', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = permissionName('once')
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'double click' })
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(dialog.create), () => expect(dialog.dialog).toBeHidden())
    expect(await findPermissions(operator, name)).toHaveLength(1)
  })

  test('C-PRM-12 the POST answers 500: error toast, the dialog keeps its values and can be submitted again', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = permissionName('fail')
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'will fail' })
    await page.route('**/api/v1/permissions', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await dialog.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, CREATED)).toHaveCount(0)
    await expect(dialog.dialog).toBeVisible()
    await expect(dialog.name).toHaveValue(name)
    await expect(dialog.description).toHaveValue('will fail')
    await expect(dialog.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'add permission, server error')
    await page.unroute('**/api/v1/permissions')
    await dialog.create.click()
    await expect(toast(page, CREATED)).toBeVisible()
    expect(await findPermissions(operator, name)).toHaveLength(1)
  })

  test('C-PRM-13 a real 4xx (reserved namespace) is explained to the user and keeps the dialog and its values', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await dialog.chooseApi(api)
    await dialog.fill({ name: 'role:create', description: 'escalation attempt' })
    await dialog.create.click()
    await expect(toast(page, /reserved 'role:' namespace/)).toBeVisible()
    await expect(toast(page, CREATED)).toHaveCount(0)
    await expect(dialog.dialog).toBeVisible()
    await expect(dialog.name).toHaveValue('role:create')
    await expect(dialog.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'add permission, 400')
  })

  test('C-PRM-14 Cancel, Escape and a reload write nothing; the dialog reopens empty; Back after a create sends no second POST', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    const name = permissionName('draft')
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'draft' })
    await expectNoWrite(page, CREATE, () => dialog.cancel.click(), () => expect(dialog.dialog).toBeHidden())
    await page.getByRole('button', { name: 'New Permission' }).click()
    await expect(dialog.name).toHaveValue('')
    await expect(dialog.description).toHaveValue('')
    await dialog.fill({ name })
    await expectNoWrite(page, CREATE, () => page.keyboard.press('Escape'), () => expect(dialog.dialog).toBeHidden())
    await page.getByRole('button', { name: 'New Permission' }).click()
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'draft' })
    await expectNoWrite(page, CREATE, () => page.reload(), () => expect(page.getByRole('button', { name: 'New Permission' })).toBeVisible())
    await expect(dialog.dialog).toBeHidden()
    expect(await findPermissions(operator, name)).toEqual([])
    // create, then Back: no second POST, no reopened dialog
    await page.getByRole('button', { name: 'New Permission' }).click()
    await dialog.chooseApi(api)
    await dialog.fill({ name, description: 'kept' })
    await dialog.create.click()
    await expect(toast(page, CREATED)).toBeVisible()
    await expectNoWrite(page, CREATE, async () => { await page.goBack(); await expect(page).toHaveURL(/\/dashboard/); await page.goForward() }, () => expect(page.getByRole('button', { name: 'New Permission' })).toBeVisible())
    await expect(dialog.dialog).toBeHidden()
    expect(await findPermissions(operator, name)).toHaveLength(1)
  })

  test('C-PRM-15 keyboard only: open the dialog, pick the API, type the fields, submit with Enter', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await page.goto('/permissions')
    const dialog = new PermissionDialog(page)
    const open = page.getByRole('button', { name: 'New Permission' })
    await open.focus()
    await page.keyboard.press('Enter')
    await expect(dialog.dialog).toBeVisible()
    await expect(dialog.api).toBeFocused()
    await page.keyboard.press('Enter')
    await page.keyboard.type(api.displayName)
    await expect(page.getByRole('option')).toHaveCount(1)
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await expect(dialog.api).toBeFocused()
    const name = permissionName('kbd')
    await page.keyboard.press('Tab')
    await expect(dialog.name).toBeFocused()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(dialog.description).toBeFocused()
    await page.keyboard.type('typed with the keyboard')
    await page.keyboard.press('Tab')
    await expect(dialog.status).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(dialog.cancel).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(dialog.create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, CREATED)).toBeVisible()
    const [saved] = await findPermissions(operator, name)
    expect(saved).toMatchObject({ description: 'typed with the keyboard', api: { api_id: api.id } })
  })

  test('C-PRM-16 axe scan and raw-key check: the empty dialog, the open API picker, the field errors and the toast', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await expectAccessible(page, 'add permission, empty', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'add permission, empty')
    await dialog.api.click()
    await page.getByPlaceholder(/Search/).last().fill(`no-such-api-${api.name}`)
    await expect(page.getByText('No API found.')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'add permission, API picker with no match')
    await page.getByPlaceholder(/Search/).last().fill(api.displayName)
    await expect(page.getByRole('option', { name: new RegExp(api.displayName) })).toBeVisible()
    await expectAccessible(page, 'add permission, API picker open')
    await page.keyboard.press('Escape')
    await dialog.create.click()
    await expect(dialog.error('name')).toBeVisible()
    await expectAccessible(page, 'add permission, field errors', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'add permission, field errors')
    await dialog.chooseApi(api)
    await dialog.fill({ name: permissionName('scan'), description: 'scan' })
    await dialog.create.click()
    await expect(toast(page, CREATED)).toBeVisible()
    await expectAccessible(page, 'permissions list with the created toast')
    await expectNoRawTranslationKeys(page, 'created toast')
  })

  test('C-PRM-17 the API picked from the search stays visible in the picker', async ({ page, operator }) => {
    knownBug('UIX-243', 'the picker shows "Select API" again once the search is cleared, when the API is outside the first 20')
    const api = await seedApi(operator)
    // 20 more APIs sorting before this one push it off the picker's first page
    for (let i = 0; i < 20; i++) await operator.api('POST', '/api/v1/apis', { name: `${api.name}-p${i}`, display_name: `A pad ${api.name} ${i}`, description: 'pad', status: 'active', service_id: api.serviceId })
    const dialog = new PermissionDialog(page)
    await dialog.open()
    await dialog.chooseApi(api)
    await expect(dialog.api).toContainText(api.displayName)
  })
})
