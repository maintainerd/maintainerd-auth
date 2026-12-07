import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, uniqueName, uniquePhone } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { PASSWORD } from '../../../lib/stack'
import { HEADER_KBD, openDetails, openListingFor } from './users'

// Console › Users: listing, permission denied for a lesser role, cross-tenant
// isolation, and the page-level axe and raw-key scans
// (docs/qa/README.md, console/users C-USR-60…79).

test.describe('users listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-60 search by username, email and phone finds the user; a miss shows the empty state', async ({ page, seedUser }) => {
    const phone = uniquePhone()
    const user = await seedUser({ phone: phone.e164 })
    for (const term of [user.username, user.email, phone.national]) {
      await page.goto('/users')
      await page.getByRole('textbox', { name: /Search users/ }).fill(term)
      await expect(page.getByRole('row').filter({ hasText: user.username }), `search ${term}`).toHaveCount(1)
    }
    await page.getByRole('textbox', { name: /Search users/ }).fill(uniqueName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: user.username })).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'users listing, no results')
  })

  test('C-USR-61 the status filter narrows the list and survives a reload', async ({ page, seedUser }) => {
    const [active, suspended] = [await seedUser({ label: 'qa-flt' }), await seedUser({ label: 'qa-flt', status: 'suspended' })]
    await page.goto(`/users?search=${active.username}`)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'suspended', exact: true }).click()
    await page.keyboard.press('Escape')
    await page.getByRole('textbox', { name: /Search users/ }).fill('qa-flt')
    await expect(page.getByRole('row').filter({ hasText: suspended.username })).toHaveCount(1)
    await expect(page.getByRole('row').filter({ hasText: active.username })).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: suspended.username })).toHaveCount(1)
    await expect(page.getByRole('row').filter({ hasText: active.username })).toHaveCount(0)
  })

  test('C-USR-62 a row opens the details page; back returns to the same filtered list', async ({ page, seedUser }) => {
    const user = await seedUser()
    const row = await openListingFor(page, user.username)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/users/${user.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: user.username })).toHaveCount(1)
  })

  test('C-USR-63 status is shown as a translated label, not the raw enum', async ({ page, seedUser }) => {
    knownBug('UIX-218', 'status badges and the status filter print the API enum ("suspended") instead of catalog copy')
    const user = await seedUser({ status: 'suspended' })
    const row = await openListingFor(page, user.username)
    await expect(row).toContainText('Suspended')
    await openDetails(page, user)
    await expect(page.getByRole('main')).toContainText('Suspended')
  })

  test('C-USR-64 axe scan and raw-key check: listing, details tabs, row menu', async ({ page, seedUser }) => {
    const user = await seedUser({ metadata: { department: 'qa' } })
    await openListingFor(page, user.username)
    await expectAccessible(page, '/users', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/users')
    await page.getByRole('row').filter({ hasText: user.username }).getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await page.keyboard.press('Escape')
    await openDetails(page, user)
    for (const tab of ['Profiles', 'Roles', 'Identities', 'MFA', 'Sessions', 'Activity', 'Consents', 'Trusted Devices', 'Metadata']) {
      await page.getByRole('tab', { name: tab }).click()
      const panel = page.getByRole('tabpanel', { name: tab })
      await expect(panel).toBeVisible()
      await expect(panel.getByText(/Loading/)).toHaveCount(0)
      // The Roles tab's nested buttons are C-USR-58 (UIX-220).
      await expectAccessible(page, `details › ${tab}`, tab === 'Roles' ? { ...HEADER_KBD, disableRules: ['nested-interactive'], reason: 'UIX-220' } : HEADER_KBD)
      await expectNoRawTranslationKeys(page, `details › ${tab}`)
    }
  })

  test('C-USR-65 keyboard only: Tab reaches search, New User and a row menu; Enter on New User opens the form', async ({ page, seedUser }) => {
    const user = await seedUser()
    await openListingFor(page, user.username)
    const search = page.getByRole('textbox', { name: /Search users/ })
    await search.focus()
    const newUser = page.getByRole('button', { name: 'New User' })
    for (let i = 0; i < 6 && !(await newUser.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(newUser).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/users\/create$/)
  })

  test('C-USR-75 the top bar\'s ⌘K hint meets colour contrast', async ({ page }) => {
    knownBug('UIX-215', 'the ⌘K hint in the top bar fails WCAG 1.4.3 contrast on every console page')
    await page.goto('/users')
    await expect(page.getByRole('heading', { name: 'User Management' })).toBeVisible()
    await expectAccessible(page, 'top bar', { include: 'header' })
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-USR-70 a user:read-only admin sees the list but no write controls, and /users/create is refused', async ({ page, lesserUser, seedUser }) => {
    const user = await seedUser()
    await signInToConsole(page, lesserUser)
    await openListingFor(page, user.username)
    await expect(page.getByRole('button', { name: 'New User' })).toHaveCount(0)
    await page.goto('/users/create')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.goto(`/users/${user.id}/edit`)
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  })

  test('C-USR-71 a user:read-only admin is not offered Edit, status or Delete actions', async ({ page, lesserUser, seedUser }) => {
    knownBug('UIX-217', 'the user row and details menus offer write actions the caller\'s role cannot perform')
    const user = await seedUser()
    await signInToConsole(page, lesserUser)
    const row = await openListingFor(page, user.username)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
  })

  test('C-USR-72 writes from a user:read-only session are refused by the server (403), nothing changes', async ({ page, lesserUser, operator, seedUser }) => {
    const user = await seedUser()
    await signInToConsole(page, lesserUser)
    const name = uniqueName('qa-forbidden')
    const attempts = [
      await pageFetch(page, 'POST', '/api/v1/users', { username: name, email: `${name}@e2e.test`, password: PASSWORD, status: 'active' }),
      await pageFetch(page, 'PUT', `/api/v1/users/${user.id}`, { username: user.username, email: user.email, status: 'suspended' }),
      await pageFetch(page, 'PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' }),
      await pageFetch(page, 'DELETE', `/api/v1/users/${user.id}`),
      await pageFetch(page, 'POST', `/api/v1/users/${user.id}/roles`, { role_ids: [await operator.superAdminRole()] }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403])
    expect(await operator.findUsers(name)).toHaveLength(0)
    expect((await operator.getUser(user.id)).status).toBe('active')
    expect((await operator.userRoles(user.id)).map((r) => r.name)).not.toContain('super-admin')
  })

  test('C-USR-73 a lesser admin cannot grant themselves super-admin', async ({ page, lesserUser, operator }) => {
    await signInToConsole(page, lesserUser)
    const res = await pageFetch(page, 'POST', `/api/v1/users/${lesserUser.id}/roles`, { role_ids: [await operator.superAdminRole()] })
    expect(res.status).toBe(403)
    expect((await operator.userRoles(lesserUser.id)).map((r) => r.name)).not.toContain('super-admin')
  })
})

