import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { getRole, HEADER_KBD, openDetails, openListingFor, RoleForm, rolePermissionNames, seedApi, seedPolicy } from './roles'

// Console › Roles: listing, system roles, permission denied for a lesser role,
// cross-tenant isolation and the page-level scans
// (docs/qa/README.md, console/roles C-ROL-120…).

test.describe.configure({ timeout: 90_000 })

test.describe('roles listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-120 search finds a role by name and by description; a miss shows the empty state', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-find')
    await page.goto('/roles')
    const search = page.getByRole('textbox', { name: /Search roles/ })
    await search.fill(role.name)
    await expect(page.getByRole('row').filter({ hasText: role.name })).toHaveCount(1)
    await search.fill('Full system access')
    await expect(page.getByRole('row').filter({ hasText: 'super-admin' })).toHaveCount(1)
    await search.fill(uniqueName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: role.name })).toHaveCount(0)
    await expect(page.getByText(/No (roles|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'roles listing, no results')
  })

  test('C-ROL-121 the status filter narrows the list and survives a reload', async ({ page, operator }) => {
    const label = `qa-flt-${randomBytes(2).toString('hex').slice(0, 4)}`
    const [active, inactive] = [await operator.role([], label), await operator.role([], label)]
    await operator.api('PUT', `/api/v1/roles/${inactive.id}/status`, { status: 'inactive' })
    await page.goto(`/roles?search=${label}`)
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

  test('C-ROL-122 a row opens the details page; back returns to the same filtered list', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-rownav')
    const row = await openListingFor(page, role.name)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/roles/${role.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: role.name })).toHaveCount(1)
  })

  test('C-ROL-123 the system and default roles are marked, and the details header says so', async ({ page, operator }) => {
    const row = await openListingFor(page, 'registered')
    await expect(row).toContainText('System')
    await expect(row).toContainText('Default')
    await openDetails(page, { id: await operator.roleIdByName('registered'), name: 'registered' })
    await expect(page.getByText('System Role')).toBeVisible()
    await expect(page.getByText('Default role assigned to new users')).toBeVisible()
    const custom = await operator.role([], 'qa-custom')
    await openDetails(page, custom)
    await expect(page.getByText('Custom Role')).toBeVisible()
  })

  test('C-ROL-124 a system role\'s edit form is read-only: the name is disabled and Update Role cannot be pressed', async ({ page, operator }) => {
    const form = new RoleForm(page)
    await page.goto(`/roles/${await operator.roleIdByName('super-admin')}/edit`)
    await expect(form.name).toHaveValue('super-admin')
    await expect(form.name).toBeDisabled()
    await expect(form.update).toBeDisabled()
    await expect(page.getByText('This is a system role.')).toBeVisible()
  })

  test('C-ROL-125 the details header of a system role hides Edit and the actions menu', async ({ page, operator }) => {
    await openDetails(page, { id: await operator.roleIdByName('super-admin'), name: 'super-admin' })
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
  })

  test('C-ROL-126 axe scan and raw-key check: the listing, the row menu and every details tab', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-scan')
    const row = await openListingFor(page, role.name)
    await expectAccessible(page, '/roles', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/roles')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'row menu')
    await page.keyboard.press('Escape')
    await openDetails(page, role)
    for (const tab of ['Permissions', 'Policies']) {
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

  test('C-ROL-127 keyboard only: Tab reaches search, then New Role; Enter opens /roles/create', async ({ page }) => {
    await page.goto('/roles')
    const search = page.getByRole('textbox', { name: /Search roles/ })
    await search.focus()
    const newRole = page.getByRole('button', { name: 'New Role' })
    for (let i = 0; i < 6 && !(await newRole.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(newRole).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/roles\/create$/)
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-ROL-130 a role:read-only admin sees the list but not New Role; /roles/create and /roles/:id/edit are refused', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['role:read', 'user:read'], 'qa-role-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const target = await operator.role([], 'qa-denied')
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Role' })).toHaveCount(0)
    await page.goto('/roles/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/roles/${target.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-ROL-131 a role:read-only admin is not offered Edit, status, Delete, Add Permission, Add Users or Attach policy', async ({ page, operator, readyUser }) => {
    knownBug('UIX-233', 'the role row menu, the details header and the Permissions and Users tabs offer write actions the caller\'s role cannot perform')
    const reader = await operator.role(['role:read', 'user:read'], 'qa-role-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const target = await operator.role([], 'qa-denied2')
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, target.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, target)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Add Permission' })).toHaveCount(0)
    await page.getByRole('tab', { name: 'Users' }).click()
    await expect(page.getByRole('button', { name: 'Add Users' })).toHaveCount(0)
    await page.getByRole('tab', { name: 'Policies' }).click()
    await expect(page.getByRole('button', { name: 'Attach policy' })).toHaveCount(0)
  })

  test('C-ROL-132 writes from a role:read-only session are refused by the server (403), nothing changes', async ({ page, operator, readyUser, seedUser }) => {
    const reader = await operator.role(['role:read', 'user:read'], 'qa-role-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const [target, user, policy, api] = [await operator.role([], 'qa-denied3'), await seedUser(), await seedPolicy(operator), await seedApi(operator, 1)]
    await signInToConsole(page, lesser)
    const name = uniqueName('qa-forbid')
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/roles', { name, status: 'active' }),
      await pageFetch(page, 'PUT', `/api/v1/roles/${target.id}`, { name: target.name, description: 'hijacked', status: 'active' }),
      await pageFetch(page, 'PUT', `/api/v1/roles/${target.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'POST', `/api/v1/roles/${target.id}/permissions`, { permissions: [api.permissions[0].id] }),
      await pageFetch(page, 'POST', `/api/v1/roles/${target.id}/policies/${policy.id}`, {}),
      await pageFetch(page, 'POST', `/api/v1/users/${user.id}/roles`, { role_ids: [target.id] }),
      await pageFetch(page, 'DELETE', `/api/v1/roles/${target.id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403, 403, 403])
    const saved = await getRole(operator, target.id)
    expect(saved).toMatchObject({ description: 'QA seeded role', status: 'active' })
    expect(await rolePermissionNames(operator, target.id)).toEqual([])
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(target.id)
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-ROL-133 a user with no role permissions at all cannot read roles either', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-no-role')
    const lesser = await readyUser({ roleIds: [none.id] })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', '/api/v1/roles?page=1&limit=1')).status).toBe(403)
    await page.goto('/roles')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-ROL-134 a lesser admin cannot grant themselves a role or a permission', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['role:read', 'user:read'], 'qa-role-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const api = await seedApi(operator, 1)
    await signInToConsole(page, lesser)
    const superAdmin = await operator.superAdminRole()
    expect((await pageFetch(page, 'POST', `/api/v1/users/${lesser.id}/roles`, { role_ids: [superAdmin] })).status).toBe(403)
    expect((await pageFetch(page, 'POST', `/api/v1/roles/${reader.id}/permissions`, { permissions: [api.permissions[0].id] })).status).toBe(403)
    expect((await operator.userRoles(lesser.id)).map((r) => r.name)).not.toContain('super-admin')
    expect(await rolePermissionNames(operator, reader.id)).not.toContain(api.permissions[0].name)
  })
})

test.describe('cross-tenant isolation', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  /** A custom role created inside the other tenant. */
  async function foreignRole(operator: import('../../../lib/qa/operator').Operator, tenantId: string, name = uniqueName('qa-foreign')) {
    const created = await operator.api<{ role_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/roles`, { name, description: 'other tenant', status: 'active' })
    return { id: created.role_id, name }
  }

  test('C-ROL-140 another tenant\'s role is not found in this console: details, edit, listing search', async ({ page, operator, otherTenant }) => {
    const role = await foreignRole(operator, otherTenant.tenant.id)
    await page.goto(`/roles/${role.id}`)
    await expect(page.getByRole('heading', { name: 'Role not found' })).toBeVisible()
    await page.goto(`/roles/${role.id}/edit`)
    await expect(page.getByRole('heading', { name: 'Role not found' })).toBeVisible()
    await page.goto('/roles')
    await page.getByRole('textbox', { name: /Search roles/ }).fill(role.name)
    await expect(page.getByText(/No (roles|results)/).first()).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: role.name })).toHaveCount(0)
  })

  test('C-ROL-141 the tenant API answers 404 for another tenant\'s role, for reads and writes alike', async ({ page, operator, otherTenant, seedUser }) => {
    const role = await foreignRole(operator, otherTenant.tenant.id)
    const [policy, api, user] = [await seedPolicy(operator), await seedApi(operator, 1), await seedUser()]
    const attempts = [
      await pageFetch(page, 'GET', `/api/v1/roles/${role.id}`),
      await pageFetch(page, 'GET', `/api/v1/roles/${role.id}/permissions?page=1&limit=10`),
      await pageFetch(page, 'GET', `/api/v1/roles/${role.id}/policies`),
      await pageFetch(page, 'PUT', `/api/v1/roles/${role.id}`, { name: role.name, description: 'hijacked', status: 'active' }),
      await pageFetch(page, 'PUT', `/api/v1/roles/${role.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [api.permissions[0].id] }),
      await pageFetch(page, 'POST', `/api/v1/roles/${role.id}/policies/${policy.id}`, {}),
      await pageFetch(page, 'POST', `/api/v1/users/${user.id}/roles`, { role_ids: [role.id] }),
      await pageFetch(page, 'DELETE', `/api/v1/roles/${role.id}`),
    ]
    expect(attempts.slice(0, 7).map((a) => a.status)).toEqual([404, 404, 404, 404, 404, 404, 404])
    expect([400, 404]).toContain(attempts[7].status)
    expect(attempts[8].status).toBe(404)
    const still = await operator.api<{ description: string; status: string }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/roles/${role.id}`)
    expect(still).toMatchObject({ description: 'other tenant', status: 'active' })
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(role.id)
  })

  test('C-ROL-142 another tenant\'s permission and policy cannot be put on this tenant\'s role', async ({ operator, otherTenant }) => {
    const role = await operator.role([], 'qa-mine')
    const foreignPermissions = await operator.api<{ rows: { permission_id: string; name: string }[] }>(
      'GET',
      `/api/v1/admin/tenants/${otherTenant.tenant.id}/permissions?page=1&limit=5`,
    )
    expect(foreignPermissions.rows.length).toBeGreaterThan(0)
    const res = await operator.raw('POST', `/api/v1/roles/${role.id}/permissions`, { permissions: [foreignPermissions.rows[0].permission_id] })
    expect([400, 404]).toContain(res.status())
    expect(await rolePermissionNames(operator, role.id)).toEqual([])
    const foreignPolicy = await operator.api<{ policy_id: string }>('POST', `/api/v1/admin/tenants/${otherTenant.tenant.id}/policies`, {
      name: uniqueName('qa-fpol'),
      version: 'v1',
      status: 'active',
      document: { version: 'v1', statement: [{ effect: 'allow', action: ['user:read'], resource: ['auth:*'] }] },
    })
    const attach = await operator.raw('POST', `/api/v1/roles/${role.id}/policies/${foreignPolicy.policy_id}`, {})
    expect([400, 404]).toContain(attach.status())
  })

  test('C-ROL-143 creating a role with the name another tenant uses succeeds: uniqueness is per tenant', async ({ page, operator, otherTenant }) => {
    const foreign = await foreignRole(operator, otherTenant.tenant.id)
    const res = await pageFetch(page, 'POST', '/api/v1/roles', { name: foreign.name, description: 'mine', status: 'active' })
    expect(res.status).toBe(201)
    // and the system role names exist once per tenant: the other tenant has its own super-admin
    const theirs = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/roles?page=1&limit=20`)
    expect(theirs.rows.map((r) => r.name)).toContain('super-admin')
  })
})
