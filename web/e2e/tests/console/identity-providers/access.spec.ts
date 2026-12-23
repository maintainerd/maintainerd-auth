import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { slug } from '../../../lib/qa/authSeed'
import { foreignResources } from '../../../lib/qa/tenantAdmin'
import { getIdp, HEADER_KBD, openDetails, openListingFor, seedClient, seedIdp } from './idp'

// Console › Identity providers: permission denied for a lesser role and
// cross-tenant isolation (docs/qa/README.md, console/identity-providers C-IDP-110…).

test.describe.configure({ timeout: 150_000 })

test.describe('permission denied for a lesser role', () => {
  async function reader(operator: import('../../../lib/qa/operator').Operator, readyUser: import('../../../lib/qa/fixtures').QaFixtures['readyUser']) {
    const role = await operator.role(['idp:read', 'client:read'], 'qa-idp-reader')
    return readyUser({ roleIds: [role.id] })
  }

  test('C-IDP-110 an idp:read-only admin sees the list but not New Provider; the create and edit routes are refused', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser)
    const target = await seedIdp(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Provider' })).toHaveCount(0)
    await page.goto('/providers/identity/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/providers/identity/${target.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-IDP-111 an idp:read-only admin is not offered Edit, status, Delete, Connect a client or Disconnect', async ({ page, operator, readyUser }) => {
    knownBug('UIX-256', 'the identity provider menus, header and Connected Clients tab offer Edit, status, Delete, Connect and Disconnect to a role that only holds idp:read (same class as UIX-233)')
    const lesser = await reader(operator, readyUser)
    const target = await seedIdp(operator)
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, target.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, target)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await page.getByRole('tab', { name: 'Connected Clients' }).click()
    await expect(page.getByRole('button', { name: 'Connect a client' })).toHaveCount(0)
  })

  test('C-IDP-112 writes from an idp:read-only session are refused by the server (403), nothing changes', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser)
    const [target, client] = [await seedIdp(operator), await seedClient(operator)]
    await signInToConsole(page, lesser)
    const name = slug('qa-forbid', 40)
    const body = { name, display_name: 'Forbidden', provider: 'auth0', provider_type: 'enterprise', status: 'inactive', config: {} }
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/identity_providers', body),
      await pageFetch(page, 'POST', '/api/v1/identity_providers/test', { provider: 'auth0', discovery_url: 'https://x.auth0.com', client_id: 'c' }),
      await pageFetch(page, 'PUT', `/api/v1/identity_providers/${target.id}`, { ...body, name: target.name, display_name: 'hijacked' }),
      await pageFetch(page, 'PUT', `/api/v1/identity_providers/${target.id}/status`, { status: 'inactive' }),
      await pageFetch(page, 'POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: target.id }),
      await pageFetch(page, 'DELETE', `/api/v1/clients/${client.id}/identity_providers/11111111-2222-4333-8444-555555555555`),
      await pageFetch(page, 'DELETE', `/api/v1/identity_providers/${target.id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403, 403, 403])
    expect(await getIdp(operator, target.id)).toMatchObject({ display_name: target.displayName, status: 'active' })
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-IDP-113 a user with no provider permissions cannot read providers either; the route says so', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-no-idp')
    const lesser = await readyUser({ roleIds: [none.id] })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', '/api/v1/identity_providers?page=1&limit=1')).status).toBe(403)
    await page.goto('/providers/identity')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'no access')
  })

  test('C-IDP-114 an idp:create admin cannot use Test Connection as a probe without the permission: the route needs idp:create', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['idp:read', 'idp:update'], 'qa-idp-noprobe')
    const lesser = await readyUser({ roleIds: [role.id] })
    await signInToConsole(page, lesser)
    const res = await pageFetch(page, 'POST', '/api/v1/identity_providers/test', { provider: 'auth0', discovery_url: 'https://x.auth0.com', client_id: 'c' })
    expect(res.status).toBe(403)
  })

  test('C-IDP-115 axe scan of the read-only listing', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser)
    const target = await seedIdp(operator)
    await signInToConsole(page, lesser)
    await expect(await openListingFor(page, target.name)).toContainText(target.displayName)
    await expectAccessible(page, '/providers/identity read-only', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/providers/identity read-only')
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-IDP-120 another tenant\'s provider is not found in this console: details, edit; every request answers 404 and nothing changes', async ({ page, admin, operator, otherTenant }) => {
    const foreign = await foreignResources(operator, otherTenant.tenant)
    try {
      await signInToConsole(page, admin)
      const id = foreign.identityProviderId
      await page.goto(`/providers/identity/${id}`)
      await expect(page.getByRole('heading', { name: 'Identity Provider not found' })).toBeVisible()
      await page.goto(`/providers/identity/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'Identity provider not found' })).toBeVisible()
      const client = await seedClient(operator)
      const mine = await seedIdp(operator)
      const attempts = [
        await pageFetch(page, 'GET', `/api/v1/identity_providers/${id}`),
        await pageFetch(page, 'PUT', `/api/v1/identity_providers/${id}`, { name: 'hijacked', display_name: 'hijacked', provider: 'auth0', provider_type: 'enterprise', status: 'inactive', config: {} }),
        await pageFetch(page, 'PUT', `/api/v1/identity_providers/${id}/status`, { status: 'inactive' }),
        await pageFetch(page, 'DELETE', `/api/v1/identity_providers/${id}`),
        await pageFetch(page, 'POST', `/api/v1/clients/${client.id}/identity_providers`, { identity_provider_id: id }),
      ]
      expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404, 404])
      const theirs = await foreign.admin.get<{ rows: { identity_provider_id: string; status: string }[] }>('/api/v1/identity_providers?page=1&limit=10')
      expect(theirs.rows.find((r) => r.identity_provider_id === id)?.status).toBe('active')
      const own = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=100')
      expect(own.rows.map((r) => r.identity_provider_id)).not.toContain(id)
      expect(own.rows.map((r) => r.identity_provider_id)).toContain(mine.id)
    } finally {
      await foreign.admin.dispose()
    }
  })

  test('C-IDP-121 another tenant\'s client cannot be connected to this tenant\'s provider; names and issuers are unique per tenant', async ({ operator, otherTenant }) => {
    const mine = await seedIdp(operator)
    const foreignClients = await operator.api<{ rows: { client_id: string }[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/clients?page=1&limit=5`)
    const res = await operator.raw('POST', `/api/v1/clients/${foreignClients.rows[0].client_id}/identity_providers`, { identity_provider_id: mine.id })
    expect([400, 404], `answered ${res.status()}`).toContain(res.status())
    // The other tenant has its own built-in provider named "maintainerd": this tenant has one too.
    const own = await operator.api<{ rows: { name: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=10&name=maintainerd')
    expect(own.rows.filter((r) => r.name === 'maintainerd')).toHaveLength(1)
  })
})
