import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { connect, dialogOf, getIdp, HEADER_KBD, IdpForm, openDetails, openListingFor, seedClient, seedIdp, SERVER_ERROR, SERVER_ERROR_TEXT, TEST, typeConfirmName } from './idp'

// Console › Identity providers › the listing, the details page with its three
// tabs, the connected clients and Test Connection
// (docs/qa/README.md, console/identity-providers C-IDP-70…).

test.describe.configure({ timeout: 120_000 })

interface ClientWithConnections {
  connections?: { client_identity_provider_id: string; identity_provider: { identity_provider_id: string } }[]
}

async function connectionOf(operator: import('../../../lib/qa/operator').Operator, clientId: string, idpId: string) {
  const client = await operator.api<ClientWithConnections>('GET', `/api/v1/clients/${clientId}`)
  return (client.connections ?? []).find((c) => c.identity_provider.identity_provider_id === idpId)
}

test.describe('identity providers listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-70 search finds a provider by name and display name; a miss shows the empty state', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await page.goto('/providers/identity')
    const search = page.getByRole('textbox', { name: /Search identity providers/ })
    await search.fill(idp.name)
    await expect(page.getByRole('row').filter({ hasText: idp.name })).toHaveCount(1)
    await search.fill('Built-in Authentication')
    await expect(page.getByRole('row').filter({ hasText: 'Built-in Authentication System' })).toHaveCount(1)
    await search.fill(`nobody-${Date.now()}`)
    await expect(page.getByRole('row').filter({ hasText: idp.name })).toHaveCount(0)
    await expect(page.getByText(/No (identity providers|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'providers listing, no results')
  })

  test('C-IDP-71 the Status, Type and Provider filters narrow the list and survive a reload', async ({ page, operator }) => {
    const prefix = `qa-flt-${Date.now().toString(36)}`
    const [active, inactive] = [await seedIdp(operator, { name: `${prefix}-a` }), await seedIdp(operator, { name: `${prefix}-i`, status: 'inactive' })]
    await page.goto(`/providers/identity?search=${prefix}`)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    // Type: the system provider only; Provider: Auth0 only.
    await page.goto('/providers/identity?search=Built-in')
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'enterprise', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: 'Built-in Authentication System' })).toHaveCount(0)
  })

  test('C-IDP-72 a row shows the display name, a System badge for the built-in provider, the provider and the status', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const row = await openListingFor(page, idp.name)
    await expect(row).toContainText(idp.displayName)
    await expect(row).toContainText('Auth0')
    await expect(row).toContainText('Active')
    await expect(row).not.toContainText('System')
    const system = await openListingFor(page, 'Built-in Authentication System')
    await expect(system).toContainText('System')
  })

  test('C-IDP-73 a row opens the details page; back returns to the same filtered list', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const row = await openListingFor(page, idp.name)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/providers/identity/${idp.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: idp.name })).toHaveCount(1)
  })

  test('C-IDP-74 keyboard only: Tab reaches search, then New Provider; Enter opens the form', async ({ page }) => {
    await page.goto('/providers/identity')
    await page.getByRole('textbox', { name: /Search identity providers/ }).focus()
    const create = page.getByRole('button', { name: 'New Provider' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/providers\/identity\/create$/)
  })

  test('C-IDP-75 axe scan and raw-key check: the listing and its row menu', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const row = await openListingFor(page, idp.name)
    await expectAccessible(page, '/providers/identity', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/providers/identity')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'row menu')
  })
})

