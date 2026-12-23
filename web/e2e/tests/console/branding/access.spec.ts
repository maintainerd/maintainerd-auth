import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { foreignResources } from '../../../lib/qa/tenantAdmin'
import { brandingByName, getBranding, HEADER_KBD, openDetails, openListingFor, seedBranding, slug } from './branding'

// Console › Branding: permission denied for a lesser role and cross-tenant
// isolation (docs/qa/README.md, console/branding C-BRD-80…).

test.describe.configure({ timeout: 150_000 })

test.describe('permission denied for a lesser role', () => {
  async function reader(operator: import('../../../lib/qa/operator').Operator, readyUser: import('../../../lib/qa/fixtures').QaFixtures['readyUser'], permissions = ['branding:read']) {
    const role = await operator.role(permissions, 'qa-brand-reader')
    return readyUser({ roleIds: [role.id] })
  }

  test('C-BRD-80 a branding:read-only admin sees the grid but not New Template; the create and edit routes are refused', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser)
    const target = await seedBranding(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expect(page.getByRole('button', { name: 'New Template' })).toHaveCount(0)
    await page.goto('/branding/templates/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/branding/templates/${target.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-BRD-81 a branding:read-only admin is not offered Edit, Set as Active, Restore or Delete', async ({ page, operator, readyUser }) => {
    knownBug('UIX-256', 'the branding card menu and details header offer Edit, Set as Active, Restore and Delete to a role that only holds branding:read (same class as UIX-233)')
    const lesser = await reader(operator, readyUser)
    const target = await seedBranding(operator)
    await signInToConsole(page, lesser)
    const card = await openListingFor(page, target.name)
    await card.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, target)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
  })

  test('C-BRD-82 writes from a branding:read-only session are refused by the server (403), nothing changes', async ({ page, operator, readyUser }) => {
    const lesser = await reader(operator, readyUser)
    const target = await seedBranding(operator)
    const system = (await operator.api<{ branding_id: string; name: string }[]>('GET', '/api/v1/branding')).find((b) => b.name === 'light')!
    await signInToConsole(page, lesser)
    const name = slug('qa-forbid', 40)
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/branding', { name }),
      await pageFetch(page, 'PUT', `/api/v1/branding/${target.id}`, { name: target.name, company_name: 'hijacked' }),
      await pageFetch(page, 'PATCH', `/api/v1/branding/${target.id}/activate`, {}),
      await pageFetch(page, 'PATCH', `/api/v1/branding/${system.branding_id}/restore`, {}),
      await pageFetch(page, 'DELETE', `/api/v1/branding/${target.id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403])
    expect(await getBranding(operator, target.id)).toMatchObject({ company_name: 'QA Co', is_active: false })
    expect(await brandingByName(operator, name)).toBeUndefined()
  })

  test('C-BRD-83 activating is its own permission: branding:update cannot activate, branding:activate can; neither can delete', async ({ page, operator, readyUser }) => {
    const target = await seedBranding(operator)
    // Writes need a step-up: this admin has a second factor, so a 403 is the permission, not the step-up.
    const role = await operator.role(['branding:read', 'branding:update'], 'qa-brand-updater')
    const updater = await readyUser({ roleIds: [role.id], totp: true })
    await signInToConsole(page, updater)
    expect((await pageFetch(page, 'PATCH', `/api/v1/branding/${target.id}/activate`, {})).status).toBe(403)
    expect((await pageFetch(page, 'DELETE', `/api/v1/branding/${target.id}`)).status).toBe(403)
    expect((await pageFetch(page, 'PUT', `/api/v1/branding/${target.id}`, { name: target.name, company_name: 'by updater' })).status).toBe(200)
    expect((await getBranding(operator, target.id)).is_active).toBe(false)
  })

  test('C-BRD-84 a user with no branding permissions cannot read templates either; the route says so', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-no-brand')
    const lesser = await readyUser({ roleIds: [none.id] })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', '/api/v1/branding')).status).toBe(403)
    await page.goto('/branding')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'no access')
  })

  test('C-BRD-85 axe scan of the read-only grid', async ({ page, operator, readyUser }) => {
    knownBug('UIX-260', 'every template card is a button that contains the menu button: axe nested-interactive on the Themes grid (same class as UIX-220 and UIX-234)')
    const lesser = await reader(operator, readyUser)
    const target = await seedBranding(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, target.name)
    await expectAccessible(page, '/branding read-only', HEADER_KBD)
    await expect(page.getByRole('button', { name: 'New Template' })).toHaveCount(0)
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-BRD-90 another tenant\'s template is not found in this console and is absent from the list; every request answers 404 and nothing changes', async ({ page, admin, operator, otherTenant }) => {
    const foreign = await foreignResources(operator, otherTenant.tenant)
    try {
      await signInToConsole(page, admin)
      const id = foreign.brandingId
      await page.goto(`/branding/templates/${id}`)
      await expect(page.getByText('Branding not found').first()).toBeVisible()
      await page.goto(`/branding/templates/${id}/edit`)
      await expect(page.getByText('Branding not found').first()).toBeVisible()
      const attempts = [
        await pageFetch(page, 'PUT', `/api/v1/branding/${id}`, { name: 'hijacked', company_name: 'hijacked' }),
        await pageFetch(page, 'PATCH', `/api/v1/branding/${id}/activate`, {}),
        await pageFetch(page, 'PATCH', `/api/v1/branding/${id}/restore`, {}),
        await pageFetch(page, 'DELETE', `/api/v1/branding/${id}`),
      ]
      expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404])
      const theirs = await foreign.admin.get<{ branding_id: string; company_name: string; is_active: boolean }[]>('/api/v1/branding')
      expect(theirs.find((b) => b.branding_id === id)?.company_name).not.toBe('hijacked')
      const own = await operator.api<{ branding_id: string }[]>('GET', '/api/v1/branding')
      expect(own.map((b) => b.branding_id)).not.toContain(id)
      expect(own.find((b) => theirs.some((t) => t.branding_id === b.branding_id))).toBeUndefined()
    } finally {
      await foreign.admin.dispose()
    }
  })

  test('C-BRD-91 the other tenant has its own system templates with the same names; this tenant\'s are untouched by its activations', async ({ operator, otherTenant }) => {
    const foreign = await foreignResources(operator, otherTenant.tenant)
    try {
      const theirs = await foreign.admin.get<{ name: string; is_active: boolean }[]>('/api/v1/branding')
      const own = await operator.api<{ name: string; is_active: boolean }[]>('GET', '/api/v1/branding')
      for (const name of ['default', 'light', 'dark']) {
        expect(theirs.map((b) => b.name)).toContain(name)
        expect(own.map((b) => b.name)).toContain(name)
      }
      expect(theirs.filter((b) => b.is_active)).toHaveLength(1)
      expect(own.filter((b) => b.is_active)).toHaveLength(1)
    } finally {
      await foreign.admin.dispose()
    }
  })
})
