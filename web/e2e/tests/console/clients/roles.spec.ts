import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { FIRST_ROLES_LABEL, HEADER_KBD, openDetails, seedClient, SERVER_ERROR, SERVER_ERROR_TEXT } from './clients'

// Console › Clients › the Roles tab: assign roles to a client and remove them
// (docs/qa/README.md, console/clients C-CLI-140…).

test.describe.configure({ timeout: 90_000 })

const assign = (clientId: string) => ({ method: 'POST', path: `/api/v1/clients/${clientId}/roles` }) as const

async function clientRoleIds(operator: { api<T>(m: 'GET', u: string): Promise<T> }, clientId: string): Promise<string[]> {
  const res = await operator.api<{ roles?: { role_id: string }[]; rows?: { role_id: string }[] } | { role_id: string }[]>('GET', `/api/v1/clients/${clientId}/roles`)
  const list = Array.isArray(res) ? res : (res.roles ?? res.rows ?? [])
  return list.map((r) => r.role_id)
}

test.describe('client roles', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-140 assign a role: toast, listed on the tab, saved', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await openDetails(page, client, 'roles')
    const panel = page.getByRole('tabpanel', { name: 'Roles' })
    await expect(panel).toContainText('No roles assigned')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expect(dialog).toContainText('1 role selected')
    await dialog.getByRole('button', { name: 'Assign Roles' }).click()
    await expect(toast(page, '1 role assigned successfully')).toBeVisible()
    await expect(dialog).toBeHidden()
    await expect(panel).toContainText(role.name)
    expect(await clientRoleIds(operator, client.id)).toContain(role.id)
  })

  test('C-CLI-141 nothing ticked: Assign Roles is disabled or says so, and sends nothing; roles already held are not offered', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await operator.api('POST', `/api/v1/clients/${client.id}/roles`, { role_id: role.id })
    await openDetails(page, client, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await expectNoWrite(page, assign(client.id), async () => {
      const submit = dialog.getByRole('button', { name: 'Assign Roles' })
      if (await submit.isEnabled()) await submit.click()
    }, () => expect(dialog).toBeVisible())
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await expect(dialog.getByRole('checkbox')).toHaveCount(0)
    await expect(dialog).toContainText('No roles found matching your search')
  })

  test('C-CLI-142 double click on Assign Roles: one POST', async ({ page, operator }) => {
    knownBug('UIX-226', 'the Connect, Add API and Assign Roles dialogs of a client, like the role page\'s dialogs, accept a second click while the first request is in flight')
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await openDetails(page, client, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expectExactlyOneWrite(page, assign(client.id), () => rapidClick(dialog.getByRole('button', { name: 'Assign Roles' })), () =>
      expect(toast(page, '1 role assigned successfully')).toBeVisible(),
    )
  })

  test('C-CLI-143 server error on assign: shown, the dialog keeps the selection', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await page.route(`**/api/v1/clients/${client.id}/roles`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, client, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await dialog.getByRole('button', { name: 'Assign Roles' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /assigned successfully/)).toHaveCount(0)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).toBeChecked()
    expect(await clientRoleIds(operator, client.id)).not.toContain(role.id)
  })

  test('C-CLI-144 closing the dialog sends nothing', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await openDetails(page, client, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await dialog.getByRole('checkbox', { name: new RegExp(role.name) }).check()
    await expectNoWrite(page, assign(client.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
  })

  test('C-CLI-145 remove a role from the client: confirm, toast, gone; the role itself is kept', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await operator.api('POST', `/api/v1/clients/${client.id}/roles`, { role_id: role.id })
    await openDetails(page, client, 'roles')
    const panel = page.getByRole('tabpanel', { name: 'Roles' })
    await expect(panel).toContainText(role.name)
    await panel.getByRole('button', { name: 'Open menu', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Remove from Client' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove Role from Client' })
    await expect(dialog).toContainText("The role itself isn't deleted.")
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: `/api/v1/clients/${client.id}/roles/${role.id}` },
      () => rapidClick(dialog.getByRole('button', { name: 'Remove' })),
      () => expect(toast(page, `Role "${role.name}" removed successfully`)).toBeVisible(),
    )
    await expect(panel).not.toContainText(role.name)
    expect(await clientRoleIds(operator, client.id)).not.toContain(role.id)
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(200)
  })

  test('C-CLI-146 server error on remove: shown, the role stays listed', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await operator.api('POST', `/api/v1/clients/${client.id}/roles`, { role_id: role.id })
    await page.route(`**/api/v1/clients/${client.id}/roles/${role.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, client, 'roles')
    const panel = page.getByRole('tabpanel', { name: 'Roles' })
    await panel.getByRole('button', { name: 'Open menu', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Remove from Client' }).click()
    await page.getByRole('dialog', { name: 'Remove Role from Client' }).getByRole('button', { name: 'Remove' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /removed successfully/)).toHaveCount(0)
    await expect(panel).toContainText(role.name)
  })

  test('C-CLI-147 a role gives the client its permissions: the client can be granted a role, the role cannot be a duplicate', async ({ operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role(['user:read'], FIRST_ROLES_LABEL)]
    const url = `/api/v1/clients/${client.id}/roles`
    expect((await operator.raw('POST', url, { role_ids: [] })).status()).toBe(400)
    expect((await operator.raw('POST', url, { role_ids: ['not-a-uuid'] })).status()).toBe(400)
    expect((await operator.raw('POST', url, { role_id: role.id })).status()).toBe(201)
    expect([200, 201, 409]).toContain((await operator.raw('POST', url, { role_id: role.id })).status())
    expect(await clientRoleIds(operator, client.id)).toEqual([role.id])
  })

  test('C-CLI-148 another tenant\'s role cannot be given to this tenant\'s client', async ({ operator, otherTenant }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const foreign = await operator.api<{ rows: { role_id: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/roles?page=1&limit=5`)
    const res = await operator.raw('POST', `/api/v1/clients/${client.id}/roles`, { role_id: foreign.rows[0].role_id })
    expect([400, 404]).toContain(res.status())
    expect(await clientRoleIds(operator, client.id)).toEqual([])
  })

  test('C-CLI-149 a role beyond the first 100 can be found and assigned', async ({ page, operator }) => {
    knownBug('UIX-225', 'the assign dialogs load the first 100 rows and filter them in the browser, so the 101st user or role can never be found')
    const client = await seedClient(operator, { type: 'm2m' })
    const tag = randomBytes(2).toString('hex').slice(0, 4)
    for (let i = 0; i < 100; i += 10) {
      await Promise.all(
        Array.from({ length: 10 }, (_, j) =>
          operator.api('POST', '/api/v1/roles', { name: `zy-${tag}-${String(i + j).padStart(3, '0')}`, description: 'QA filler', status: 'active' }),
        ),
      )
    }
    const role = await operator.role([], 'zz-last')
    await openDetails(page, client, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).fill(role.name)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(role.name) })).toBeVisible()
  })

  test('C-CLI-150 keyboard only: open the dialog, search, tick, assign', async ({ page, operator }) => {
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await openDetails(page, client, 'roles')
    await page.getByRole('button', { name: 'Assign Role' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Assign Roles to Client' })
    await dialog.getByRole('textbox', { name: 'Search roles…' }).focus()
    await page.keyboard.type(role.name)
    const box = dialog.getByRole('checkbox', { name: new RegExp(role.name) })
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await dialog.getByRole('button', { name: 'Assign Roles' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, '1 role assigned successfully')).toBeVisible()
    expect(await clientRoleIds(operator, client.id)).toContain(role.id)
  })

  test('C-CLI-151 axe scan and raw-key check: the Roles tab and the assign dialog', async ({ page, operator }) => {
    knownBug('UIX-234', 'each role row on the client\'s Roles tab is a role=button that contains the "Open menu" button (axe nested-interactive)')
    const [client, role] = [await seedClient(operator, { type: 'm2m' }), await operator.role([], FIRST_ROLES_LABEL)]
    await operator.api('POST', `/api/v1/clients/${client.id}/roles`, { role_id: role.id })
    await openDetails(page, client, 'roles')
    await expect(page.getByRole('tabpanel', { name: 'Roles' }).getByRole('button', { name: 'Open menu', exact: true })).toBeVisible()
    await expectAccessible(page, 'roles tab', { ...HEADER_KBD, include: '[role="tabpanel"]' })
    await expectNoRawTranslationKeys(page, 'roles tab')
    await page.getByRole('button', { name: 'Assign Role' }).click()
    await expect(page.getByRole('dialog', { name: 'Assign Roles to Client' })).toBeVisible()
    await expectAccessible(page, 'assign roles dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'assign roles dialog')
  })
})
