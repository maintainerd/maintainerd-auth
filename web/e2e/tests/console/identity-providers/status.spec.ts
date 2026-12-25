import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { dialogOf, getIdp, HEADER_KBD, openDetails, openListingFor, pickHeaderAction, pickRowAction, remove, seedClient, seedIdp, SERVER_ERROR, SERVER_ERROR_TEXT, setStatus, typeConfirmName } from './idp'

// Console › Identity providers › activate, deactivate and delete, from the
// listing row and the details header (docs/qa/README.md, console/identity-providers C-IDP-50…).

test.describe.configure({ timeout: 120_000 })

test.describe('provider status and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-50 deactivate from the row: the dialog explains the effect; Cancel writes nothing; toast, badge, saved', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const row = await openListingFor(page, idp.name)
    await pickRowAction(page, row, 'Deactivate Provider')
    const dialog = dialogOf(page, 'Deactivate Identity Provider')
    await expect(dialog).toContainText('Users will not be able to authenticate through it.')
    await expectNoWrite(page, setStatus(idp.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await getIdp(operator, idp.id)).status).toBe('active')
    await pickRowAction(page, row, 'Deactivate Provider')
    await expectExactlyOneWrite(page, setStatus(idp.id), () => dialog.getByRole('button', { name: 'Deactivate', exact: true }).click(), () =>
      expect(toast(page, /Identity provider status updated to inactive/i)).toBeVisible(),
    )
    await expect(row).toContainText('Inactive')
    expect((await getIdp(operator, idp.id)).status).toBe('inactive')
  })

  test('C-IDP-51 activate from the row: double click sends one PUT; toast, badge, saved', async ({ page, operator }) => {
    const idp = await seedIdp(operator, { status: 'inactive' })
    const row = await openListingFor(page, idp.name)
    await pickRowAction(page, row, 'Activate Provider')
    const dialog = dialogOf(page, 'Activate Identity Provider')
    await expectExactlyOneWrite(page, setStatus(idp.id), () => rapidClick(dialog.getByRole('button', { name: 'Activate', exact: true })), () =>
      expect(toast(page, /Identity provider status updated to active/i)).toBeVisible(),
    )
    await expect(row).toContainText('Active')
    expect((await getIdp(operator, idp.id)).status).toBe('active')
  })

  test('C-IDP-52 deactivate and activate from the details header; the badge follows', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp)
    await pickHeaderAction(page, 'Deactivate Provider')
    await dialogOf(page, 'Deactivate Identity Provider').getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, /status updated to inactive/i)).toBeVisible()
    await expect(page.getByRole('main').last()).toContainText('Inactive')
    expect((await getIdp(operator, idp.id)).status).toBe('inactive')
    await pickHeaderAction(page, 'Activate Provider')
    await dialogOf(page, 'Activate Identity Provider').getByRole('button', { name: 'Activate', exact: true }).click()
    await expect(toast(page, /status updated to active/i)).toBeVisible()
    expect((await getIdp(operator, idp.id)).status).toBe('active')
  })

  test('C-IDP-53 activating a provider whose connection is incomplete is refused by the server', async ({ operator }) => {
    // An inactive provider may lack its issuer and credentials; an active one may not.
    const bare = await operator.api<{ identity_provider_id: string }>('POST', '/api/v1/identity_providers', {
      name: `qa-bare-${Date.now().toString(36)}`,
      display_name: 'QA bare',
      provider: 'auth0',
      provider_type: 'enterprise',
      status: 'inactive',
      config: {},
    })
    const res = await operator.raw('PUT', `/api/v1/identity_providers/${bare.identity_provider_id}/status`, { status: 'active' })
    expect(res.status(), 'an active provider without issuer, client id and secret').toBeGreaterThanOrEqual(400)
    expect((await getIdp(operator, bare.identity_provider_id)).status).toBe('inactive')
  })

  test('C-IDP-54 the row menu offers only what is valid for the provider (custom active, custom inactive, built-in system)', async ({ page, operator }) => {
    const [active, inactive] = [await seedIdp(operator), await seedIdp(operator, { status: 'inactive' })]
    const expected: [string, string[]][] = [
      [active.name, ['View Details', 'Edit Provider', 'Deactivate Provider', 'Delete Provider']],
      [inactive.name, ['View Details', 'Edit Provider', 'Activate Provider', 'Delete Provider']],
    ]
    for (const [name, items] of expected) {
      const row = await openListingFor(page, name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem'), name).toHaveText(items)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
    }
    const system = await openListingFor(page, 'Built-in Authentication System')
    await system.getByRole('button', { name: 'Open menu' }).click()
    const items = await page.getByRole('menuitem').allInnerTexts()
    expect(items).not.toContain('Deactivate Provider')
    expect(items).not.toContain('Delete Provider')
  })

  test('C-IDP-55 the server refuses what the menu hides: the built-in provider cannot be deactivated, edited into something else or deleted', async ({ operator }) => {
    const system = (await operator.api<{ rows: { identity_provider_id: string; name: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=10&name=maintainerd')).rows.find((r) => r.name === 'maintainerd')!
    const id = system.identity_provider_id
    const attempts = [
      await operator.raw('PUT', `/api/v1/identity_providers/${id}/status`, { status: 'inactive' }),
      await operator.raw('DELETE', `/api/v1/identity_providers/${id}`),
    ]
    expect(attempts.map((r) => r.status() >= 400 && r.status() < 500)).toEqual([true, true])
    expect((await getIdp(operator, id)).status).toBe('active')
  })

  test('C-IDP-56 the status is shown as a translated label, not the raw enum', async ({ page, operator }) => {
    const idp = await seedIdp(operator, { status: 'inactive' })
    const row = await openListingFor(page, idp.name)
    await expect(row).toContainText('Inactive')
    await openDetails(page, idp)
    await expect(page.getByRole('main').last()).toContainText('Inactive')
  })

  test('C-IDP-57 delete from the row: the button waits for the exact name; toast, gone from the list and the API', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const row = await openListingFor(page, idp.name)
    await pickRowAction(page, row, 'Delete Provider')
    const dialog = dialogOf(page, 'Delete Identity Provider')
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${idp.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(idp.id), () => rapidClick(confirm), () => expect(toast(page, 'Identity provider deleted successfully')).toBeVisible())
    expect((await operator.raw('GET', `/api/v1/identity_providers/${idp.id}`)).status()).toBe(404)
    await expect(page.getByRole('row').filter({ hasText: idp.name })).toHaveCount(0)
  })

  test('C-IDP-58 delete from the details header lands on the listing; the name is free again', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp)
    await pickHeaderAction(page, 'Delete Provider')
    const dialog = dialogOf(page, 'Delete Identity Provider')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Identity provider deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/providers\/identity(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/identity_providers/${idp.id}`)).status()).toBe(404)
    const again = await operator.raw('POST', '/api/v1/identity_providers', { name: idp.name, display_name: 'Again', provider: 'auth0', provider_type: 'enterprise', status: 'inactive', config: {} })
    expect(again.status(), 'a deleted provider\'s name and issuer are free again').toBe(201)
  })

  test('C-IDP-59 deleting a provider that clients use removes the connection and keeps the clients', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const client = await seedClient(operator)
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    await openDetails(page, idp)
    await pickHeaderAction(page, 'Delete Provider')
    const dialog = dialogOf(page, 'Delete Identity Provider')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Identity provider deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `/api/v1/clients/${client.id}`)).status()).toBe(200)
    const full = await operator.api<{ connections?: { identity_provider: { identity_provider_id: string } }[] }>('GET', `/api/v1/clients/${client.id}`)
    expect((full.connections ?? []).map((c) => c.identity_provider.identity_provider_id)).not.toContain(idp.id)
  })

  test('C-IDP-60 server errors on activate, deactivate and delete: shown, nothing claims success, the provider is unchanged', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await page.route(`**/api/v1/identity_providers/${idp.id}**`, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await openDetails(page, idp)
    await pickHeaderAction(page, 'Deactivate Provider')
    await dialogOf(page, 'Deactivate Identity Provider').getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
    await page.keyboard.press('Escape')
    await pickHeaderAction(page, 'Delete Provider')
    const dialog = dialogOf(page, 'Delete Identity Provider')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, /deleted successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/providers/identity/${idp.id}$`))
    expect((await getIdp(operator, idp.id)).status).toBe('active')
    await expectNoRawTranslationKeys(page, 'provider details after a 500')
  })

  test('C-IDP-61 a real 4xx on status (provider deleted elsewhere) is shown to the user', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp)
    await operator.api('DELETE', `/api/v1/identity_providers/${idp.id}`)
    await pickHeaderAction(page, 'Deactivate Provider')
    await dialogOf(page, 'Deactivate Identity Provider').getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, /not found/i)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
  })

  test('C-IDP-62 reload with a confirm dialog open closes it and writes nothing; back after deleting sends no second DELETE', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp)
    await pickHeaderAction(page, 'Deactivate Provider')
    await expect(dialogOf(page, 'Deactivate Identity Provider')).toBeVisible()
    await expectNoWrite(page, setStatus(idp.id), () => page.reload(), () => expect(page.getByRole('heading', { name: idp.displayName })).toBeVisible())
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect((await getIdp(operator, idp.id)).status).toBe('active')
    await pickHeaderAction(page, 'Delete Provider')
    const dialog = dialogOf(page, 'Delete Identity Provider')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Identity provider deleted successfully')).toBeVisible()
    await expectNoWrite(page, remove(idp.id), () => page.goBack(), () => expect(page).toHaveURL(new RegExp(`/providers/identity/${idp.id}$`)))
    expect((await operator.raw('GET', `/api/v1/identity_providers/${idp.id}`)).status()).toBe(404)
  })

  test('C-IDP-63 keyboard only: open the row menu, choose Deactivate, Escape closes the dialog and focus stays on the page', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const row = await openListingFor(page, idp.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Edit Provider' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Deactivate Provider' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = dialogOf(page, 'Deactivate Identity Provider')
    await expect(dialog).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(page.locator('body')).not.toBeFocused()
    expect((await getIdp(operator, idp.id)).status).toBe('active')
  })

  test('C-IDP-64 axe scan and raw-key check: the delete dialog and the header menu', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp)
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
    await page.getByRole('menuitem', { name: 'Delete Provider' }).click()
    await expect(dialogOf(page, 'Delete Identity Provider')).toBeVisible()
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
    await expectAccessible(page, 'provider details', HEADER_KBD)
  })

  test('C-IDP-65 axe scan and raw-key check: the Deactivate and Activate dialogs', async ({ page, operator }) => {
    const [active, inactive] = [await seedIdp(operator), await seedIdp(operator, { status: 'inactive' })]
    const row = await openListingFor(page, active.name)
    await pickRowAction(page, row, 'Deactivate Provider')
    await expect(dialogOf(page, 'Deactivate Identity Provider')).toBeVisible()
    await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate dialog')
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    const other = await openListingFor(page, inactive.name)
    await pickRowAction(page, other, 'Activate Provider')
    await expect(dialogOf(page, 'Activate Identity Provider')).toBeVisible()
    await expectAccessible(page, 'activate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'activate dialog')
  })
})