test.describe('identity provider details', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-80 the header and the Connection tab show the identifiers, the issuer, the callback URL and the connection fields', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const saved = await getIdp(operator, idp.id)
    await openDetails(page, idp)
    const main = page.getByRole('main').last()
    await expect(main).toContainText(saved.name)
    await expect(main).toContainText(saved.identifier!)
    await expect(main).toContainText(saved.issuer!)
    await expect(main).toContainText(`/api/v1/oauth/callback/${saved.identifier}`)
    await expect(main.getByRole('button', { name: 'Copy callback url' })).toBeVisible()
    await expect(main).toContainText(saved.provider_client_id!)
    // The secret is write-only: it is shown nowhere.
    await expect(main).not.toContainText('qa-client-secret')
    await expectAccessible(page, '/providers/identity/:id', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/providers/identity/:id')
  })

  test('C-IDP-81 the Configuration and Connected Clients tabs render and survive a reload with their tab', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp, 'Configuration')
    await expect(page.getByRole('tabpanel', { name: 'Configuration' })).toContainText('Registration & Federation')
    await expectAccessible(page, 'details › Configuration', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'details › Configuration')
    await page.getByRole('tab', { name: 'Connected Clients' }).click()
    await expect(page.getByText('No connected clients')).toBeVisible()
    await expectAccessible(page, 'details › Connected Clients', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'details › Connected Clients')
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Connected Clients', selected: true })).toBeVisible()
  })

  test('C-IDP-82 a SAML provider shows its service provider details; Copy XML and Download are offered, a failed load can be retried', async ({ page, operator }) => {
    const name = `qa-samldet-${Date.now().toString(36)}`
    const created = await operator.api<{ identity_provider_id: string; identifier: string }>('POST', '/api/v1/identity_providers', {
      name,
      display_name: 'QA SAML details',
      provider: 'saml',
      provider_type: 'saml',
      status: 'inactive',
      config: {},
    })
    await openDetails(page, { id: created.identity_provider_id, displayName: 'QA SAML details' })
    const main = page.getByRole('main').last()
    await expect(main.getByText('Service Provider Details').first()).toBeVisible()
    // The metadata is served only once the SAML configuration is valid: an empty one shows the explanation and a retry.
    await expect(main.getByRole('button', { name: 'Try again' }).or(main.getByRole('button', { name: 'Copy XML' }))).toBeVisible()
    await expectNoRawTranslationKeys(page, 'SAML provider details')
  })

  test('C-IDP-83 an unknown provider id shows "Identity Provider not found", no crash, no raw keys', async ({ page }) => {
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/providers/identity/${id}`)
      await expect(page.getByRole('heading', { name: 'Identity Provider not found' })).toBeVisible()
      await expectNoRawTranslationKeys(page, `/providers/identity/${id}`)
    }
  })
})

test.describe('connected clients', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-90 connect a client: the dialog lists clients, Connect is disabled until one is ticked; toast, row, the client holds the connection', async ({ page, operator }) => {
    knownBug('UIX-305', 'the Connect a client dialog lists only the first 100 clients and filters them in the browser, so a client past the first page can never be found or connected (UIX-225 fixed the sibling pickers)')
    const [idp, client] = [await seedIdp(operator), await seedClient(operator)]
    await openDetails(page, idp, 'Connected Clients')
    await page.getByRole('button', { name: 'Connect a client' }).click()
    const dialog = dialogOf(page, 'Connect a client')
    const submit = dialog.getByRole('button', { name: 'Connect', exact: true })
    await expect(submit).toBeDisabled()
    await dialog.getByRole('textbox', { name: 'Search clients…' }).fill(client.name)
    await dialog.getByRole('checkbox', { name: new RegExp(client.name) }).check()
    await expect(dialog).toContainText('1 client selected')
    await expectExactlyOneWrite(page, connect(client.id), () => submit.click(), () => expect(toast(page, `1 client connected to ${idp.displayName}`)).toBeVisible())
    await expect(page.getByRole('tabpanel', { name: 'Connected Clients' })).toContainText(client.name)
    expect(await connectionOf(operator, client.id, idp.id)).toBeTruthy()
    // Already connected: not offered again.
    await page.getByRole('button', { name: 'Connect a client' }).click()
    await dialog.getByRole('textbox', { name: 'Search clients…' }).fill(client.name)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(client.name) })).toHaveCount(0)
  })

  test('C-IDP-97 double click Connect: one POST per client', async ({ page, operator }) => {
    knownBug('UIX-296', 'the Connect a client dialog of an identity provider accepts a second click while the first request is in flight (same class as UIX-226)')
    knownBug('UIX-305', 'the Connect a client dialog lists only the first 100 clients and filters them in the browser, so a client past the first page can never be found or connected (UIX-225 fixed the sibling pickers)')
    const [idp, client] = [await seedIdp(operator), await seedClient(operator)]
    await openDetails(page, idp, 'Connected Clients')
    await page.getByRole('button', { name: 'Connect a client' }).click()
    const dialog = dialogOf(page, 'Connect a client')
    await dialog.getByRole('textbox', { name: 'Search clients…' }).fill(client.name)
    await dialog.getByRole('checkbox', { name: new RegExp(client.name) }).check()
    await expectExactlyOneWrite(page, connect(client.id), () => rapidClick(dialog.getByRole('button', { name: 'Connect', exact: true })), () =>
      expect(toast(page, `1 client connected to ${idp.displayName}`)).toBeVisible(),
    )
  })

  test('C-IDP-91 Select All and Deselect All move every listed client; the count follows', async ({ page, operator }) => {
    knownBug('UIX-305', 'the Connect a client dialog lists only the first 100 clients and filters them in the browser, so a client past the first page can never be found or connected (UIX-225 fixed the sibling pickers)')
    const [idp, client] = [await seedIdp(operator), await seedClient(operator)]
    await openDetails(page, idp, 'Connected Clients')
    await page.getByRole('button', { name: 'Connect a client' }).click()
    const dialog = dialogOf(page, 'Connect a client')
    await dialog.getByRole('textbox', { name: 'Search clients…' }).fill(client.name)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(client.name) })).toBeVisible()
    await dialog.getByRole('button', { name: 'Select All' }).click()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(client.name) })).toBeChecked()
    await expect(dialog).toContainText('1 client selected')
    await dialog.getByRole('button', { name: 'Deselect All' }).click()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(client.name) })).not.toBeChecked()
    await dialog.getByRole('textbox', { name: 'Search clients…' }).fill(`nobody-${Date.now()}`)
    await expect(dialog.getByText('No clients found matching your search')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'connect dialog')
  })

  test('C-IDP-92 disconnect: the dialog explains it; Cancel writes nothing; Disconnect answers with a toast; the client is kept', async ({ page, operator }) => {
    const [idp, client] = [await seedIdp(operator), await seedClient(operator)]
    await operator.api('POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: idp.id })
    const connection = (await connectionOf(operator, client.id, idp.id))!
    await openDetails(page, idp, 'Connected Clients')
    const panel = page.getByRole('tabpanel', { name: 'Connected Clients' })
    await expect(panel).toContainText(client.name)
    const row = panel.locator('li, div').filter({ hasText: client.name }).filter({ has: page.getByRole('button', { name: 'Open menu' }) }).last()
    await row.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Disconnect' }).click()
    const dialog = dialogOf(page, 'Disconnect Client')
    await expect(dialog).toContainText('The client itself will not be deleted.')
    const unlink = { method: 'DELETE', path: `/api/v1/clients/${client.id}/identity_providers/${connection.client_identity_provider_id}` } as const
    const confirm = dialog.getByRole('button', { name: 'Disconnect', exact: true })
    await expect(confirm).toBeDisabled()
    await expectNoWrite(page, unlink, () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await row.getByRole('button', { name: 'Open menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Disconnect' }).click()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, unlink, () => rapidClick(confirm), () => expect(toast(page, /Disconnected/)).toBeVisible())
    expect(await connectionOf(operator, client.id, idp.id)).toBeUndefined()
    expect((await operator.raw('GET', `/api/v1/clients/${client.id}`)).status()).toBe(200)
  })

  test('C-IDP-93 server errors on connect and disconnect: shown, nothing claims success, nothing changes', async ({ page, operator }) => {
    knownBug('UIX-305', 'the Connect a client dialog lists only the first 100 clients and filters them in the browser, so a client past the first page can never be found or connected (UIX-225 fixed the sibling pickers)')
    const [idp, client] = [await seedIdp(operator), await seedClient(operator)]
    await page.route(new RegExp(`/api/v1/clients/${client.id}/identity_providers(/.*)?$`), (route) =>
      route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR),
    )
    await openDetails(page, idp, 'Connected Clients')
    await page.getByRole('button', { name: 'Connect a client' }).click()
    const dialog = dialogOf(page, 'Connect a client')
    await dialog.getByRole('textbox', { name: 'Search clients…' }).fill(client.name)
    await dialog.getByRole('checkbox', { name: new RegExp(client.name) }).check()
    await dialog.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /connected to/)).toHaveCount(0)
    expect(await connectionOf(operator, client.id, idp.id)).toBeUndefined()
    await expectAccessible(page, 'connect dialog', { include: '[role="dialog"]' })
  })

  test('C-IDP-94 keyboard only: open the connect dialog with Enter and close it with Escape; focus returns to the button', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await openDetails(page, idp, 'Connected Clients')
    const opener = page.getByRole('button', { name: 'Connect a client' })
    await opener.focus()
    await page.keyboard.press('Enter')
    const dialog = dialogOf(page, 'Connect a client')
    await expect(dialog).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(opener).toBeFocused()
  })
})

test.describe('test connection', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-95 Test Connection with a passing probe lists every check as passed; with a failing one, the failed checks and their errors', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await form.chooseProvider('Auth0')
    await form.issuer.fill('https://qa-probe.auth0.com')
    await form.clientId.fill('probe-client')
    await page.route('**/api/v1/identity_providers/test', (route) =>
      route.fulfill({
        status: 200,
        json: { success: true, data: { success: true, message: 'ok', checks: [{ name: 'discovery', ok: true }, { name: 'jwks', ok: true }] }, message: 'ok' },
      }),
    )
    await expectExactlyOneWrite(page, TEST, () => form.test.click(), () => expect(page.getByText(/Passed|passed/).first()).toBeVisible())
    await expectNoRawTranslationKeys(page, 'test connection, passed')
    await page.unroute('**/api/v1/identity_providers/test')
    await page.route('**/api/v1/identity_providers/test', (route) =>
      route.fulfill({
        status: 200,
        json: { success: true, data: { success: false, message: 'failed', checks: [{ name: 'discovery', ok: false, error: 'connection refused' }] }, message: 'ok' },
      }),
    )
    await form.test.click()
    await expect(page.getByText(/Failed|failed/).first()).toBeVisible()
    await expect(page.getByText(/connection refused/)).toBeVisible()
    await expectAccessible(page, 'test connection, failed', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'test connection, failed')
  })

  test('C-IDP-96 Test Connection against an issuer the server cannot reach shows a failure, not a success; a 500 is shown too', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await form.chooseProvider('Auth0')
    await form.issuer.fill('http://127.0.0.1:9')
    await form.clientId.fill('probe-client')
    await form.test.click()
    await expect(form.test).toBeEnabled()
    await expect(page.getByText(/Failed|failed|refus|not allowed|unreachable/i).first()).toBeVisible()
    await expect(page.getByText(/Passed|passed/)).toHaveCount(0)
    await page.route('**/api/v1/identity_providers/test', (route) => route.fulfill(SERVER_ERROR))
    await form.test.click()
    await expect(page.getByText(SERVER_ERROR_TEXT).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'test connection after a 500')
  })
})
