import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { foreignResources } from '../../../lib/qa/tenantAdmin'
import { slug } from '../../../lib/qa/authSeed'
import { getFlow, HEADER_KBD, openDetails, openListingFor, seedClient, seedFlow } from './flows'

// Console › Registration flows: permission denied for a lesser role and
// cross-tenant isolation (docs/qa/README.md, console/registration-flows C-REG-110…).

test.describe.configure({ timeout: 150_000 })

test.describe('permission denied for a lesser role', () => {
  async function reader(operator: import('../../../lib/qa/operator').Operator, readyUser: import('../../../lib/qa/fixtures').QaFixtures['readyUser'], label: string) {
    const role = await operator.role(['registration-flow:read', 'role:read', 'client:read'], label)
    return readyUser({ roleIds: [role.id] })
  }

  test('C-REG-110 a registration-flow:read-only admin sees the list but not New Registration Flow; the create and edit routes are refused', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser, 'qa-flow-reader')
    const target = await seedFlow(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Registration Flow' })).toHaveCount(0)
    await page.goto('/registration-flows/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/registration-flows/${target.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-REG-111 a registration-flow:read-only admin is not offered Edit, status, Delete, Assign Role or Remove Role', async ({ page, operator, readyUser }) => {
    knownBug('UIX-256', 'the registration flow menus, header and Roles tab offer Edit, status, Delete, Assign Role and Remove Role to a role that only holds registration-flow:read (same class as UIX-233)')
    const lesser = await reader(operator, readyUser, 'qa-flow-reader')
    const target = await seedFlow(operator)
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, target.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, target)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await page.getByRole('tab', { name: 'Roles' }).click()
    await expect(page.getByRole('button', { name: 'Assign Role' })).toHaveCount(0)
  })

  test('C-REG-112 writes from a registration-flow:read-only session are refused by the server (403), nothing changes', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser, 'qa-flow-reader')
    const [target, client] = [await seedFlow(operator), await seedClient(operator)]
    await signInToConsole(page, lesser)
    const name = slug('qa-forbid', 40)
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/registration_flows', { name, status: 'active', client_id: client.id }),
      await pageFetch(page, 'PUT', `/api/v1/registration_flows/${target.id}`, { description: 'hijacked' }),
      await pageFetch(page, 'PATCH', `/api/v1/registration_flows/${target.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'POST', `/api/v1/registration_flows/${target.id}/roles`, { role_ids: ['11111111-2222-4333-8444-555555555555'] }),
      await pageFetch(page, 'DELETE', `/api/v1/registration_flows/${target.id}/roles/11111111-2222-4333-8444-555555555555`),
      await pageFetch(page, 'DELETE', `/api/v1/registration_flows/${target.id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403, 403])
    expect(await getFlow(operator, target.id)).toMatchObject({ description: 'QA seeded flow', status: 'active' })
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-REG-113 a user with no flow permissions cannot read flows either; the route says so', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-no-flow')
    const lesser = await readyUser({ roleIds: [none.id] })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', '/api/v1/registration_flows?page=1&limit=1')).status).toBe(403)
    expect((await pageFetch(page, 'GET', '/api/v1/registration_flows/11111111-2222-4333-8444-555555555555/roles?page=1&limit=1')).status).toBe(403)
    await page.goto('/registration-flows')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'no access')
  })

  test('C-REG-114 a lesser admin cannot grant a flow a role they lack, or raise their own access through a flow', async ({ page, operator, readyUser }) => {
    const writer = await operator.role(['registration-flow:create', 'registration-flow:update', 'registration-flow:read', 'role:read', 'client:read'], 'qa-flow-writer')
    const lesser = await readyUser({ roleIds: [writer.id] })
    const [target, client] = [await seedFlow(operator), await seedClient(operator)]
    const sys = await operator.superAdminRole()
    await signInToConsole(page, lesser)
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/registration_flows', { name: slug('qa-esc', 40), status: 'active', client_id: client.id, role_ids: [sys] }),
      await pageFetch(page, 'POST', `/api/v1/registration_flows/${target.id}/roles`, { role_ids: [sys] }),
    ]
    expect(attempts.every((a) => a.status >= 400 && a.status < 500), JSON.stringify(attempts.map((a) => a.status))).toBe(true)
    expect(await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows/${target.id}/roles?page=1&limit=10`)).toMatchObject({ rows: [] })
  })

  test('C-REG-115 axe scan of the read-only listing', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser, 'qa-flow-reader')
    const target = await seedFlow(operator)
    await signInToConsole(page, lesser)
    await expect(await openListingFor(page, target.name)).toContainText(target.name)
    await expectAccessible(page, '/registration-flows read-only', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/registration-flows read-only')
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-REG-120 another tenant\'s flow is not found in this console: details, edit; every request answers 404 and nothing changes', async ({ page, admin, operator, otherTenant }) => {
    const foreign = await foreignResources(operator, otherTenant.tenant)
    try {
      await signInToConsole(page, admin)
      const id = foreign.registrationFlowId
      for (const path of [`/registration-flows/${id}`, `/registration-flows/${id}/edit`]) {
        await page.goto(path)
        await expect(page.getByRole('heading', { name: 'Registration flow not found' }), path).toBeVisible()
      }
      const mine = await seedFlow(operator)
      const attempts = [
        await pageFetch(page, 'GET', `/api/v1/registration_flows/${id}`),
        await pageFetch(page, 'GET', `/api/v1/registration_flows/${id}/roles?page=1&limit=10`),
        await pageFetch(page, 'PUT', `/api/v1/registration_flows/${id}`, { description: 'hijacked' }),
        await pageFetch(page, 'PATCH', `/api/v1/registration_flows/${id}/status`, { status: 'inactive' }),
        await pageFetch(page, 'POST', `/api/v1/registration_flows/${id}/roles`, { role_ids: [await operator.roleIdByName('registered')] }),
        await pageFetch(page, 'DELETE', `/api/v1/registration_flows/${id}`),
      ]
      expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404, 404, 404])
      const theirs = await foreign.admin.get<{ rows: { registration_flow_id: string; status: string; description?: string }[] }>('/api/v1/registration_flows?page=1&limit=10')
      expect(theirs.rows.find((r) => r.registration_flow_id === id)?.status).toBe('active')
      // Absent from this tenant's lists: neither the id nor a foreign-only flow shows up.
      const own = await operator.api<{ rows: { registration_flow_id: string }[] }>('GET', '/api/v1/registration_flows?page=1&limit=100')
      expect(own.rows.map((r) => r.registration_flow_id)).not.toContain(id)
      expect(own.rows.map((r) => r.registration_flow_id)).toContain(mine.id)
    } finally {
      await foreign.admin.dispose()
    }
  })

  test('C-REG-121 a flow cannot be built on another tenant\'s client, or given another tenant\'s role', async ({ operator, otherTenant }) => {
    const foreignClients = await operator.api<{ rows: { client_id: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/clients?page=1&limit=5`)
    const foreignRoles = await operator.api<{ rows: { role_id: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/roles?page=1&limit=5`)
    const name = slug('qa-xtenant', 40)
    const res = await operator.raw('POST', '/api/v1/registration_flows', { name, status: 'active', client_id: foreignClients.rows[0].client_id })
    expect([400, 404], `a flow on another tenant's client answered ${res.status()}`).toContain(res.status())
    const own = await seedFlow(operator)
    const assign = await operator.raw('POST', `/api/v1/registration_flows/${own.id}/roles`, { role_ids: [foreignRoles.rows[0].role_id] })
    expect([400, 403, 404], `another tenant's role answered ${assign.status()}`).toContain(assign.status())
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
    expect(await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows/${own.id}/roles?page=1&limit=10`)).toMatchObject({ rows: [] })
  })
})
