import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { HEADER_KBD, openDetails, seedClient, seedIdp, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName, type ClientApi } from './clients'

// Console › Clients › the Identity Providers tab: connect, edit the connection,
// disconnect (docs/qa/README.md, console/clients C-CLI-160…). Each case seeds a
// Google provider of its own next to the built-in one every client starts with.

test.describe.configure({ timeout: 90_000 })

const connect = (clientId: string) => ({ method: 'POST', path: `/api/v1/clients/${clientId}/identity_providers` }) as const

interface Connection {
  client_identity_provider_id: string
  is_default: boolean
  enabled: boolean
  display_order: number
  allow_token_exchange?: boolean
  identity_provider: { identity_provider_id: string; display_name: string; is_system: boolean }
}

type Api = { api<T>(m: 'GET', u: string): Promise<T> }

async function connections(operator: Api, clientId: string): Promise<Connection[]> {
  const client = await operator.api<ClientApi & { connections?: Connection[] }>('GET', `/api/v1/clients/${clientId}`)
  return client.connections ?? []
}

/** The card of the seeded provider `idp` in the tab (cards with the same display order come in no fixed order). */
function cardOf(page: import('@playwright/test').Page, idp: { displayName: string }) {
  return page.getByRole('tabpanel', { name: 'Identity Providers' }).locator('[data-md-listing-item]').filter({ hasText: idp.displayName })
}

/** The connection of the seeded provider `idp`, or undefined. */
async function connectionOf(operator: Api, clientId: string, idp: { id: string }) {
  return (await connections(operator, clientId)).find((c) => c.identity_provider.identity_provider_id === idp.id)
}

