import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { findPermissions, foreignApi, foreignPermission, getPermission, HEADER_KBD, openListingFor, permissionName, seedApi, seedPermission } from './permissions'

// Console › Permissions › permission denied for a lesser role, cross-tenant
// isolation and the server rules behind the form
// (docs/qa/README.md, console/permissions C-PRM-30…).

test.describe.configure({ timeout: 90_000 })

test.describe('permission denied for a lesser role', () => {
  test('C-PRM-30 a permission:read-only admin sees the list but is not offered New Permission', async ({ page, operator, readyUser }) => {
    knownBug('UIX-233', 'New Permission is offered to a role that holds permission:read only')
    const reader = await operator.role(['permission:read', 'user:read'], 'qa-prm-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const target = await seedPermission(operator, await seedApi(operator))
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Permission' })).toHaveCount(0)
  })

  test('C-PRM-31 every write from a permission:read-only session is refused by the server (403), nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['permission:read', 'user:read'], 'qa-prm-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const api = await seedApi(operator)
    const target = await seedPermission(operator, api)
    await signInToConsole(page, lesser)
    const name = permissionName('forbid')
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/permissions', { name, description: 'x', status: 'active', api_id: api.id }),
      await pageFetch(page, 'PUT', `/api/v1/permissions/${target.permission_id}`, { name: target.name, description: 'hijacked', status: 'active' }),
      await pageFetch(page, 'PUT', `/api/v1/permissions/${target.permission_id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'DELETE', `/api/v1/permissions/${target.permission_id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403])
    expect(await getPermission(operator, target.permission_id)).toMatchObject({ description: target.description, status: 'active' })
    expect(await findPermissions(operator, name)).toEqual([])
  })

  test('C-PRM-32 an admin without permission:read gets "You don\'t have access" on /permissions and a 403 from the API', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-no-prm')
    const lesser = await readyUser({ roleIds: [none.id] })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', '/api/v1/permissions?page=1&limit=1')).status).toBe(403)
    await page.goto('/permissions')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectNoRawTranslationKeys(page, '/permissions, denied')
  })

  test('C-PRM-33 an admin who may create permissions cannot mint a reserved one (tenant:delete) or grant themselves access', async ({ page, operator, readyUser }) => {
    const creator = await operator.role(['permission:create', 'permission:read', 'user:read'], 'qa-prm-creator')
    const lesser = await readyUser({ roleIds: [creator.id] })
    const api = await seedApi(operator)
    await signInToConsole(page, lesser)
    for (const reserved of ['tenant:delete', 'role:create', 'permission:update', 'user:delete']) {
      const res = await pageFetch(page, 'POST', '/api/v1/permissions', { name: reserved, description: 'escalation', status: 'active', api_id: api.id })
      expect(res.status, reserved).toBe(400)
    }
    const minted = (await findPermissions(operator, 'tenant:delete')).filter((p) => !p.is_system)
    expect(minted).toEqual([])
    const superAdmin = await operator.superAdminRole()
    expect((await pageFetch(page, 'POST', `/api/v1/users/${lesser.id}/roles`, { role_ids: [superAdmin] })).status).toBe(403)
  })

  test('C-PRM-34 a permission cannot be renamed into a reserved namespace, nor given an over-long or malformed name', async ({ operator }) => {
    const permission = await seedPermission(operator, await seedApi(operator))
    for (const name of ['tenant:delete', 'a:b:c:d:e', 'Upper:case', 'x', `a:${'b'.repeat(50)}`]) {
      const res = await operator.raw('PUT', `/api/v1/permissions/${permission.permission_id}`, { name, description: 'renamed', status: 'active' })
      expect(res.status(), name).toBe(400)
    }
    expect((await getPermission(operator, permission.permission_id)).name).toBe(permission.name)
  })

  test('C-PRM-35 system permissions cannot be edited, deactivated or deleted', async ({ operator }) => {
    const system = await operator.api<{ rows: { permission_id: string; name: string; description: string }[] }>('GET', '/api/v1/permissions?page=1&limit=1&is_system=true')
    const target = system.rows[0]
    const attempts = [
      await operator.raw('PUT', `/api/v1/permissions/${target.permission_id}`, { name: target.name, description: 'hijacked', status: 'active' }),
      await operator.raw('PUT', `/api/v1/permissions/${target.permission_id}/status`, { status: 'inactive' }),
      await operator.raw('DELETE', `/api/v1/permissions/${target.permission_id}`),
    ]
    for (const res of attempts) expect([400, 403]).toContain(res.status())
    expect(await getPermission(operator, target.permission_id)).toMatchObject({ description: target.description, status: 'active', is_system: true })
  })
})

