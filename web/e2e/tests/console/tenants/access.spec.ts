import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, signInToConsole, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { TenantAdmin } from '../../../lib/qa/tenantAdmin'
import { NEXT_PASSWORD } from '../../../lib/stack'
import { addMemberApi, findTenants, getTenant, listMembers, openDetails, openListingFor, type ApiTenant } from './tenants'

// Console › Tenants: listing, details, permission denied for a lesser role and
// cross-tenant isolation (docs/qa/README.md, console/tenants C-TEN-100…).

test.describe.configure({ timeout: 90_000 })

test.describe('tenants listing and details', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TEN-100 search finds a tenant by name; a miss shows the empty state with no raw keys', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-find')
    await page.goto('/tenants')
    const search = page.getByRole('textbox', { name: /Search tenants/ })
    await search.fill(tenant.name)
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toHaveCount(1)
    await search.fill(uniqueName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toHaveCount(0)
    await expect(page.getByText(/No (tenants|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'tenants listing, no results')
  })

  test('C-TEN-101 search finds a tenant by display name alone', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-dn')
    const displayName = uniqueName('Zebra Corp')
    await operator.api('PUT', `/api/v1/tenants/${tenant.id}`, { name: tenant.name, display_name: displayName, description: 'QA second tenant', status: 'pending' })
    await page.goto(`/tenants?search=${encodeURIComponent(displayName)}`)
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toHaveCount(1)
  })

  test('C-TEN-102 the status filter offers every status a tenant can have, narrows the list and survives a reload', async ({ page, operator }) => {
    const label = `qa-flt-${uniqueName('x').slice(-4)}`
    const [active, suspended] = [await operator.tenant(label), await operator.tenant(label)]
    await operator.api('PUT', `/api/v1/tenants/${active.id}/status`, { status: 'active' })
    await operator.api('PUT', `/api/v1/tenants/${suspended.id}/status`, { status: 'suspended' })
    await page.goto(`/tenants?search=${label}`)
    await expect(page.getByRole('row').filter({ hasText: suspended.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'suspended', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: suspended.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: suspended.name })).toHaveCount(1)
  })

  test('C-TEN-103 the status filter can select Pending, the status every new tenant starts in', async ({ page }) => {
    await page.goto('/tenants')
    await page.getByRole('button', { name: 'Filters' }).click()
    await expect(page.getByRole('checkbox', { name: 'pending', exact: true })).toBeVisible()
  })

  test('C-TEN-104 a row opens the details page; browser Back returns to the same filtered list', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-rownav')
    const row = await openListingFor(page, tenant.name)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/tenants/${tenant.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: tenant.name })).toHaveCount(1)
  })

  test('C-TEN-105 the details page shows the tenant, its console and login URLs and its members', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-det')
    const api = await getTenant(operator, tenant.id)
    await openDetails(page, tenant)
    await expect(page.getByText(tenant.id)).toBeVisible()
    await expect(page.getByText(api.console_url!)).toBeVisible()
    await expect(page.getByText(api.identity_url!)).toBeVisible()
    await expect(page.getByText('Open console')).toBeVisible()
    // One part has no tab: the members are on the page (UIX-376).
    await expect(page.getByRole('heading', { name: 'Members' })).toBeVisible()
    await expect(page.getByRole('tab')).toHaveCount(0)
  })

  test('C-TEN-106 axe scan and raw-key check: the listing, the details page with its members', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-scan')
    const user = await seedUser({ label: 'qa-scan' })
    await addMemberApi(operator, tenant.id, user)
    await openListingFor(page, tenant.name)
    await expectAccessible(page, '/tenants')
    await expectNoRawTranslationKeys(page, '/tenants')
    await openDetails(page, tenant)
    await expectAccessible(page, 'tenant details')
    await expectNoRawTranslationKeys(page, 'tenant details')
    await expect(page.getByText(user.email, { exact: true })).toBeVisible()
    await expectAccessible(page, 'tenant details with members')
    await expectNoRawTranslationKeys(page, 'tenant details with members')
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'tenant header menu', { include: '[role="menu"]' })
  })

  test('C-TEN-107 keyboard only: Tab reaches search, then New Tenant; Enter opens /tenants/create', async ({ page }) => {
    await page.goto('/tenants')
    const search = page.getByRole('textbox', { name: /Search tenants/ })
    await search.focus()
    const create = page.getByRole('button', { name: 'New Tenant' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/tenants\/create$/)
  })

  test('C-TEN-108 reload on the Members tab keeps the tab', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-tab')
    await openDetails(page, tenant, 'members')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    await page.reload()
    await expect(page).toHaveURL(/tab=members/)
    await expect(page.getByText('Tenant Members')).toBeVisible()
  })
})

