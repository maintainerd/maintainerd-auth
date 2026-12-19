import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { ApiForm, findApis, getApi, HEADER_KBD, hex, openDetails, openListingFor, seedApi, seedOtherTenantApi, seedPermission, seedService } from './apis'

// Console › APIs: listing, permission denied for a lesser role, cross-tenant
// isolation and page-level scans (docs/qa/README.md, console/apis C-API-100…).

test.describe.configure({ timeout: 90_000 })

test.describe('apis listing', () => {
  test.beforeEach(async ({ page, admin }) => { await signInToConsole(page, admin) })

  test('C-API-100 the listing shows the API, its service and status', async ({ page, operator }) => {
    const api = await seedApi(operator, { displayName: 'Medlexer Billing Gateway' })
    await page.goto('/apis?sortBy=created_at&sortOrder=desc&limit=100')
    const row = page.getByRole('row').filter({ hasText: api.name })
    await expect(row).toContainText('Medlexer Billing Gateway')
    await expect(row).toContainText(api.serviceDisplayName)
    await expect(row).toContainText(/active/i)
  })

  test('C-API-100b the search box finds an API by its name alone, and by its display name alone', async ({ page, operator }) => {
    knownBug('UIX-237', 'the listing search sends the term as both name and display_name filters, which the server ANDs: a name alone finds nothing')
    const api = await seedApi(operator, { displayName: 'Medlexer Billing Gateway' })
    await page.goto('/apis')
    for (const term of [api.name, 'Medlexer Billing']) {
      const answered = page.waitForResponse((r) => r.url().includes('/api/v1/apis?') && r.url().includes(`=${encodeURIComponent(term)}`))
      await page.getByRole('textbox', { name: /Search APIs/ }).fill(term)
      await answered
      await expect(page.getByRole('row').filter({ hasText: api.name }), `search ${term}`).toHaveCount(1)
    }
  })

  test('C-API-101 a miss shows the empty state, with no raw keys', async ({ page }) => {
    await page.goto(`/apis?search=${hex(8)}-nothing`)
    await expect(page.getByText('No APIs yet').or(page.getByText(/No (results|APIs)/)).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'apis listing, no results')
  })

  test('C-API-102 the Status and Type filters narrow the list and survive a reload', async ({ page, operator }) => {
    const [active, inactive] = [await seedApi(operator), await seedApi(operator, { status: 'inactive' })]
    await page.goto('/apis?sortBy=created_at&sortOrder=desc&limit=100')
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.goto('/apis?is_system=system')
    await expect(page.getByRole('row').filter({ hasText: 'Auth API' }).first()).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(0)
  })

  test('C-API-103 a row opens the details page (header, type, Permissions tab); Back returns to the same filtered list', async ({ page, operator }) => {
    const api = await seedApi(operator, { identifier: `https://api.example.com/${hex(8)}` })
    await seedPermission(operator, api.id)
    await page.goto('/apis?sortBy=created_at&sortOrder=desc&limit=100')
        await page.getByRole('row').filter({ hasText: api.name }).getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/apis/${api.id}$`))
    await expect(page.getByRole('heading', { name: api.displayName })).toBeVisible()
    await expect(page.getByText(api.identifier)).toBeVisible()
    await expect(page.getByText(api.serviceDisplayName)).toBeVisible()
    await expect(page.getByText('Custom API')).toBeVisible()
    await expect(page.getByText('Permissions assigned to this API')).toBeVisible()
    await page.goBack()
    await expect(page).toHaveURL(/\/apis\?sortBy=created_at&sortOrder=desc&limit=100/)
    await expect(page.getByRole('row').filter({ hasText: api.name })).toHaveCount(1)
  })

  test('C-API-104 the details header of a system API says so', async ({ page, operator }) => {
    const auth = (await operator.api<{ rows: { api_id: string; name: string; display_name: string }[] }>('GET', '/api/v1/apis?page=1&limit=10&name=auth&is_system=true')).rows.find((a) => a.name === 'auth')!
    await openDetails(page, { id: auth.api_id, displayName: auth.display_name })
    await expect(page.getByText('System API')).toBeVisible()
  })

  test('C-API-105 axe scan and raw-key check: the listing, its filter popover and row menu, and the details page', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const row = await openListingFor(page, api.name)
    await expectAccessible(page, '/apis', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/apis')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'row menu')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Filters' }).click()
    await expectAccessible(page, 'filter popover', { include: '[role="dialog"]' })
    await page.keyboard.press('Escape')
    await openDetails(page, api)
    await expect(page.getByRole('heading', { name: 'No permissions' })).toBeVisible()
    await expectAccessible(page, 'details', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'details')
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
  })

  test('C-API-106 keyboard only: Tab from the search to New API, Enter opens /apis/create', async ({ page }) => {
    await page.goto('/apis')
    await page.getByRole('textbox', { name: /Search APIs/ }).focus()
    const create = page.getByRole('button', { name: 'New API' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/apis\/create$/)
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-API-110 an api:read-only admin sees the list, but /apis/create and /apis/:id/edit are refused', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['api:read', 'service:read', 'permission:read'], 'qa-api-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const api = await seedApi(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, api.name)
    await expect(page.getByRole('button', { name: 'New API' })).toHaveCount(0)
    for (const path of ['/apis/create', `/apis/${api.id}/edit`]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    }
  })

  test('C-API-111 an api:read-only admin is not offered Edit, status, Delete, Add Permission or permission row actions', async ({ page, operator, readyUser }) => {
    knownBug('UIX-233', 'row menus, details headers and tabs offer write actions the caller\'s role cannot perform')
    const reader = await operator.role(['api:read', 'service:read', 'permission:read'], 'qa-api-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, api.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, api)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Add Permission' })).toHaveCount(0)
    await expect(page.locator('[data-md-listing-item]').filter({ hasText: permission.name }).getByRole('button', { name: 'Open menu' })).toHaveCount(0)
  })

  test('C-API-112 the lesser admin\'s browser cannot write: every API and permission write answers 403 and nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['api:read', 'service:read', 'permission:read'], 'qa-api-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await signInToConsole(page, lesser)
    const body = { name: `qa-denied-${hex(4)}`, display_name: 'Denied', description: '', status: 'active', service_id: api.serviceId }
    const writes: [string, 'POST' | 'PUT' | 'DELETE', string, unknown][] = [
      ['create api', 'POST', '/api/v1/apis', body],
      ['update api', 'PUT', `/api/v1/apis/${api.id}`, { ...body, name: api.name }],
      ['api status', 'PUT', `/api/v1/apis/${api.id}/status`, { status: 'inactive' }],
      ['delete api', 'DELETE', `/api/v1/apis/${api.id}`, undefined],
      ['create permission', 'POST', '/api/v1/permissions', { name: `qa${hex(6)}:read`, description: 'd', status: 'active', api_id: api.id }],
      ['update permission', 'PUT', `/api/v1/permissions/${permission.permission_id}`, { name: permission.name, description: 'changed', status: 'active' }],
      ['permission status', 'PUT', `/api/v1/permissions/${permission.permission_id}/status`, { status: 'inactive' }],
      ['delete permission', 'DELETE', `/api/v1/permissions/${permission.permission_id}`, undefined],
    ]
    for (const [label, method, url, payload] of writes) {
      expect((await pageFetch(page, method, url, payload)).status, label).toBe(403)
    }
    expect(await getApi(operator, api.id)).toMatchObject({ name: api.name, status: 'active' })
    expect((await findApis(operator, body.name))).toHaveLength(0)
    expect(await operator.api('GET', `/api/v1/permissions/${permission.permission_id}`)).toMatchObject({ description: 'QA seeded permission', status: 'active' })
  })

  test('C-API-113 a user with no api, service or policy read permission is refused the APIs area and its reads', async ({ page, lesserUser }) => {
    await signInToConsole(page, lesserUser)
    await page.goto('/apis')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    expect((await pageFetch(page, 'GET', '/api/v1/apis?page=1&limit=5')).status).toBe(403)
    expect((await pageFetch(page, 'GET', '/api/v1/permissions?page=1&limit=5')).status).toBe(403)
  })

  test('C-API-114 write permissions without step-up are not the point: an api:create-only admin can create but not update or delete', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['api:read', 'api:create', 'service:read'], 'qa-api-creator')
    const user = await readyUser({ roleIds: [role.id] })
    const api = await seedApi(operator)
    await signInToConsole(page, user)
    await page.goto('/apis')
    await expect(page.getByRole('button', { name: 'New API' })).toBeVisible()
    const created = await pageFetch(page, 'POST', '/api/v1/apis', { name: `qa-mine-${hex(4)}`, display_name: 'Mine', description: '', status: 'active', service_id: api.serviceId })
    expect(created.status).toBe(201)
    expect((await pageFetch(page, 'PUT', `/api/v1/apis/${api.id}`, { name: api.name, display_name: 'x', description: '', status: 'active', service_id: api.serviceId })).status).toBe(403)
    expect((await pageFetch(page, 'DELETE', `/api/v1/apis/${api.id}`)).status).toBe(403)
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-API-120 another tenant\'s API is "API not found" on details and edit, and absent from the list', async ({ page, admin, operator, otherTenant }) => {
    const theirs = await seedOtherTenantApi(operator, otherTenant.tenant)
    await signInToConsole(page, admin)
    for (const path of [`/apis/${theirs.apiId}`, `/apis/${theirs.apiId}/edit`]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: 'API not found' })).toBeVisible()
    }
    await page.goto('/apis?sortBy=created_at&sortOrder=desc&limit=100')
    await expect(page.getByRole('heading', { name: 'APIs & Resources' })).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: theirs.name })).toHaveCount(0)
    expect((await findApis(operator, theirs.name))).toHaveLength(0)
  })

  test('C-API-121 the browser cannot read or change another tenant\'s API or permission: every request answers 404', async ({ page, admin, operator, otherTenant }) => {
    const theirs = await seedOtherTenantApi(operator, otherTenant.tenant)
    const mine = await seedApi(operator)
    await signInToConsole(page, admin)
    const requests: [string, 'GET' | 'POST' | 'PUT' | 'DELETE', string, unknown][] = [
      ['get api', 'GET', `/api/v1/apis/${theirs.apiId}`, undefined],
      ['update api', 'PUT', `/api/v1/apis/${theirs.apiId}`, { name: theirs.name, display_name: 'Hijacked', description: '', status: 'active', service_id: theirs.serviceId }],
      ['api status', 'PUT', `/api/v1/apis/${theirs.apiId}/status`, { status: 'inactive' }],
      ['delete api', 'DELETE', `/api/v1/apis/${theirs.apiId}`, undefined],
      ['get permission', 'GET', `/api/v1/permissions/${theirs.permissionId}`, undefined],
      ['update permission', 'PUT', `/api/v1/permissions/${theirs.permissionId}`, { name: theirs.permissionName, description: 'hijacked', status: 'active' }],
      ['permission status', 'PUT', `/api/v1/permissions/${theirs.permissionId}/status`, { status: 'inactive' }],
      ['delete permission', 'DELETE', `/api/v1/permissions/${theirs.permissionId}`, undefined],
      ['add permission to their api', 'POST', '/api/v1/permissions', { name: `qa${hex(6)}:read`, description: 'd', status: 'active', api_id: theirs.apiId }],
    ]
    for (const [label, method, url, payload] of requests) {
      expect((await pageFetch(page, method, url, payload)).status, label).toBe(404)
    }
    // Their service cannot be borrowed for my API, create or update.
    const body = { name: `qa-borrow-${hex(4)}`, display_name: 'Borrowed', description: '', status: 'active', service_id: theirs.serviceId }
    const borrowed = (await pageFetch(page, 'POST', '/api/v1/apis', body)).status
    expect([400, 404], 'create with their service').toContain(borrowed)
    const moved = (await pageFetch(page, 'PUT', `/api/v1/apis/${mine.id}`, { ...body, name: mine.name })).status
    expect([400, 404], 'move my api to their service').toContain(moved)
    expect((await getApi(operator, mine.id)).service?.service_id).toBe(mine.serviceId)
    const after = await operator.api<{ display_name: string; status: string }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/apis/${theirs.apiId}`)
    expect(after).toMatchObject({ display_name: theirs.displayName, status: 'active' })
    expect(await operator.api('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/permissions/${theirs.permissionId}`)).toMatchObject({ description: 'other tenant' })
  })

  test('C-API-122 uniqueness is per tenant for names and permission names, and global for identifiers', async ({ page, admin, operator, otherTenant }) => {
    const mine = await seedApi(operator, { identifier: `https://api.example.com/${hex(8)}` })
    const myPermission = await seedPermission(operator, mine.id)
    await signInToConsole(page, admin)
    // Same API name in the other tenant is fine…
    const theirs = await seedOtherTenantApi(operator, otherTenant.tenant, { name: mine.name })
    expect(theirs.name).toBe(mine.name)
    const base = `/api/v1/admin/tenants/${otherTenant.tenant.id}`
    // …so is the same permission name…
    expect((await operator.raw('POST', `${base}/permissions`, { name: myPermission.name, description: 'd', status: 'active', api_id: theirs.apiId })).status()).toBe(201)
    // …but an identifier is the audience of tokens, unique across all tenants.
    const clash = await operator.raw('POST', `${base}/apis`, { name: `qa-clash-${hex(4)}`, display_name: 'Clash', description: '', status: 'active', service_id: theirs.serviceId, identifier: mine.identifier })
    expect(clash.status()).toBe(409)
    // The console, in my tenant, still shows exactly one API of that name.
    expect((await findApis(operator, mine.name)).map((a) => a.api_id)).toEqual([mine.id])
  })

  test('C-API-123 the service picker of the create form never offers another tenant\'s service', async ({ page, admin, operator, otherTenant }) => {
    const base = `/api/v1/admin/tenants/${otherTenant.tenant.id}`
    const svcName = `qa-hidden-${hex(6)}`
    await operator.api('POST', `${base}/services`, { name: svcName, display_name: `QA ${svcName}`, description: '', version: 'v1', status: 'active' })
    const mine = await seedService(operator)
    await signInToConsole(page, admin)
    const form = new ApiForm(page)
    await form.openCreate()
    await form.service.click()
    await page.getByPlaceholder(/Search/).fill(`QA ${svcName}`)
    await expect(page.getByText('No service found.')).toBeVisible()
    await page.getByPlaceholder(/Search/).fill(mine.displayName)
    await expect(page.getByRole('option', { name: mine.displayName })).toHaveCount(1)
  })
})
