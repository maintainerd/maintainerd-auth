import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { ClientForm, clientCredentialsStatus, getClient, getClientUris, HEADER_KBD, seedClient, SERVER_ERROR, SERVER_ERROR_TEXT } from './clients'

// Console › Clients › edit (docs/qa/README.md, console/clients C-CLI-30…).

test.describe.configure({ timeout: 90_000 })

const update = (id: string) => ({ method: 'PUT', path: `/api/v1/clients/${id}` }) as const

test.describe('edit client', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-30 happy path: change the display name, status, domain, URIs and metadata; the rest is kept', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const before = await operator.api<Record<string, unknown>>('GET', `/api/v1/clients/${client.id}/config`)
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await expect(form.name).toHaveValue(client.name)
    await form.displayName.fill('Edited by the QA suite')
    await form.domain.fill('edited.example.com')
    await form.chooseStatus('Inactive')
    await form.redirect(1).fill('https://app.example.com/changed')
    await page.getByRole('button', { name: 'Add Redirect URI' }).click()
    await form.redirect(2).fill('https://app.example.com/second')
    await form.logout().fill('https://app.example.com/logged-out')
    await form.addMetadata('department', 'qa')
    await form.update.click()
    await expect(toast(page, 'Client updated successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/clients(\?|$)/)
    const saved = await getClient(operator, client.id)
    expect(saved).toMatchObject({ name: client.name, display_name: 'Edited by the QA suite', domain: 'edited.example.com', status: 'inactive', client_type: 'spa' })
    const uris = await getClientUris(operator, client.id)
    expect(uris.map((u) => `${u.type} ${u.uri}`).sort()).toEqual([
      'logout_uri https://app.example.com/logged-out',
      'redirect_uri https://app.example.com/changed',
      'redirect_uri https://app.example.com/second',
    ])
    const after = await operator.api<Record<string, unknown>>('GET', `/api/v1/clients/${client.id}/config`)
    expect(after).toMatchObject({ grant_types: before.grant_types, token_endpoint_auth_method: before.token_endpoint_auth_method })
    expect(JSON.stringify(after)).toContain('qa')
  })

  test('C-CLI-31 editing a confidential client keeps its secret working', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    expect(await clientCredentialsStatus(client, client.secret!)).toBe(200)
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.fill('Renamed machine client')
    await form.scopes.fill('user:read')
    await form.update.click()
    await expect(toast(page, 'Client updated successfully')).toBeVisible()
    expect((await getClient(operator, client.id)).display_name).toBe('Renamed machine client')
    expect(await clientCredentialsStatus(client, client.secret!)).toBe(200)
  })

  test('C-CLI-32 removing a redirect URI in the form removes it from the client', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa', redirect: ['https://app.example.com/a', 'https://app.example.com/b'] })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await expect(form.redirect(2)).toHaveValue('https://app.example.com/b')
    // The trash button has no accessible name (C-CLI-46, UIX-229): the only handle is its icon.
    await page.locator('button:has(svg.lucide-trash-2)').first().click()
    await form.update.click()
    await expect(toast(page, 'Client updated successfully')).toBeVisible()
    expect((await getClientUris(operator, client.id)).map((u) => u.uri)).toEqual(['https://app.example.com/b'])
  })

  test('C-CLI-33 required and boundary rules on edit: empty name and display name, 51-character name; no PUT', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.name.fill('')
    await form.displayName.fill('')
    await expectNoWrite(page, update(client.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Name')).toHaveText('Client name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await form.name.fill('a'.repeat(51))
    await form.displayName.fill('short')
    await form.domain.fill('bad host!')
    await expectNoWrite(page, update(client.id), () => form.update.click(), () => expect(form.error('Domain')).toBeVisible())
    await expect(form.error('Name')).toHaveText('Client name must not exceed 50 characters')
    await expect(form.error('Display Name')).toHaveText('Display name must be at least 8 characters')
    expect((await getClient(operator, client.id)).name).toBe(client.name)
  })

  test('C-CLI-34 renaming onto another client\'s name: 409 on the field, client unchanged; its own name is no duplicate', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate name is answered 409 but shown only as a toast: the Name field carries no error')
    const [client, other] = [await seedClient(operator, { type: 'spa' }), await seedClient(operator, { type: 'spa' })]
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.name.fill(other.name)
    const res = await expectExactlyOneWrite(page, update(client.id), () => form.update.click(), () => expect(form.error('Name')).toBeVisible())
    expect(res.status()).toBe(409)
    expect((await getClient(operator, client.id)).name).toBe(client.name)
  })

  test('C-CLI-35 saving a client under its own name is not a duplicate', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.fill('Same name, new text')
    await form.update.click()
    await expect(toast(page, 'Client updated successfully')).toBeVisible()
  })

  test('C-CLI-36 a client changed by someone else after the form loaded is not overwritten: the save answers 409', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    const current = await getClient(operator, client.id)
    await operator.api('PUT', `/api/v1/clients/${client.id}`, {
      name: client.name,
      display_name: 'Changed by someone else',
      client_type: 'spa',
      status: 'active',
      config: await operator.api('GET', `/api/v1/clients/${client.id}/config`),
      expected_updated_at: current.updated_at,
    })
    await form.displayName.fill('My stale edit')
    const res = await expectExactlyOneWrite(page, update(client.id), () => form.update.click(), () => expect(page.locator('.Toastify__toast')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.displayName).toHaveValue('My stale edit')
    expect((await getClient(operator, client.id)).display_name).toBe('Changed by someone else')
  })

  test('C-CLI-37 double click Update Client: one PUT', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.fill('Saved exactly once')
    await expectExactlyOneWrite(page, update(client.id), () => rapidClick(form.update), () => expect(toast(page, 'Client updated successfully')).toBeVisible())
  })

  test('C-CLI-38 server error on update: shown, the edit stays in the form, nothing claims success', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await page.route(`**/api/v1/clients/${client.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.fill('Not saved at all')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.displayName).toHaveValue('Not saved at all')
    await expect(form.update).toBeEnabled()
    expect((await getClient(operator, client.id)).display_name).toBe(client.displayName)
  })

  test('C-CLI-39 server error while saving the URIs of an edit: shown, nothing claims success', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await page.route(new RegExp(`/api/v1/clients/${client.id}/uris$`), (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.redirect(1).fill('https://app.example.com/never-saved')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.redirect(1)).toHaveValue('https://app.example.com/never-saved')
    expect((await getClientUris(operator, client.id)).map((u) => u.uri)).toEqual(['https://app.example.com/callback'])
  })

  test('C-CLI-40 an unknown client id shows "Client not found", no crash, no raw keys', async ({ page }) => {
    const form = new ClientForm(page)
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/clients/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'Client not found' })).toBeVisible()
      await expect(form.update).toHaveCount(0)
      await expectNoRawTranslationKeys(page, `/clients/${id}/edit`)
      await page.goto(`/clients/${id}`)
      await expect(page.getByRole('heading', { name: 'Client not found' })).toBeVisible()
    }
  })

  test('C-CLI-41 a system client\'s edit form is read-only, and the server refuses the change', async ({ page, operator }) => {
    const system = (await operator.api<{ rows: { client_id: string; name: string; is_system: boolean }[] }>('GET', '/api/v1/clients?page=1&limit=20&name=auth-console')).rows.find(
      (c) => c.name === 'auth-console',
    )!
    expect(system.is_system).toBe(true)
    const form = new ClientForm(page)
    await page.goto(`/clients/${system.client_id}/edit`)
    await expect(form.name).toHaveValue('auth-console')
    await expect(form.name).toBeDisabled()
    await expect(form.displayName).toBeDisabled()
    await expect(form.update).toBeDisabled()
    await expect(page.getByText('This is a system client.')).toBeVisible()
    const current = await getClient(operator, system.client_id)
    const res = await operator.raw('PUT', `/api/v1/clients/${system.client_id}`, {
      name: 'auth-console',
      display_name: 'Hijacked console client',
      client_type: 'spa',
      status: 'active',
      config: await operator.api('GET', `/api/v1/clients/${system.client_id}/config`),
      expected_updated_at: current.updated_at,
    })
    expect(res.status()).toBeGreaterThanOrEqual(400)
    expect((await getClient(operator, system.client_id)).display_name).toBe(current.display_name)
  })

  test('C-CLI-42 back with an unsaved edit asks first; saving, then reloading shows the saved value', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.fill('Draft display name')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.displayName).toHaveValue('Draft display name')
    await form.update.click()
    await expect(toast(page, 'Client updated successfully')).toBeVisible()
    await form.openEdit(client.id)
    await expect(form.displayName).toHaveValue('Draft display name')
    await form.cancel.click()
    await expect(page).toHaveURL(/\/clients(\?|$)/)
  })

  test('C-CLI-43 refresh with an unsaved edit: the browser asks first and nothing is written', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.fill('Unsaved display name')
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.displayName).toHaveValue(client.displayName)
    expect((await getClient(operator, client.id)).display_name).toBe(client.displayName)
  })

  test('C-CLI-44 keyboard only: Tab to Display Name, replace, Enter on Update Client', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await form.displayName.focus()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('Typed by keyboard')
    await form.update.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Client updated successfully')).toBeVisible()
    expect((await getClient(operator, client.id)).display_name).toBe('Typed by keyboard')
  })

  test('C-CLI-45 axe scan and raw-key check: the edit form of each client type and the discard dialog', async ({ page, operator }) => {
    const form = new ClientForm(page)
    for (const type of ['spa', 'traditional', 'm2m'] as const) {
      const client = await seedClient(operator, { type })
      await form.openEdit(client.id)
      await expectAccessible(page, `/clients/:id/edit (${type})`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `/clients/:id/edit (${type})`)
    }
    await form.displayName.fill('A dirty display name')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })

  test('C-CLI-46 the remove button of a URI row has an accessible name', async ({ page, operator }) => {
    knownBug('UIX-229', 'the trash button beside each redirect URI, logout URL and origin has no accessible name (axe button-name, critical)')
    const client = await seedClient(operator, { type: 'spa', redirect: ['https://app.example.com/a', 'https://app.example.com/b'] })
    const form = new ClientForm(page)
    await form.openEdit(client.id)
    await expect(form.redirect(2)).toBeVisible()
    await expectAccessible(page, 'edit form with two redirect URIs', HEADER_KBD)
  })
})
