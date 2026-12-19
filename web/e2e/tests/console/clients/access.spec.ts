import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { foreignClient, getClient, HEADER_KBD, openDetails, openListingFor, openSystemClientRow, seedClient } from './clients'

// Console › Clients: listing, details tabs, permission denied for a lesser role,
// cross-tenant isolation and the page-level scans
// (docs/qa/README.md, console/clients C-CLI-170…).

test.describe.configure({ timeout: 90_000 })

test.describe('clients listing and details', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-170 search finds a client by name and by display name; a miss shows the empty state', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa', label: 'qa-find' })
    await page.goto('/clients')
    const search = page.getByRole('textbox', { name: /Search clients/ })
    await search.fill(client.name)
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(1)
    await search.fill(client.displayName)
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(1)
    await search.fill(uniqueName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(0)
    await expect(page.getByText(/No (clients|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'clients listing, no results')
  })

  test('C-CLI-193 the search box finds a client by its name even when the display name is different', async ({ page, operator }) => {
    knownBug('UIX-232', 'the listing sends the search term as the name AND the display name, so a client is found only when both contain it')
    const name = uniqueName('qa-named')
    await operator.api('POST', '/api/v1/clients', {
      name,
      display_name: 'Medlexer Public Portal',
      client_type: 'spa',
      status: 'active',
      config: { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' },
    })
    await page.goto(`/clients?search=${name}`)
    await expect(page.getByRole('row').filter({ hasText: name })).toHaveCount(1)
  })

  test('C-CLI-171 the status filter narrows the list and survives a reload', async ({ page, operator }) => {
    const label = `qa-flt${randomBytes(2).toString('hex').slice(0, 4)}`
    const [active, inactive] = [await seedClient(operator, { type: 'spa', label }), await seedClient(operator, { type: 'spa', label, status: 'inactive' })]
    await page.goto(`/clients?search=${label}`)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
  })

  test('C-CLI-172 the client type filter narrows the list to that type', async ({ page, operator }) => {
    const label = `qa-typ${randomBytes(2).toString('hex').slice(0, 4)}`
    const [spa, m2m] = [await seedClient(operator, { type: 'spa', label }), await seedClient(operator, { type: 'm2m', label })]
    await page.goto(`/clients?search=${label}`)
    await expect(page.getByRole('row').filter({ hasText: spa.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'm2m', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: spa.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: m2m.name })).toHaveCount(1)
    await expect(page.getByRole('row').filter({ hasText: m2m.name })).toContainText('Machine to Machine')
  })

  test('C-CLI-173 the system filter separates the built-in clients from the ones an operator made', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa', label: 'qa-sys' })
    await expect(await openSystemClientRow(page)).toContainText('System')
    await page.goto(`/clients?search=${client.name}`)
    await expect(page.getByRole('row').filter({ hasText: client.name })).not.toContainText('System')
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'system', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(0)
  })

  test('C-CLI-174 a row opens the details page; back returns to the same filtered list', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa', label: 'qa-rownav' })
    const row = await openListingFor(page, client.name)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/clients/${client.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(1)
  })

  test('C-CLI-175 the overview and header show the client as saved; the OAuth & Tokens tab shows its configuration', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'traditional', label: 'qa-overview' })
    await openDetails(page, client)
    await expect(page.getByText(client.id)).toBeVisible()
    await expect(page.getByText('Traditional Web').first()).toBeVisible()
    await expect(page.getByText('app.example.com').first()).toBeVisible()
    await page.getByRole('tab', { name: 'OAuth & Tokens' }).click()
    const panel = page.getByRole('tabpanel', { name: 'OAuth & Tokens' })
    await expect(panel).toContainText('client_secret_basic')
    await expect(panel).toContainText('authorization_code')
    await expectNoRawTranslationKeys(page, 'OAuth & Tokens tab')
  })

  test('C-CLI-176 the Metadata tab shows the client\'s extra configuration under catalog headings, never raw keys', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa', label: 'qa-meta' })
    await openDetails(page, client, 'metadata')
    const panel = page.getByRole('tabpanel', { name: 'Metadata' })
    await expect(panel).toContainText('Client Metadata')
    await expect(panel.getByText(/Loading/)).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'Metadata tab')
  })

  test('C-CLI-177 the tab in the URL survives a reload', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m', label: 'qa-tab' })
    await openDetails(page, client, 'credentials')
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Credentials' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tabpanel', { name: 'Credentials' })).toContainText('Confidential client')
  })

  test('C-CLI-178 axe scan and raw-key check: the listing, the row menu and every details tab', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m', label: 'qa-scan' })
    const row = await openListingFor(page, client.name)
    await expectAccessible(page, '/clients', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/clients')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await page.keyboard.press('Escape')
    await openDetails(page, client)
    await expectAccessible(page, 'details › Overview', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'details › Overview')
    for (const tab of ['Credentials', 'OAuth & Tokens', 'URIs & Origins', 'API Permissions', 'Metadata']) {
      await page.getByRole('tab', { name: tab }).click()
      const panel = page.getByRole('tabpanel', { name: tab })
      await expect(panel).toBeVisible()
      await expect(panel.getByText(/Loading/)).toHaveCount(0)
      await expectAccessible(page, `details › ${tab}`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `details › ${tab}`)
    }
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
  })

  test('C-CLI-179 keyboard only: Tab reaches search, then New Client; Enter opens /clients/create', async ({ page }) => {
    await page.goto('/clients')
    const search = page.getByRole('textbox', { name: /Search clients/ })
    await search.focus()
    const create = page.getByRole('button', { name: 'New Client' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/clients\/create$/)
  })
})