test.describe('cross-tenant isolation', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-76 another tenant\'s user is not found in this console: details, edit, search', async ({ page, otherTenant }) => {
    const { user } = otherTenant
    await page.goto(`/users/${user.id}`)
    await expect(page.getByRole('heading', { name: 'User not found' })).toBeVisible()
    await page.goto(`/users/${user.id}/edit`)
    await expect(page.getByRole('heading', { name: 'User not found' })).toBeVisible()
    await page.goto('/users')
    await page.getByRole('textbox', { name: /Search users/ }).fill(user.username)
    await expect(page.getByText(/0 results|No users/)).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: user.username })).toHaveCount(0)
  })

  test('C-USR-77 the tenant API answers 404 for another tenant\'s user, for reads and writes alike', async ({ page, otherTenant, operator }) => {
    const { user } = otherTenant
    const attempts = [
      await pageFetch(page, 'GET', `/api/v1/users/${user.id}`),
      await pageFetch(page, 'PUT', `/api/v1/users/${user.id}`, { username: user.username, email: user.email, status: 'suspended' }),
      await pageFetch(page, 'PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' }),
      await pageFetch(page, 'POST', `/api/v1/users/${user.id}/roles`, { role_ids: [await operator.superAdminRole()] }),
      await pageFetch(page, 'DELETE', `/api/v1/users/${user.id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404, 404])
    const still = await operator.api<{ status: string }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/users/${user.id}`)
    expect(still.status).toBe('active')
  })

  test('C-USR-78 creating a user with another tenant\'s username succeeds: uniqueness is per tenant', async ({ page, otherTenant, operator }) => {
    const res = await pageFetch(page, 'POST', '/api/v1/users', {
      username: otherTenant.user.username,
      email: `${uniqueName('qa-iso')}@e2e.test`,
      password: 'Qa-Strong-Passw0rd!-z7',
      status: 'active',
    })
    expect(res.status).toBe(201)
    expect((await operator.findUsers(otherTenant.user.username)).map((u) => u.username)).toEqual([otherTenant.user.username])
  })
})
