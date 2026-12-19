import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { DOC, getPolicy, HEADER_KBD, openDetails, openListingFor, policyName, seedPolicy, seedService } from './policies'

// Console › Policies › permission denied for a lesser role and cross-tenant
// isolation (docs/qa/README.md, console/policies C-POL-100…129).

test.describe.configure({ timeout: 90_000 })

const API = '/api/v1/policies'
const body = (name: string) => ({ name, version: 'v1', status: 'active', description: 'x', document: DOC })

test.describe('permission denied for a lesser role', () => {
  test('C-POL-100 a policy:read-only admin sees the list and details but not New Policy; create and edit are refused', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['policy:read', 'service:read', 'api:read'], 'qa-pol-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const target = await seedPolicy(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Policy' })).toHaveCount(0)
    await openDetails(page, target)
    await page.goto('/policies/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/policies/${target.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'policies access denied')
  })

  test('C-POL-101 a policy:read-only admin is not offered Edit, status change or Delete in the row menu and the details header', async ({ page, operator, readyUser }) => {
    knownBug('UIX-233', 'the policy row menu and details header offer write actions the caller\'s role cannot perform')
    const reader = await operator.role(['policy:read', 'service:read', 'api:read'], 'qa-pol-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const target = await seedPolicy(operator)
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, target.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, target)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
  })

  test('C-POL-102 the same admin\'s browser sends create, update, status and delete: every write is 403 and nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['policy:read'], 'qa-pol-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const target = await seedPolicy(operator)
    await signInToConsole(page, lesser)
    const name = policyName('qa-forbidden')
    const attempts = [
      await pageFetch(page, 'POST', API, body(name)),
      await pageFetch(page, 'PUT', `${API}/${target.id}`, { ...body(target.name), description: 'tamper' }),
      await pageFetch(page, 'PUT', `${API}/${target.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'DELETE', `${API}/${target.id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403])
    const after = await getPolicy(operator, target.id)
    expect(after).toMatchObject({ status: 'active', description: expect.not.stringMatching(/^tamper$/) })
    expect((await operator.api<{ rows: unknown[] }>('GET', `${API}?page=1&limit=5&name=${name}`)).rows).toHaveLength(0)
  })

  test('C-POL-103 an admin with no policy permission is refused every read route; the console route says so', async ({ page, operator, lesserUser }) => {
    const target = await seedPolicy(operator)
    await signInToConsole(page, lesserUser)
    const reads = [
      await pageFetch(page, 'GET', API),
      await pageFetch(page, 'GET', `${API}/${target.id}`),
      await pageFetch(page, 'GET', `${API}/${target.id}/services`),
      await pageFetch(page, 'GET', `${API}/${target.id}/roles`),
      await pageFetch(page, 'GET', `${API}/${target.id}/history`),
      await pageFetch(page, 'GET', `${API}/${target.id}/history/1`),
    ]
    expect(reads.map((r) => r.status)).toEqual([403, 403, 403, 403, 403, 403])
    await page.goto('/policies')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-POL-104 an admin who may write but has no step-up is refused update, status and delete (policy changes need a fresh MFA)', async ({ page, operator, readyUser }) => {
    const writer = await operator.role(['policy:read', 'policy:create', 'policy:update', 'policy:delete'], 'qa-pol-writer')
    const lesser = await readyUser({ roleIds: [writer.id] }) // signed in with a password only: acr=1
    const target = await seedPolicy(operator)
    await signInToConsole(page, lesser)
    const created = await pageFetch(page, 'POST', API, body(policyName('qa-nosu')))
    expect(created.status).toBe(201)
    const writes = [
      await pageFetch(page, 'PUT', `${API}/${target.id}`, { ...body(target.name), description: 'tamper' }),
      await pageFetch(page, 'PUT', `${API}/${target.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'DELETE', `${API}/${target.id}`),
    ]
    expect(writes.map((w) => w.status)).toEqual([403, 403, 403])
    expect((await getPolicy(operator, target.id)).status).toBe('active')
  })

  test('C-POL-105 an admin cannot widen an applied policy beyond what they hold: the update is refused and the document is unchanged', async ({ page, operator, readyUser }) => {
    const writer = await operator.role(['policy:read', 'policy:update'], 'qa-pol-guard')
    const lesser = await readyUser({ roleIds: [writer.id], totp: true })
    const [policy, service] = [await seedPolicy(operator), await seedService(operator)]
    await operator.api('POST', `/api/v1/services/${service.id}/policies/${policy.id}`, {})
    await signInToConsole(page, lesser)
    const widened = { effect: 'allow', action: ['user:delete', 'tenant:delete'], resource: ['auth:*'] }
    const res = await pageFetch(page, 'PUT', `${API}/${policy.id}`, { ...body(policy.name), document: { version: 'v1', statement: [widened] } })
    expect(res.status).toBe(403)
    expect(JSON.stringify(res.body)).toMatch(/you cannot grant .* because you do not hold it/)
    expect((await getPolicy(operator, policy.id)).document).toEqual(DOC)
  })

  test('C-POL-106 axe scan: the access-denied page', async ({ page, lesserUser }) => {
    await signInToConsole(page, lesserUser)
    await page.goto('/policies/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectAccessible(page, 'access denied', HEADER_KBD)
  })
})

test.describe('cross-tenant isolation', () => {
  const foreignPolicy = (operator: Parameters<typeof getPolicy>[0], tenantId: string) =>
    operator.api<{ policy_id: string; name: string }>('POST', `/api/v1/admin/tenants/${tenantId}/policies`, body(policyName('qa-foreign')))

  test('C-POL-110 another tenant\'s policy is not found in this console: details, edit, listing search', async ({ page, admin, operator, otherTenant }) => {
    const policy = await foreignPolicy(operator, otherTenant.tenant.id)
    await signInToConsole(page, admin)
    await page.goto(`/policies/${policy.policy_id}`)
    await expect(page.getByText('Policy not found').first()).toBeVisible()
    await page.goto(`/policies/${policy.policy_id}/edit`)
    await expect(page.getByText('Policy not found').first()).toBeVisible()
    await page.goto(`/policies?search=${policy.name.split('-').pop()}`)
    await expect(page.getByText('No results found')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'foreign policy not found')
  })

  test('C-POL-111 the tenant API answers 404 for another tenant\'s policy: reads, writes and the sub-routes', async ({ page, admin, operator, otherTenant }) => {
    const policy = await foreignPolicy(operator, otherTenant.tenant.id)
    await signInToConsole(page, admin)
    const id = policy.policy_id
    const attempts = [
      await pageFetch(page, 'GET', `${API}/${id}`),
      await pageFetch(page, 'GET', `${API}/${id}/services`),
      await pageFetch(page, 'GET', `${API}/${id}/roles`),
      await pageFetch(page, 'GET', `${API}/${id}/history`),
      await pageFetch(page, 'GET', `${API}/${id}/history/1`),
      await pageFetch(page, 'PUT', `${API}/${id}`, { ...body(policy.name), description: 'tamper' }),
      await pageFetch(page, 'PUT', `${API}/${id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'DELETE', `${API}/${id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404, 404, 404, 404, 404])
    const still = await operator.api<{ status: string; description: string }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/policies/${id}`)
    expect(still).toMatchObject({ status: 'active', description: 'x' })
  })

  test('C-POL-112 another tenant\'s policy cannot be applied to this tenant\'s service', async ({ operator, otherTenant }) => {
    const [policy, service] = [await foreignPolicy(operator, otherTenant.tenant.id), await seedService(operator)]
    const res = await operator.raw('POST', `/api/v1/services/${service.id}/policies/${policy.policy_id}`, {})
    expect([400, 404]).toContain(res.status())
    const applied = await operator.api<{ rows: { policy_id: string }[] }>('GET', `/api/v1/policies/${(await seedPolicy(operator)).id}/services?page=1&limit=1`)
    expect(applied.rows).toHaveLength(0)
  })

  test('C-POL-113 creating a policy with the name another tenant uses succeeds: uniqueness is per tenant', async ({ operator, otherTenant }) => {
    const foreign = await foreignPolicy(operator, otherTenant.tenant.id)
    const res = await operator.raw('POST', API, body(foreign.name))
    expect(res.status()).toBe(201)
  })

  test('C-POL-114 a policy created here is absent from another tenant\'s listing', async ({ operator, otherTenant }) => {
    const mine = await seedPolicy(operator)
    const theirs = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/policies?page=1&limit=100`)
    expect(theirs.rows.map((p) => p.name)).not.toContain(mine.name)
  })
})