test.describe('permission lifecycle behind the listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-PRM-36 status, edit and delete through the API show up in the listing (the console edits permissions on the API details page)', async ({ page, operator }) => {
    const permission = await seedPermission(operator, await seedApi(operator))
    const row = await openListingFor(page, permission.name)
    await expect(row).toContainText(/active/i)
    await operator.api('PUT', `/api/v1/permissions/${permission.permission_id}/status`, { status: 'inactive' })
    await operator.api('PUT', `/api/v1/permissions/${permission.permission_id}`, { name: permission.name, description: `${permission.name} edited`, status: 'inactive' })
    await page.reload()
    await expect(row).toContainText(/inactive/i)
    await expect(row).toContainText('edited')
    await operator.api('DELETE', `/api/v1/permissions/${permission.permission_id}`)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: permission.name })).toHaveCount(0)
    expect((await operator.raw('GET', `/api/v1/permissions/${permission.permission_id}`)).status()).toBe(404)
  })
})

test.describe('cross-tenant isolation', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-PRM-40 another tenant\'s permission is absent from the listing and its search', async ({ page, operator, otherTenant }) => {
    const api = await foreignApi(operator, otherTenant.tenant.id)
    const theirs = await foreignPermission(operator, otherTenant.tenant.id, api.id)
    await page.goto('/permissions')
    await page.getByRole('textbox', { name: /Search permissions/ }).fill(theirs.name)
    await expect(page.getByText(/No (permissions|results)/).first()).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: theirs.name })).toHaveCount(0)
    expect(await findPermissions(operator, theirs.name)).toEqual([])
  })

  test('C-PRM-41 the API answers 404 for another tenant\'s permission, for reads and writes alike, and for its API on create', async ({ page, operator, otherTenant }) => {
    const api = await foreignApi(operator, otherTenant.tenant.id)
    const theirs = await foreignPermission(operator, otherTenant.tenant.id, api.id)
    const attempts = [
      await pageFetch(page, 'GET', `/api/v1/permissions/${theirs.id}`),
      await pageFetch(page, 'PUT', `/api/v1/permissions/${theirs.id}`, { name: theirs.name, description: 'hijacked', status: 'active' }),
      await pageFetch(page, 'PUT', `/api/v1/permissions/${theirs.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'DELETE', `/api/v1/permissions/${theirs.id}`),
      await pageFetch(page, 'POST', '/api/v1/permissions', { name: permissionName('x'), description: 'x', status: 'active', api_id: api.id }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404, 404])
    const still = await operator.api<{ description: string; status: string }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/permissions/${theirs.id}`)
    expect(still).toMatchObject({ description: 'other tenant', status: 'active' })
  })

  test('C-PRM-42 the same permission name can exist in another tenant: uniqueness is per tenant', async ({ page, operator, otherTenant }) => {
    const api = await foreignApi(operator, otherTenant.tenant.id)
    const theirs = await foreignPermission(operator, otherTenant.tenant.id, api.id)
    const mine = await seedApi(operator)
    const res = await pageFetch(page, 'POST', '/api/v1/permissions', { name: theirs.name, description: 'mine', status: 'active', api_id: mine.id })
    expect(res.status).toBe(201)
  })

  test('C-PRM-43 the API picker offers only this tenant\'s APIs', async ({ page, operator, otherTenant }) => {
    const api = await foreignApi(operator, otherTenant.tenant.id)
    const mine = await seedApi(operator)
    await page.goto('/permissions')
    await page.getByRole('button', { name: 'New Permission' }).click()
    await page.getByRole('combobox', { name: /^API/ }).click()
    const search = page.getByPlaceholder(/Search/).last()
    await search.fill(api.name.replace('qa-fapi-', 'Foreign API '))
    await expect(page.getByText('No API found.')).toBeVisible()
    await search.fill(mine.displayName)
    await expect(page.getByRole('option')).toHaveCount(1)
  })
})

test.describe('page-level scans', () => {
  test('C-PRM-50 axe scan and raw-key check on /permissions as a read-only admin', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['permission:read', 'user:read'], 'qa-prm-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    await signInToConsole(page, lesser)
    await page.goto('/permissions')
    await expect(page.getByRole('row').nth(1)).toBeVisible()
    await expectAccessible(page, '/permissions (reader)', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/permissions (reader)')
  })
})
