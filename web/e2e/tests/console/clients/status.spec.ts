import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import {
  clientCredentialsStatus,
  openSystemClientRow,
  getClient,
  headerAction,
  openDetails,
  openListingFor,
  rowAction,
  seedClient,
  SERVER_ERROR,
  SERVER_ERROR_TEXT,
  typeConfirmName,
} from './clients'

// Console › Clients › activate, deactivate and delete, from the listing row and
// the details header (docs/qa/README.md, console/clients C-CLI-50…).

test.describe.configure({ timeout: 90_000 })

const setStatus = (id: string) => ({ method: 'PUT', path: `/api/v1/clients/${id}/status` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/clients/${id}` }) as const

test.describe('client status and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-50 deactivate from the row: the dialog explains the effect; toast, badge, saved; the client can no longer sign in', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    expect(await clientCredentialsStatus(client, client.secret!)).toBe(200)
    await rowAction(page, client.name, 'Deactivate Client')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Client' })
    await expect(dialog).toContainText('Users will not be able to authenticate using this client.')
    await dialog.getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Client status updated to inactive')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: client.name })).toContainText(/inactive/i)
    expect((await getClient(operator, client.id)).status).toBe('inactive')
    expect(await clientCredentialsStatus(client, client.secret!), 'token of an inactive client').toBeGreaterThanOrEqual(400)
  })

  test('C-CLI-51 activate from the row: toast, saved, the client works again', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await operator.api('PUT', `/api/v1/clients/${client.id}/status`, { status: 'inactive' })
    await rowAction(page, client.name, 'Activate Client')
    const dialog = page.getByRole('dialog', { name: 'Activate Client' })
    await dialog.getByRole('button', { name: 'Activate' }).click()
    await expect(toast(page, 'Client status updated to active')).toBeVisible()
    expect((await getClient(operator, client.id)).status).toBe('active')
    expect(await clientCredentialsStatus(client, client.secret!)).toBe(200)
  })

  test('C-CLI-52 the row menu offers only the actions valid for the client (active, inactive, system)', async ({ page, operator }) => {
    const active = await seedClient(operator, { type: 'spa' })
    const inactive = await seedClient(operator, { type: 'spa', status: 'inactive' })
    const expected: [string, string[]][] = [
      [active.name, ['View Details', 'Edit Client', 'Deactivate Client', 'Delete Client']],
      [inactive.name, ['View Details', 'Edit Client', 'Activate Client', 'Delete Client']],
      ['Maintainerd Auth Console', ['View Details', 'Edit Client']],
    ]
    for (const [name, items] of expected) {
      // The search sends the term as the name and as the display name (UIX-232): "auth" is in both of the built-in client.
      const row = name === 'Maintainerd Auth Console' ? await openSystemClientRow(page) : await openListingFor(page, name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem'), name).toHaveText(items)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
    }
  })

  test('C-CLI-53 the server refuses what the menu hides: a system client cannot be deactivated or deleted', async ({ operator }) => {
    const system = (await operator.api<{ rows: { client_id: string; name: string }[] }>('GET', '/api/v1/clients?page=1&limit=20&name=auth-console')).rows.find((c) => c.name === 'auth-console')!
    const attempts = [
      await operator.raw('PUT', `/api/v1/clients/${system.client_id}/status`, { status: 'inactive' }),
      await operator.raw('DELETE', `/api/v1/clients/${system.client_id}`),
    ]
    expect(attempts.map((r) => r.status() >= 400 && r.status() < 500)).toEqual([true, true])
    expect((await getClient(operator, system.client_id)).status).toBe('active')
  })

  test('C-CLI-54 deactivate and activate from the details header', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await openDetails(page, client)
    await headerAction(page, 'Deactivate Client')
    await page.getByRole('dialog', { name: 'Deactivate Client' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Client status updated to inactive')).toBeVisible()
    expect((await getClient(operator, client.id)).status).toBe('inactive')
    await headerAction(page, 'Activate Client')
    await page.getByRole('dialog', { name: 'Activate Client' }).getByRole('button', { name: 'Activate' }).click()
    await expect(toast(page, 'Client status updated to active')).toBeVisible()
    expect((await getClient(operator, client.id)).status).toBe('active')
  })

  test('C-CLI-55 status is shown as a translated label, not the raw enum', async ({ page, operator }) => {
    knownBug('UIX-218', 'status badges, the status filter and the status toast print the API enum ("inactive") instead of catalog copy')
    const client = await seedClient(operator, { type: 'spa', status: 'inactive' })
    const row = await openListingFor(page, client.name)
    await expect(row).toContainText('Inactive')
  })

  test('C-CLI-56 delete from the row: the button waits for the exact name; toast, gone from the list, the API and the token endpoint', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await rowAction(page, client.name, 'Delete Client')
    const dialog = page.getByRole('dialog', { name: 'Delete Client' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${client.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(client.id), () => confirm.click(), () => expect(toast(page, 'Client deleted successfully')).toBeVisible())
    expect((await operator.raw('GET', `/api/v1/clients/${client.id}`)).status()).toBe(404)
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(0)
    expect(await clientCredentialsStatus(client, client.secret!)).toBeGreaterThanOrEqual(400)
  })

  test('C-CLI-57 delete from the details header lands on /clients', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await openDetails(page, client)
    await headerAction(page, 'Delete Client')
    const dialog = page.getByRole('dialog', { name: 'Delete Client' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Client deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/clients(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/clients/${client.id}`)).status()).toBe(404)
  })

  test('C-CLI-58 a deleted client\'s name can be used again', async ({ operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    expect((await operator.raw('DELETE', `/api/v1/clients/${client.id}`)).status()).toBe(200)
    const res = await operator.raw('POST', '/api/v1/clients', {
      name: client.name,
      display_name: 'Reusing a deleted name',
      client_type: 'spa',
      status: 'active',
      config: { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' },
    })
    expect(res.status()).toBe(201)
  })

  test('C-CLI-59 double click on the status confirm: one PUT', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await rowAction(page, client.name, 'Deactivate Client')
    const confirm = page.getByRole('dialog', { name: 'Deactivate Client' }).getByRole('button', { name: 'Deactivate' })
    await expectExactlyOneWrite(page, setStatus(client.id), () => rapidClick(confirm), () => expect(toast(page, 'Client status updated to inactive')).toBeVisible())
  })

  test('C-CLI-60 double click on Delete: one DELETE (row and header)', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await rowAction(page, client.name, 'Delete Client')
    const dialog = page.getByRole('dialog', { name: 'Delete Client' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(
      page,
      remove(client.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })),
      () => expect(toast(page, 'Client deleted successfully')).toBeVisible(),
    )
    const second = await seedClient(operator, { type: 'spa' })
    await openDetails(page, second)
    await headerAction(page, 'Delete Client')
    const headerDialog = page.getByRole('dialog', { name: 'Delete Client' })
    await typeConfirmName(headerDialog)
    await expectExactlyOneWrite(
      page,
      remove(second.id),
      () => rapidClick(headerDialog.getByRole('button', { name: 'Delete', exact: true })),
      () => expect(page).toHaveURL(/\/clients(\?|$)/),
    )
  })

  test('C-CLI-61 Cancel and Escape send nothing and leave the client as it was', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await rowAction(page, client.name, 'Deactivate Client')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Client' })
    await expectNoWrite(page, setStatus(client.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, client.name, 'Deactivate Client')
    await expectNoWrite(page, setStatus(client.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    await rowAction(page, client.name, 'Delete Client')
    const del = page.getByRole('dialog', { name: 'Delete Client' })
    await typeConfirmName(del)
    await expectNoWrite(page, remove(client.id), () => del.getByRole('button', { name: 'Cancel' }).click(), () => expect(del).toBeHidden())
    expect((await getClient(operator, client.id)).status).toBe('active')
  })

  test('C-CLI-62 server error on status and on delete: shown, nothing claims success, the client stays', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await page.route(`**/api/v1/clients/${client.id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await page.route(`**/api/v1/clients/${client.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, client)
    await headerAction(page, 'Deactivate Client')
    await page.getByRole('dialog', { name: 'Deactivate Client' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
    await expect(page.getByRole('dialog')).toBeHidden()
    await headerAction(page, 'Delete Client')
    const dialog = page.getByRole('dialog', { name: 'Delete Client' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Client deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/clients/${client.id}`))
    expect((await getClient(operator, client.id)).status).toBe('active')
  })

  test('C-CLI-63 keyboard only: row menu, Deactivate Client, confirm with the keyboard', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const row = await openListingFor(page, client.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Edit Client' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Deactivate Client' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Client' })
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Deactivate' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Client status updated to inactive')).toBeVisible()
    expect((await getClient(operator, client.id)).status).toBe('inactive')
  })

  test('C-CLI-64 keyboard only: type the name, Tab to Delete, Enter', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await openDetails(page, client)
    await page.getByRole('button', { name: 'Open actions' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Delete Client' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Delete Client' })
    await dialog.getByRole('textbox').focus()
    await page.keyboard.type(client.name)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Client deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `/api/v1/clients/${client.id}`)).status()).toBe(404)
  })

  test('C-CLI-65 axe scan and raw-key check: deactivate dialog, delete dialog and the toast', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await rowAction(page, client.name, 'Deactivate Client')
    await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate dialog')
    await page.getByRole('dialog', { name: 'Deactivate Client' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Client status updated to inactive')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
    await rowAction(page, client.name, 'Delete Client')
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })
})