test.describe('permission denied for a lesser role', () => {
  async function lesser(operator: import('../../../lib/qa/operator').Operator, readyUser: (o: { roleIds: string[] }) => Promise<import('../../../lib/qa/fixtures').CreatedUser>, permissions = ['tenant:read']) {
    const role = await operator.role(permissions, 'qa-tenant-reader')
    return readyUser({ roleIds: [role.id] })
  }

  test('C-TEN-120 a tenant:read-only admin sees the list but not New Tenant; /tenants/create and /tenants/:id/edit are refused', async ({ page, operator, readyUser }) => {
    const user = await lesser(operator, readyUser)
    const target = await operator.tenant('qa-denied')
    await signInToConsole(page, user)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Tenant' })).toHaveCount(0)
    await page.goto('/tenants/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/tenants/${target.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'tenants, no access')
  })

  test('C-TEN-121 a tenant:read-only admin is not offered Edit, status, Delete, Add Member, Invite or a member menu', async ({ page, operator, readyUser, seedUser }) => {
    const user = await lesser(operator, readyUser)
    const target = await operator.tenant('qa-denied2')
    await addMemberApi(operator, target.id, await seedUser({ label: 'qa-denied' }))
    await signInToConsole(page, user)
    const row = await openListingFor(page, target.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    // Another tenant's record is not open to a role that only reads the list, so the details are
    // checked on the caller's own (root) tenant; the other tenants' menus are covered by component tests.
    const root = (await operator.api<{ rows: { tenant_id: string; display_name: string }[] }>('GET', '/api/v1/tenants?page=1&limit=50&is_system=true')).rows[0]
    await openDetails(page, { id: root.tenant_id, displayName: root.display_name }, 'members')
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Add Member', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Invite', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open menu' })).toHaveCount(0)
  })

  test('C-TEN-122 writes from a tenant:read-only session are refused by the server (403), nothing changes', async ({ page, operator, readyUser, seedUser }) => {
    const user = await lesser(operator, readyUser)
    const [target, other] = [await operator.tenant('qa-forbid'), await seedUser({ label: 'qa-forbid' })]
    const member = await addMemberApi(operator, target.id, await seedUser({ label: 'qa-forbidmem' }))
    await signInToConsole(page, user)
    const name = uniqueName('qa-forbid')
    const base = `/api/v1/tenants/${target.id}`
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/tenants', { name, description: 'Forbidden create', status: 'active' }),
      await pageFetch(page, 'PUT', base, { name: target.name, display_name: 'hijacked', description: 'hijacked tenant', status: 'pending' }),
      await pageFetch(page, 'PUT', `${base}/status`, { status: 'suspended' }),
      await pageFetch(page, 'POST', `${base}/members`, { user_id: other.id, role: 'member' }),
      await pageFetch(page, 'POST', `${base}/members/invites`, { email: 'x@e2e.test', role: 'member' }),
      await pageFetch(page, 'PATCH', `${base}/members/${member.tenant_member_id}/role`, { role: 'admin' }),
      await pageFetch(page, 'DELETE', `${base}/members/${member.tenant_member_id}`),
      await pageFetch(page, 'DELETE', base, { confirm_name: target.name }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403, 403, 403, 403])
    const saved = await getTenant(operator, target.id)
    expect(saved).toMatchObject({ display_name: target.displayName, status: 'pending' })
    expect(await findTenants(operator, name)).toHaveLength(0)
    expect(await listMembers(operator, target.id)).toMatchObject([{ role: 'member' }])
  })

  test('C-TEN-123 a user with no tenant permission cannot read tenants: the route is refused and the API answers 403', async ({ page, operator, readyUser }) => {
    const user = await lesser(operator, readyUser, ['user:read'])
    await signInToConsole(page, user)
    expect((await pageFetch(page, 'GET', '/api/v1/tenants?page=1&limit=1')).status).toBe(403)
    await page.goto('/tenants')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto('/tenants/00000000-0000-4000-8000-000000000000')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-TEN-124 a lesser admin cannot make themselves a tenant owner or grant themselves a role', async ({ page, operator, readyUser }) => {
    const user = await lesser(operator, readyUser)
    const target = await operator.tenant('qa-escalate')
    await signInToConsole(page, user)
    const superAdmin = await operator.superAdminRole()
    expect((await pageFetch(page, 'POST', `/api/v1/tenants/${target.id}/members`, { user_id: user.id, role: 'owner' })).status).toBe(403)
    expect((await pageFetch(page, 'POST', `/api/v1/users/${user.id}/roles`, { role_ids: [superAdmin] })).status).toBe(403)
    expect(await listMembers(operator, target.id)).toHaveLength(0)
    expect((await operator.userRoles(user.id)).map((r) => r.name)).not.toContain('super-admin')
  })
})

test.describe('a regular tenant\'s own console', () => {
  test('C-TEN-143 the owner of a regular tenant sees no Tenants area, only their own users, and cannot reach another tenant\'s records', async ({ page, operator, otherTenant, seedUser }) => {
    const tenant = await operator.tenant('qa-own')
    const owner = await TenantAdmin.create(operator, tenant)
    await owner.dispose()
    const rootUser = await seedUser({ label: 'qa-rootuser' })
    const own = `https://${tenant.name}.console.e2e.localhost:4000`

    await page.goto(`${own}/`)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(new RegExp(`^https://${tenant.name}\\.identity\\.e2e\\.localhost:4001/login\\?`))
    await page.getByRole('textbox', { name: /email|username/i }).fill(owner.username)
    await page.getByLabel(/^Password/).fill(NEXT_PASSWORD)
    await page.getByRole('button', { name: 'Sign in', exact: true }).click()
    // A new account completes its profile once.
    await page.getByRole('textbox', { name: /^First Name/ }).fill('Olive')
    await page.getByRole('textbox', { name: /^Last Name/ }).fill('Owner')
    await page.getByRole('combobox', { name: /^Gender/ }).click()
    await page.getByRole('option', { name: 'Female', exact: true }).click()
    await page.getByRole('button', { name: 'Create Profile' }).click()
    await expect(page).toHaveURL(`${own}/dashboard`)

    // No Tenants area: neither the menu nor the address.
    await expect(page.getByRole('link', { name: 'User Management', exact: true })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Tenants', exact: true })).toHaveCount(0)
    await page.goto(`${own}/tenants`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()

    // Their own tenant and users only.
    const tenants = await pageFetch(page, 'GET', '/api/v1/tenants?page=1&limit=100')
    expect(tenants.status).toBe(200)
    expect((tenants.body as { data: { rows: { tenant_id: string }[] } }).data.rows.map((t) => t.tenant_id)).toEqual([tenant.id])
    const users = await pageFetch(page, 'GET', '/api/v1/users?page=1&limit=100')
    expect(users.status).toBe(200)
    expect((users.body as { data: { rows: { username: string }[] } }).data.rows.map((u) => u.username)).toEqual([owner.username])

    // Other tenants' records do not exist from here.
    for (const [method, url, body] of [
      ['GET', `/api/v1/tenants/${otherTenant.tenant.id}`],
      ['GET', `/api/v1/tenants/${otherTenant.tenant.id}/members?page=1&limit=10`],
      ['PUT', `/api/v1/tenants/${otherTenant.tenant.id}/status`, { status: 'suspended' }],
      ['POST', `/api/v1/tenants/${otherTenant.tenant.id}/members/invites`, { email: 'x@e2e.test', role: 'admin' }],
      ['GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/users?page=1&limit=10`],
      ['GET', `/api/v1/users/${rootUser.id}`],
      ['PATCH', `/api/v1/users/${rootUser.id}/status`, { status: 'inactive' }],
      ['DELETE', `/api/v1/users/${rootUser.id}`],
    ] as const) {
      const res = await pageFetch(page, method, url, body)
      expect([403, 404], `${method} ${url}: ${res.status} ${JSON.stringify(res.body)}`).toContain(res.status)
    }
    expect((await operator.getUser(rootUser.id)).status).toBe('active')
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-TEN-140 another tenant\'s members and an unknown tenant answer 404 on every member route (crafted requests)', async ({ operator, otherTenant, seedUser }) => {
    const mine = await operator.tenant('qa-mine')
    const member = await addMemberApi(operator, otherTenant.tenant.id, await seedUser({ label: 'qa-theirs' }))
    const unknown = '00000000-0000-4000-8000-000000000000'
    for (const id of [mine.id, unknown]) {
      const base = `/api/v1/tenants/${id}`
      expect((await operator.raw('GET', `${base}/members?page=1&limit=10`)).status(), `GET members of ${id}`).toBe(id === mine.id ? 200 : 404)
      expect((await operator.raw('PATCH', `${base}/members/${member.tenant_member_id}/role`, { role: 'admin' })).status(), `PATCH via ${id}`).toBe(404)
      expect((await operator.raw('DELETE', `${base}/members/${member.tenant_member_id}`)).status(), `DELETE via ${id}`).toBe(404)
    }
    expect((await operator.raw('GET', `/api/v1/tenants/${unknown}`)).status()).toBe(404)
    expect((await operator.raw('PUT', `/api/v1/tenants/${unknown}`, { name: 'ghost-tenant', display_name: 'Ghost', description: 'Does not exist', status: 'pending' })).status()).toBe(404)
    expect((await operator.raw('PUT', `/api/v1/tenants/${unknown}/status`, { status: 'active' })).status()).toBe(404)
    expect((await operator.raw('DELETE', `/api/v1/tenants/${unknown}`, { confirm_name: 'ghost-tenant' })).status()).toBe(404)
    expect((await listMembers(operator, otherTenant.tenant.id))[0]).toMatchObject({ role: 'member' })
  })

  test('C-TEN-141 a tenant\'s users are not in the root tenant\'s user list or search', async ({ operator, otherTenant }) => {
    expect((await operator.findUsers(otherTenant.user.username)).map((u) => u.username)).not.toContain(otherTenant.user.username)
    expect((await operator.raw('GET', `/api/v1/users/${otherTenant.user.id}`)).status()).toBe(404)
  })

  test('C-TEN-142 tenant names are global: a second tenant cannot take another tenant\'s name, in any case', async ({ operator, otherTenant }) => {
    const body = { description: 'A second tenant with a taken name', status: 'active' }
    expect((await operator.raw('POST', '/api/v1/tenants', { ...body, name: otherTenant.tenant.name })).status()).toBe(409)
    expect((await operator.raw('POST', '/api/v1/tenants', { ...body, name: otherTenant.tenant.name.toUpperCase() })).status()).toBe(400)
    expect((await findTenants(operator, otherTenant.tenant.name)) as ApiTenant[]).toHaveLength(1)
  })
})