test.describe('client identity providers', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-160 the tab lists the built-in provider as the default, with its connection details', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const [builtIn] = await connections(operator, client.id)
    await openDetails(page, client, 'identity-providers')
    const panel = page.getByRole('tabpanel', { name: 'Identity Providers' })
    await expect(panel).toContainText(builtIn.identity_provider.display_name)
    await expect(panel).toContainText(builtIn.client_identity_provider_id)
    await expect(panel).toContainText('Default')
    await expectNoRawTranslationKeys(page, 'identity providers tab')
  })

  test('C-CLI-161 the built-in connection cannot be disconnected: no menu item, and the server refuses', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const [builtIn] = await connections(operator, client.id)
    await openDetails(page, client, 'identity-providers')
    const panel = page.getByRole('tabpanel', { name: 'Identity Providers' })
    await panel.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Provider', 'Edit Connection'])
    const res = await operator.raw('DELETE', `/api/v1/clients/${client.id}/identity_providers/${builtIn.client_identity_provider_id}`)
    expect(res.status()).toBe(400)
    expect(await connections(operator, client.id)).toHaveLength(1)
  })

  test('C-CLI-162 connect a provider: toast, listed, saved; one POST on a double click', async ({ page, operator }) => {
    knownBug('UIX-226', 'the Connect, Add API and Assign Roles dialogs of a client, like the role page\'s dialogs, accept a second click while the first request is in flight')
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    await openDetails(page, client, 'identity-providers')
    await page.getByRole('button', { name: 'Connect provider' }).click()
    const dialog = page.getByRole('dialog', { name: 'Connect identity providers' })
    await dialog.getByRole('textbox', { name: 'Search identity providers…' }).fill(idp.displayName)
    await dialog.getByRole('checkbox', { name: new RegExp(idp.displayName) }).check()
    await expect(dialog).toContainText('1 identity provider selected')
    await expectExactlyOneWrite(
      page,
      connect(client.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Connect', exact: true })),
      () => expect(toast(page, `1 identity provider connected to ${client.displayName}`)).toBeVisible(),
    )
    await expect(page.getByRole('tabpanel', { name: 'Identity Providers' })).toContainText(idp.displayName)
    expect(await connectionOf(operator, client.id, idp)).toMatchObject({ enabled: true })
    expect(await connections(operator, client.id)).toHaveLength(2)
  })

  test('C-CLI-163 nothing ticked: Connect sends nothing; a connected provider is not offered again', async ({ page, operator }) => {
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    await openDetails(page, client, 'identity-providers')
    await page.getByRole('button', { name: 'Connect provider' }).click()
    const dialog = page.getByRole('dialog', { name: 'Connect identity providers' })
    await expectNoWrite(page, connect(client.id), async () => {
      const submit = dialog.getByRole('button', { name: 'Connect', exact: true })
      if (await submit.isEnabled()) await submit.click()
    }, () => expect(dialog).toBeVisible())
    await dialog.getByRole('textbox', { name: 'Search identity providers…' }).fill(idp.displayName)
    await expect(dialog.getByRole('checkbox')).toHaveCount(0)
  })

  test('C-CLI-164 disconnect: the button waits for the provider\'s name; toast, gone; the provider itself is kept', async ({ page, operator }) => {
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    const connection = (await connectionOf(operator, client.id, idp))!
    await openDetails(page, client, 'identity-providers')
    const panel = page.getByRole('tabpanel', { name: 'Identity Providers' })
    await expect(panel).toContainText(idp.displayName)
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Disconnect' }).click()
    const dialog = page.getByRole('dialog', { name: 'Disconnect Identity Provider' })
    await expect(dialog).toContainText('The provider itself will not be deleted.')
    const confirm = dialog.getByRole('button', { name: 'Disconnect', exact: true })
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: `/api/v1/clients/${client.id}/identity_providers/${connection.client_identity_provider_id}` },
      () => rapidClick(confirm),
      () => expect(toast(page, `Disconnected ${idp.displayName} from ${client.displayName}`)).toBeVisible(),
    )
    await expect(panel).not.toContainText(idp.displayName)
    expect(await connectionOf(operator, client.id, idp)).toBeUndefined()
    expect((await operator.raw('GET', `/api/v1/identity_providers/${idp.id}`)).status()).toBe(200)
  })

  test('C-CLI-165 server error on connect and on disconnect: shown, nothing claims success, state unchanged', async ({ page, operator }) => {
    const [client, idp, other] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator), await seedIdp(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    await page.route(new RegExp(`/api/v1/clients/${client.id}/identity_providers(/.*)?$`), (route) =>
      route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR),
    )
    await openDetails(page, client, 'identity-providers')
    await page.getByRole('button', { name: 'Connect provider' }).click()
    const connectDialog = page.getByRole('dialog', { name: 'Connect identity providers' })
    await connectDialog.getByRole('textbox', { name: 'Search identity providers…' }).fill(other.displayName)
    await connectDialog.getByRole('checkbox', { name: new RegExp(other.displayName) }).check()
    await connectDialog.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /identity provider connected/)).toHaveCount(0)
    await expect(connectDialog).toBeVisible()
    await connectDialog.getByRole('button', { name: 'Cancel' }).click()
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Disconnect' }).click()
    const dialog = page.getByRole('dialog', { name: 'Disconnect Identity Provider' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Disconnect', exact: true }).click()
    await expect(toast(page, /Disconnected/)).toHaveCount(0)
    expect(await connectionOf(operator, client.id, idp)).toBeDefined()
    expect(await connectionOf(operator, client.id, other)).toBeUndefined()
  })

  test('C-CLI-166 closing the connect dialog or the disconnect confirmation sends nothing', async ({ page, operator }) => {
    const [client, idp, other] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator), await seedIdp(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    await openDetails(page, client, 'identity-providers')
    await page.getByRole('button', { name: 'Connect provider' }).click()
    const connectDialog = page.getByRole('dialog', { name: 'Connect identity providers' })
    await connectDialog.getByRole('textbox', { name: 'Search identity providers…' }).fill(other.displayName)
    await connectDialog.getByRole('checkbox', { name: new RegExp(other.displayName) }).check()
    await expectNoWrite(page, connect(client.id), () => connectDialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(connectDialog).toBeHidden())
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Disconnect' }).click()
    const dialog = page.getByRole('dialog', { name: 'Disconnect Identity Provider' })
    await typeConfirmName(dialog)
    await expectNoWrite(page, { method: 'DELETE', path: /\/identity_providers\// }, () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect(await connectionOf(operator, client.id, idp)).toBeDefined()
  })

  test('C-CLI-167 Edit Connection: enabled, token exchange and display order are saved; Done closes the editor', async ({ page, operator }) => {
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    await openDetails(page, client, 'identity-providers')
    const panel = page.getByRole('tabpanel', { name: 'Identity Providers' })
    await expect(panel).toContainText(idp.displayName)
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Edit Connection' }).click()
    const switches = panel.getByRole('switch')
    await expect(switches).toHaveCount(3) // Default, Enabled and Allow token exchange (a built-in provider has no token exchange)
    await switches.nth(1).click() // Enabled
    await expect(toast(page, 'Connection updated')).toBeVisible()
    await expect.poll(async () => (await connectionOf(operator, client.id, idp))?.enabled).toBe(false)
    await expect(panel).toContainText('Disabled')
    await switches.nth(2).click() // Allow token exchange
    await expect.poll(async () => (await connectionOf(operator, client.id, idp))?.allow_token_exchange).toBe(true)
    const order = panel.getByRole('spinbutton')
    await order.fill('3')
    await order.blur()
    await expect.poll(async () => (await connectionOf(operator, client.id, idp))?.display_order).toBe(3)
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Done' }).click()
    await expect(panel.getByRole('spinbutton')).toHaveCount(0)
  })

  test('C-CLI-168 the connection rules the server holds: a provider twice, a negative display order, an unknown provider, an empty id', async ({ operator }) => {
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    const base = `/api/v1/clients/${client.id}/identity_providers`
    expect((await operator.raw('POST', base, { identity_provider_id: idp.id })).status()).toBe(201)
    expect((await operator.raw('POST', base, { identity_provider_id: idp.id })).status()).toBe(400)
    expect((await operator.raw('POST', base, { identity_provider_id: '11111111-2222-4333-8444-555555555555' })).status()).toBeGreaterThanOrEqual(400)
    expect((await operator.raw('POST', base, { identity_provider_id: '' })).status()).toBe(400)
    expect((await operator.raw('POST', base, { identity_provider_id: idp.id, display_order: -1 })).status()).toBeGreaterThanOrEqual(400)
    const connection = (await connectionOf(operator, client.id, idp))!
    expect((await operator.raw('PUT', `${base}/${connection.client_identity_provider_id}`, { display_order: -1 })).status()).toBe(400)
    expect((await operator.raw('PUT', `${base}/${connection.client_identity_provider_id}`, { display_order: 5 })).status()).toBe(200)
    expect((await connectionOf(operator, client.id, idp))?.display_order).toBe(5)
  })

  test('C-CLI-169 keyboard only: open Connect provider, tick, connect', async ({ page, operator }) => {
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    await openDetails(page, client, 'identity-providers')
    await page.getByRole('button', { name: 'Connect provider' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Connect identity providers' })
    await dialog.getByRole('textbox', { name: 'Search identity providers…' }).fill(idp.displayName)
    const box = dialog.getByRole('checkbox', { name: new RegExp(idp.displayName) })
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await dialog.getByRole('button', { name: 'Connect', exact: true }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, /identity provider connected to/)).toBeVisible()
    expect(await connectionOf(operator, client.id, idp)).toBeDefined()
  })

  test('C-CLI-155 axe scan and raw-key check: the tab, the editor, the connect and disconnect dialogs', async ({ page, operator }) => {
    knownBug('UIX-230', 'the Default, Enabled and Allow token exchange switches and the Display order input of Edit Connection have no accessible name')
    const [client, idp] = [await seedClient(operator, { type: 'spa' }), await seedIdp(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    await openDetails(page, client, 'identity-providers')
    const panel = page.getByRole('tabpanel', { name: 'Identity Providers' })
    await expect(panel).toContainText(idp.displayName)
    await expectAccessible(page, 'identity providers tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'identity providers tab')
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Disconnect' }).click()
    await expectAccessible(page, 'disconnect dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'disconnect dialog')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Connect provider' }).click()
    await expect(page.getByRole('dialog', { name: 'Connect identity providers' })).toBeVisible()
    await expectAccessible(page, 'connect dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'connect dialog')
    await page.keyboard.press('Escape')
    await cardOf(page, idp).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Edit Connection' }).click()
    await expect(panel.getByRole('spinbutton')).toBeVisible()
    await expectAccessible(page, 'connection editor', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'connection editor')
  })
})
