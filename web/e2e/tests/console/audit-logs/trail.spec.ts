import { expect, knownBug, pageFetch, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { RouteForm, freeType, ROUTES_API, routeFor } from '../events/events'
import { STRONG_PASSWORD } from '../users/users'
import { type AuditEntry, auditList, changesOf, entriesFor } from './audit'

// Console › Audit logs › what an administrator's actions leave in the log:
// actor, action, outcome, address, before and after (docs/qa/README.md,
// console/audit-logs C-AUD-13…17). Each case acts from its own administrator,
// whose display name is unique, so the rows are attributed without guessing.

test.describe.configure({ timeout: 120_000 })

/** A super-admin with TOTP (acr=2) whose display name no other administrator has. */
async function namedAdmin(operator: Parameters<Parameters<typeof test>[2]>[0]['operator']) {
  const label = uniqueName('qa-act').replace(/-/g, '')
  const user = await operator.readyUser({ label, totp: true, roleIds: [await operator.superAdminRole()] })
  return { user, display: `${label} Tester` }
}

function one(rows: AuditEntry[], action: string): AuditEntry {
  const matching = rows.filter((r) => r.action === action)
  expect(matching, `one ${action} row (one record per write)`).toHaveLength(1)
  return matching[0]
}

test.describe('the audit trail of administrator actions', () => {
  test('C-AUD-13 user writes made in the console: one row each, with the acting admin, the address and the outcome', async ({ page, operator }) => {
    const { user: admin, display } = await namedAdmin(operator)
    await signInToConsole(page, admin)
    const role = await operator.role([], 'qa-aud')
    const username = uniqueName('qa-audu')
    const created = await pageFetch(page, 'POST', '/api/v1/users', { username, email: `${username}@e2e.test`, password: STRONG_PASSWORD, status: 'active' })
    expect(created.status).toBe(201)
    const id = (created.body as { data: { user_id: string } }).data.user_id
    expect((await pageFetch(page, 'PUT', `/api/v1/users/${id}`, { username, email: `${username}-2@e2e.test`, status: 'active' })).status).toBe(200)
    expect((await pageFetch(page, 'PATCH', `/api/v1/users/${id}/status`, { status: 'inactive' })).status).toBe(200)
    expect((await pageFetch(page, 'POST', `/api/v1/users/${id}/roles`, { role_ids: [role.id] })).status).toBe(200)
    expect((await pageFetch(page, 'DELETE', `/api/v1/users/${id}/roles/${role.id}`)).status).toBe(200)
    expect((await pageFetch(page, 'DELETE', `/api/v1/users/${id}`)).status).toBe(200)

    const rows = await entriesFor(operator, 'user', id, 6)
    for (const action of ['user.create', 'user.update', 'user.set_status', 'user.assign_roles', 'user.remove_role', 'user.delete']) {
      const row = one(rows, action)
      expect(row.actor_user_name, `${action} actor`).toBe(display)
      expect(row.outcome).toBe('success')
      expect(row.ip_address, `${action} address`).toMatch(/^\d+\.\d+\.\d+\.\d+$/)
      expect(Date.now() - Date.parse(row.created_at)).toBeLessThan(10 * 60_000)
    }
    expect(changesOf(one(rows, 'user.create')).after).toMatchObject({ Username: username })
    expect(changesOf(one(rows, 'user.set_status')).after).toEqual({ status: 'inactive' })
    expect(changesOf(one(rows, 'user.assign_roles')).after).toEqual({ role_ids: [role.id] })
    expect(changesOf(one(rows, 'user.remove_role')).after).toEqual({ role_id: role.id })
    expect(changesOf(one(rows, 'user.delete')).before).toEqual({ id })
  })

  test('C-AUD-14 role, event route and event type writes, including one made through the form, carry the acting admin', async ({ page, operator }) => {
    const { user: admin, display } = await namedAdmin(operator)
    await signInToConsole(page, admin)
    const name = uniqueName('qa-audr')
    const role = (await pageFetch(page, 'POST', '/api/v1/roles', { name, description: 'audit', status: 'active' })).body as { data: { role_id: string } }
    const roleId = role.data.role_id
    await pageFetch(page, 'PUT', `/api/v1/roles/${roleId}`, { name, description: 'changed', status: 'active' })
    await pageFetch(page, 'PUT', `/api/v1/roles/${roleId}/status`, { status: 'inactive' })
    await pageFetch(page, 'DELETE', `/api/v1/roles/${roleId}`)
    const roleRows = await entriesFor(operator, 'role', roleId, 4)
    for (const action of ['role.create', 'role.update', 'role.set_status', 'role.delete']) expect(one(roleRows, action).actor_user_name).toBe(display)

    // The route is created through the form, as an admin would.
    const type = await freeType(operator, 44)
    const form = new RouteForm(page)
    await form.openCreate()
    await form.chooseType(type.key)
    await form.create.click()
    await expect(toast(page, 'Route created')).toBeVisible()
    const route = (await routeFor(operator, type.key))!
    await pageFetch(page, 'PUT', `${ROUTES_API}/${route.uuid}`, { enabled: false })
    await pageFetch(page, 'DELETE', `${ROUTES_API}/${route.uuid}`)
    const routeRows = await entriesFor(operator, 'event_route', route.uuid, 3)
    for (const action of ['event_route.create', 'event_route.update', 'event_route.delete']) {
      const row = one(routeRows, action)
      expect(row.actor_user_name).toBe(display)
      expect(row.outcome).toBe('success')
    }
    expect(changesOf(one(routeRows, 'event_route.create')).after).toMatchObject({ channel: 'rabbitmq', enabled: true })
    expect(changesOf(one(routeRows, 'event_route.delete')).before).toMatchObject({ channel: 'rabbitmq', enabled: false })
  })

  test('C-AUD-15 an update row holds the value before and after the change', async ({ page, operator }) => {
    knownBug('PLT-043', 'audit rows of updates and status changes carry only the new value (no before), and their payload shapes differ per action')
    const { user: admin } = await namedAdmin(operator)
    await signInToConsole(page, admin)
    const name = uniqueName('qa-audb')
    const role = (await pageFetch(page, 'POST', '/api/v1/roles', { name, description: 'before', status: 'active' })).body as { data: { role_id: string } }
    await pageFetch(page, 'PUT', `/api/v1/roles/${role.data.role_id}`, { name, description: 'after', status: 'active' })
    await pageFetch(page, 'PUT', `/api/v1/roles/${role.data.role_id}/status`, { status: 'inactive' })
    const rows = await entriesFor(operator, 'role', role.data.role_id, 3)
    expect(changesOf(one(rows, 'role.update'))).toMatchObject({ before: { description: 'before' }, after: { description: 'after' } })
    expect(changesOf(one(rows, 'role.set_status'))).toMatchObject({ before: { status: 'active' }, after: { status: 'inactive' } })
  })

  test('C-AUD-16 a refused write is recorded as a failure with the admin who sent it', async ({ page, operator }) => {
    const { user: admin, display } = await namedAdmin(operator)
    await signInToConsole(page, admin)
    const username = uniqueName('qa-audf')
    const refused = await pageFetch(page, 'POST', '/api/v1/users', { username }) // no email, no password
    expect(refused.status).toBe(400)
    await expect
      .poll(async () => (await auditList(operator, { outcome: 'failure', action: 'http.post' })).rows.some((r) => r.actor_user_name === display && r.resource_id === '/api/v1/users'), { timeout: 15_000 })
      .toBe(true)
    const row = (await auditList(operator, { outcome: 'failure', action: 'http.post' })).rows.find((r) => r.actor_user_name === display && r.resource_id === '/api/v1/users')!
    expect(row.outcome).toBe('failure')
    expect(changesOf(row)).toMatchObject({ status: 400 })
  })

  test('C-AUD-17 two admins acting at once are told apart: each row names its own actor', async ({ browser, operator }) => {
    const [a, b] = [await namedAdmin(operator), await namedAdmin(operator)]
    const [ctxA, ctxB] = [await browser.newContext({ ignoreHTTPSErrors: true }), await browser.newContext({ ignoreHTTPSErrors: true })]
    try {
      const [pageA, pageB] = [await ctxA.newPage(), await ctxB.newPage()]
      await Promise.all([signInToConsole(pageA, a.user), signInToConsole(pageB, b.user)])
      const [nameA, nameB] = [uniqueName('qa-auda'), uniqueName('qa-audb')]
      const [ra, rb] = await Promise.all([
        pageFetch(pageA, 'POST', '/api/v1/roles', { name: nameA, description: 'a', status: 'active' }),
        pageFetch(pageB, 'POST', '/api/v1/roles', { name: nameB, description: 'b', status: 'active' }),
      ])
      expect([ra.status, rb.status], JSON.stringify([ra.body, rb.body])).toEqual([201, 201])
      const [idA, idB] = [(ra.body as { data: { role_id: string } }).data.role_id, (rb.body as { data: { role_id: string } }).data.role_id]
      expect(one(await entriesFor(operator, 'role', idA), 'role.create').actor_user_name).toBe(a.display)
      expect(one(await entriesFor(operator, 'role', idB), 'role.create').actor_user_name).toBe(b.display)
    } finally {
      await Promise.all([ctxA.close(), ctxB.close()])
    }
  })
})
