import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getClientApis, HEADER_KBD, openDetails, seedAuthApiPermissions, seedBareApi, seedClient, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName } from './clients'

// Console › Clients › the API Permissions tab: add and remove APIs and their
// permissions (docs/qa/README.md, console/clients C-CLI-120…).

test.describe.configure({ timeout: 90_000 })

const addApi = (clientId: string) => ({ method: 'POST', path: `/api/v1/clients/${clientId}/apis` }) as const

test.describe('client APIs and permissions', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  /** Opens the Add API dialog and picks `displayName`. */
  async function pickApi(page: import('@playwright/test').Page, displayName: string) {
    await page.getByRole('button', { name: 'Add API' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add API to Client' })
    await dialog.getByRole('combobox').filter({ hasText: 'Select an API' }).click()
    await page.getByRole('option', { name: new RegExp(displayName) }).click()
    return dialog
  }

  test('C-CLI-120 add an API with two permissions: toast, listed with its permission count, saved', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const { api, permissions } = await seedAuthApiPermissions(operator)
    await openDetails(page, client, 'apis')
    const panel = page.getByRole('tabpanel', { name: 'API Permissions' })
    await expect(panel).toContainText('No API permissions')
    const dialog = await pickApi(page, api.displayName)
    await dialog.getByPlaceholder('Search permissions…').fill('api:')
    for (const p of permissions.slice(0, 2)) await dialog.getByRole('checkbox', { name: new RegExp(`^${p.name}(\\s|$)`) }).check()
    await expect(dialog).toContainText('2 permissions selected')
    await dialog.getByRole('button', { name: 'Add API' }).click()
    await expect(toast(page, `API "${api.displayName}" with 2 permissions added successfully`)).toBeVisible()
    await expect(dialog).toBeHidden()
    await expect(panel).toContainText(api.displayName)
    await expect(panel).toContainText('2 permissions')
    const saved = await getClientApis(operator, client.id)
    expect(saved).toHaveLength(1)
    expect(saved[0].permissions.map((p) => p.name).sort()).toEqual(permissions.slice(0, 2).map((p) => p.name).sort())
  })

  test('C-CLI-121 add an API without permissions: it is listed with the empty-permissions note', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await openDetails(page, client, 'apis')
    const dialog = await pickApi(page, api.displayName)
    await expect(dialog).toContainText('No permissions available for this API')
    await dialog.getByRole('button', { name: 'Add API' }).click()
    await expect(toast(page, `API "${api.displayName}" added successfully`)).toBeVisible()
    const panel = page.getByRole('tabpanel', { name: 'API Permissions' })
    await expect(panel).toContainText(api.displayName)
    expect((await getClientApis(operator, client.id)).map((a) => a.api.display_name)).toEqual([api.displayName])
  })

  test('C-CLI-122 no API chosen: Add API cannot be pressed and sends nothing', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'apis')
    await page.getByRole('button', { name: 'Add API' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add API to Client' })
    await expectNoWrite(page, addApi(client.id), () => expect(dialog.getByRole('button', { name: 'Add API' })).toBeDisabled(), () => expect(dialog).toBeVisible())
  })

  test('C-CLI-123 an API already on the client: the server refuses it a second time (409) and the dialog says so', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await operator.api('POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [api.id] })
    expect((await operator.raw('POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [api.id] })).status()).toBe(409)
    await openDetails(page, client, 'apis')
    const dialog = await pickApi(page, api.displayName)
    const res = await expectExactlyOneWrite(page, addApi(client.id), () => dialog.getByRole('button', { name: 'Add API' }).click(), () => expect(toast(page, /already assigned/i)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(toast(page, /added successfully/)).toHaveCount(0)
    expect(await getClientApis(operator, client.id)).toHaveLength(1)
  })

  test('C-CLI-124 double click on Add API: one POST', async ({ page, operator }) => {
    knownBug('UIX-226', 'the Connect, Add API and Assign Roles dialogs of a client, like the role page\'s dialogs, accept a second click while the first request is in flight')
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await openDetails(page, client, 'apis')
    const dialog = await pickApi(page, api.displayName)
    await expectExactlyOneWrite(page, addApi(client.id), () => rapidClick(dialog.getByRole('button', { name: 'Add API' })), () =>
      expect(toast(page, /added successfully/)).toBeVisible(),
    )
    expect(await getClientApis(operator, client.id)).toHaveLength(1)
  })

  test('C-CLI-125 server error on add: shown, nothing claims success, the dialog stays', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await page.route(`**/api/v1/clients/${client.id}/apis`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, client, 'apis')
    const dialog = await pickApi(page, api.displayName)
    await dialog.getByRole('button', { name: 'Add API' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /added successfully/)).toHaveCount(0)
    await expect(dialog).toBeVisible()
    expect(await getClientApis(operator, client.id)).toEqual([])
  })

  test('C-CLI-126 closing the dialog sends nothing', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await openDetails(page, client, 'apis')
    const dialog = await pickApi(page, api.displayName)
    await expectNoWrite(page, addApi(client.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
  })

  test('C-CLI-127 add a permission to an API the client already has; remove a permission; remove the API', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const { api, permissions } = await seedAuthApiPermissions(operator)
    await operator.api('POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [api.id] })
    await operator.api('POST', `/api/v1/clients/${client.id}/apis/${api.id}/permissions`, { permission_ids: [permissions[0].id] })
    await openDetails(page, client, 'apis')
    const panel = page.getByRole('tabpanel', { name: 'API Permissions' })
    // add a second permission through the API's menu
    await panel.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Add Permission' }).click()
    const dialog = page.getByRole('dialog', { name: `Add Permissions to ${api.displayName}` })
    await expect(dialog.getByRole('checkbox', { name: new RegExp(`^${permissions[0].name}(\\s|$)`) })).toHaveCount(0)
    await dialog.getByPlaceholder('Search permissions…').fill('api:')
    await dialog.getByRole('checkbox', { name: new RegExp(`^${permissions[1].name}(\\s|$)`) }).check()
    await dialog.getByRole('button', { name: 'Add Permissions' }).click()
    await expect(toast(page, '1 permission added successfully')).toBeVisible()
    expect((await getClientApis(operator, client.id))[0].permissions.map((p) => p.name).sort()).toEqual([permissions[0].name, permissions[1].name].sort())
    // remove one permission
    await panel.getByRole('button', { name: 'Expand permissions' }).click()
    await panel.getByRole('button', { name: 'Open menu' }).last().click()
    await page.getByRole('menuitem', { name: 'Remove Permission' }).click()
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: new RegExp(`^/api/v1/clients/${client.id}/apis/${api.id}/permissions/[0-9a-f-]+$`) },
      () => rapidClick(page.getByRole('dialog', { name: 'Remove Permission' }).getByRole('button', { name: 'Remove' })),
      () => expect(toast(page, 'Permission removed from client API successfully')).toBeVisible(),
    )
    expect((await getClientApis(operator, client.id))[0].permissions).toHaveLength(1)
    // remove the API with its permissions
    await panel.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Remove API' }).click()
    const confirm = page.getByRole('dialog', { name: 'Remove API from Client' })
    await expect(confirm).toContainText('The API itself will not be deleted.')
    await expect(confirm.getByRole('button', { name: 'Delete' })).toBeDisabled()
    await typeConfirmName(confirm)
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: `/api/v1/clients/${client.id}/apis/${api.id}` },
      () => rapidClick(confirm.getByRole('button', { name: 'Delete' })),
      () => expect(toast(page, 'API removed from client successfully')).toBeVisible(),
    )
    expect(await getClientApis(operator, client.id)).toEqual([])
    expect((await operator.raw('GET', `/api/v1/apis/${api.id}`)).status()).toBe(200)
  })

  test('C-CLI-128 server error on remove: shown, the API stays listed', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await operator.api('POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [api.id] })
    await page.route(`**/api/v1/clients/${client.id}/apis/${api.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, client, 'apis')
    const panel = page.getByRole('tabpanel', { name: 'API Permissions' })
    await panel.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Remove API' }).click()
    const removeDialog = page.getByRole('dialog', { name: 'Remove API from Client' })
    await typeConfirmName(removeDialog)
    await removeDialog.getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /removed from client successfully/)).toHaveCount(0)
    await expect(panel).toContainText(api.displayName)
    expect(await getClientApis(operator, client.id)).toHaveLength(1)
  })

  test('C-CLI-129 the server only grants permissions the admin holds, and only of the API named', async ({ operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const { api, permissions } = await seedAuthApiPermissions(operator)
    const other = await seedBareApi(operator)
    const base = `/api/v1/clients/${client.id}/apis`
    await operator.api('POST', base, { api_ids: [api.id, other.id] })
    expect((await operator.raw('POST', `${base}/${api.id}/permissions`, { permission_ids: [] })).status()).toBe(400)
    expect((await operator.raw('POST', `${base}/${api.id}/permissions`, { permission_ids: ['not-a-uuid'] })).status()).toBe(400)
    // a permission of the first API cannot be put under the other API
    expect((await operator.raw('POST', `${base}/${other.id}/permissions`, { permission_ids: [permissions[0].id] })).status()).toBeGreaterThanOrEqual(400)
    expect((await operator.raw('POST', `${base}/${api.id}/permissions`, { permission_ids: [permissions[0].id] })).status()).toBe(200)
    expect((await operator.raw('POST', `${base}/${api.id}/permissions`, { permission_ids: [permissions[0].id] })).status()).toBe(409)
    expect((await operator.raw('POST', base, { api_ids: [] })).status()).toBe(400)
  })

  test('C-CLI-130 another tenant\'s API cannot be put on this tenant\'s client', async ({ page, operator, otherTenant }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const foreign = await operator.api<{ rows: { api_id: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/apis?page=1&limit=5`)
    expect(foreign.rows.length).toBeGreaterThan(0)
    const res = await pageFetch(page, 'POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [foreign.rows[0].api_id] })
    expect([400, 404]).toContain(res.status)
    expect(await getClientApis(operator, client.id)).toEqual([])
  })

  test('C-CLI-133 the API picker\'s search finds an API by its name', async ({ page, operator }) => {
    knownBug('UIX-231', 'the Add API search matches the API\'s UUID (the cmdk item value), so typing its name or display name finds nothing')
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await openDetails(page, client, 'apis')
    await page.getByRole('button', { name: 'Add API' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add API to Client' })
    await dialog.getByRole('combobox').filter({ hasText: 'Select an API' }).click()
    await page.getByPlaceholder('Search APIs…').fill(api.displayName)
    await expect(page.getByRole('option', { name: new RegExp(api.displayName) })).toBeVisible()
  })

  test('C-CLI-134 a permission beyond the first 100 of an API can be found and granted', async ({ page, operator }) => {
    knownBug('UIX-225', 'the add dialogs load the first 100 rows and filter them in the browser: the Auth API has 125 permissions and the last 25 cannot be reached')
    const client = await seedClient(operator, { type: 'm2m' })
    const { api } = await seedAuthApiPermissions(operator)
    await openDetails(page, client, 'apis')
    const dialog = await pickApi(page, api.displayName)
    await dialog.getByPlaceholder('Search permissions…').fill('webhook-endpoint:read')
    await expect(dialog.getByRole('checkbox', { name: /^webhook-endpoint:read(\s|$)/ })).toBeVisible()
  })

  test('C-CLI-131 keyboard only: open the dialog, pick the API with the keyboard, add', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const api = await seedBareApi(operator)
    await openDetails(page, client, 'apis')
    await page.getByRole('button', { name: 'Add API' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Add API to Client' })
    await dialog.getByRole('combobox').filter({ hasText: 'Select an API' }).focus()
    await page.keyboard.press('Enter')
    const option = page.getByRole('option', { name: new RegExp(api.displayName) })
    await expect(option).toBeVisible()
    // The list is sorted by display name: walk down to the option, then pick it.
    for (let i = 0; i < 40 && (await option.getAttribute('data-selected')) !== 'true'; i++) await page.keyboard.press('ArrowDown')
    await expect(option).toHaveAttribute('data-selected', 'true')
    await page.keyboard.press('Enter')
    await expect(dialog.getByRole('combobox')).toContainText(api.displayName)
    await dialog.getByRole('button', { name: 'Add API' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, /added successfully/)).toBeVisible()
    expect((await getClientApis(operator, client.id)).map((a) => a.api.display_name)).toEqual([api.displayName])
  })

  test('C-CLI-132 axe scan and raw-key check: the tab, the add dialog and the remove dialog', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const { api, permissions } = await seedAuthApiPermissions(operator)
    await operator.api('POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [api.id] })
    await operator.api('POST', `/api/v1/clients/${client.id}/apis/${api.id}/permissions`, { permission_ids: [permissions[0].id] })
    await openDetails(page, client, 'apis')
    const panel = page.getByRole('tabpanel', { name: 'API Permissions' })
    await panel.getByRole('button', { name: 'Expand permissions' }).click()
    await expect(panel).toContainText(permissions[0].name)
    await expectAccessible(page, 'API permissions tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'API permissions tab')
    await panel.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Remove API' }).click()
    await expectAccessible(page, 'remove API dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'remove API dialog')
    await page.keyboard.press('Escape')
    // The API picker's missing name is C-ROL-74 (UIX-227); the scan leaves that button out.
    await page.getByRole('button', { name: 'Add API' }).click()
    await expect(page.getByRole('dialog', { name: 'Add API to Client' })).toBeVisible()
    await expectAccessible(page, 'add API dialog', { include: '[role="dialog"]', exclude: ['[data-slot="popover-trigger"]'], reason: 'UIX-227' })
    await expectNoRawTranslationKeys(page, 'add API dialog')
  })
})