test.describe('permission denied for a lesser role', () => {
  const READ = ['client:read', 'client:config:read', 'client:uri:read', 'client:api:read', 'client:role:read', 'client:identity_provider:read']

  test('C-CLI-180 a client:read-only admin sees the list but not New Client; /clients/create and /clients/:id/edit are refused', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(READ, 'qa-cli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const client = await seedClient(operator, { type: 'spa', label: 'qa-denied' })
    await signInToConsole(page, lesser)
    await openListingFor(page, client.name)
    await expect(page.getByRole('button', { name: 'New Client' })).toHaveCount(0)
    await page.goto('/clients/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/clients/${client.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-CLI-181 a client:read-only admin is not offered Edit, status, Delete, Rotate Secret, Add API, Assign Role or Connect provider', async ({ page, operator, readyUser }) => {
    knownBug('UIX-233', 'the client row menu, the details header and the tabs offer write actions the caller\'s role cannot perform')
    const reader = await operator.role(READ, 'qa-cli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const client = await seedClient(operator, { type: 'm2m', label: 'qa-denied2' })
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, client.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, client)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    const tabs: [string, string][] = [
      ['credentials', 'Rotate Secret'],
      ['apis', 'Add API'],
      ['roles', 'Assign Role'],
      ['identity-providers', 'Connect provider'],
    ]
    for (const [tab, button] of tabs) {
      await page.goto(`/clients/${client.id}?tab=${tab}`)
      await expect(page.getByRole('heading', { name: client.displayName })).toBeVisible()
      await expect(page.getByRole('button', { name: button }), `${button} on ${tab}`).toHaveCount(0)
    }
  })

  test('C-CLI-182 writes from a client:read-only session are refused by the server (403), nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(READ, 'qa-cli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const [client, role] = [await seedClient(operator, { type: 'm2m', label: 'qa-denied3' }), await operator.role([], 'qa-cli-role')]
    await signInToConsole(page, lesser)
    const name = uniqueName('qa-forbid')
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/clients', { name, display_name: 'Forbidden client', client_type: 'spa', status: 'active', config }),
      await pageFetch(page, 'PUT', `/api/v1/clients/${client.id}`, { name: client.name, display_name: 'Hijacked client', client_type: 'm2m', status: 'active', config }),
      await pageFetch(page, 'PUT', `/api/v1/clients/${client.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'DELETE', `/api/v1/clients/${client.id}`),
      await pageFetch(page, 'POST', `/api/v1/clients/${client.id}/rotate-secret`, { grace_period_hours: 0 }),
      await pageFetch(page, 'PUT', `/api/v1/clients/${client.id}/uris`, { redirect_uri: ['https://evil.example.com/cb'] }),
      await pageFetch(page, 'POST', `/api/v1/clients/${client.id}/roles`, { role_ids: [role.id] }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403, 403, 403])
    expect((await getClient(operator, client.id)).display_name).toBe(client.displayName)
    expect((await getClient(operator, client.id)).status).toBe('active')
    expect((await operator.api<{ rows: unknown[] }>('GET', `/api/v1/clients?page=1&limit=10&name=${name}`)).rows).toHaveLength(0)
  })

  test('C-CLI-183 a user with no client permissions cannot read clients, and the Applications page refuses them', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-no-cli')
    const lesser = await readyUser({ roleIds: [none.id] })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', '/api/v1/clients?page=1&limit=1')).status).toBe(403)
    await page.goto('/clients')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-CLI-184 a lesser admin cannot rotate the secret of a client, and the refusal carries no secret', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(READ, 'qa-cli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const client = await seedClient(operator, { type: 'm2m', label: 'qa-denied4' })
    await signInToConsole(page, lesser)
    const res = await pageFetch(page, 'POST', `/api/v1/clients/${client.id}/rotate-secret`, { grace_period_hours: 0 })
    expect(res.status).toBe(403)
    expect(JSON.stringify(res.body)).not.toContain('client_secret')
  })
})

test.describe('cross-tenant isolation', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-190 another tenant\'s client is not found in this console: details, edit, listing search', async ({ page, operator, otherTenant }) => {
    const client = await foreignClient(operator, otherTenant.tenant.id)
    await page.goto(`/clients/${client.id}`)
    await expect(page.getByRole('heading', { name: 'Client not found' })).toBeVisible()
    await page.goto(`/clients/${client.id}/edit`)
    await expect(page.getByRole('heading', { name: 'Client not found' })).toBeVisible()
    await page.goto(`/clients?search=${client.name}`)
    await expect(page.getByText(/No (clients|results)/).first()).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: client.name })).toHaveCount(0)
  })

  test('C-CLI-191 the tenant API answers 404 for another tenant\'s client, for reads and writes alike', async ({ page, operator, otherTenant }) => {
    const client = await foreignClient(operator, otherTenant.tenant.id)
    const base = `/api/v1/clients/${client.id}`
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    const attempts = [
      await pageFetch(page, 'GET', base),
      await pageFetch(page, 'GET', `${base}/config`),
      await pageFetch(page, 'GET', `${base}/uris`),
      await pageFetch(page, 'GET', `${base}/apis`),
      await pageFetch(page, 'GET', `${base}/roles`),
      await pageFetch(page, 'GET', `${base}/identity_providers`),
      await pageFetch(page, 'PUT', base, { name: client.name, display_name: 'Hijacked client', client_type: 'spa', status: 'active', config }),
      await pageFetch(page, 'PUT', `${base}/status`, { status: 'inactive' }),
      await pageFetch(page, 'POST', `${base}/rotate-secret`, { grace_period_hours: 0 }),
      await pageFetch(page, 'PUT', `${base}/uris`, { redirect_uri: ['https://evil.example.com/cb'] }),
      await pageFetch(page, 'DELETE', base),
    ]
    expect(attempts.map((a) => a.status)).toEqual(Array(11).fill(404))
    const still = await operator.api<{ display_name: string; status: string }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/clients/${client.id}`)
    expect(still).toMatchObject({ display_name: 'Foreign tenant client', status: 'active' })
  })

  test('C-CLI-192 creating a client with the name another tenant uses succeeds: uniqueness is per tenant', async ({ page, operator, otherTenant }) => {
    const foreign = await foreignClient(operator, otherTenant.tenant.id)
    const res = await pageFetch(page, 'POST', '/api/v1/clients', {
      name: foreign.name,
      display_name: 'Mine, same name as theirs',
      client_type: 'spa',
      status: 'active',
      config: { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' },
    })
    expect(res.status).toBe(201)
  })
})
