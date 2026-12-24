import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { fmt, leaveLandingPage, LOCKOUTS, MFA_STATUS, openDashboard, RECENT, SERVER_ERROR, SUMMARY, summaryOf, tile } from './dashboard'

// Console › Dashboard (docs/qa/README.md, console/dashboard C-DSH-01…). The page
// is read-only: it has no form and sends no write, so the form and write cases
// of the taxonomy are marked N/A in the checklist and its error cases are the
// read failures.

test.describe.configure({ timeout: 90_000 })

test.describe('dashboard', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-DSH-01 the four tiles print what GET /dashboard/summary answered, and every section is there', async ({ page }) => {
    const summary = await openDashboard(page)
    await expect(page.getByText(`${fmt(summary.users.active)} active / ${fmt(summary.users.pending)} pending`)).toBeVisible()
    await expect(tile(page, 'Users')).toContainText(fmt(summary.users.total))
    await expect(page.getByText(`${fmt(summary.clients.active)} active clients`)).toBeVisible()
    await expect(tile(page, 'Applications')).toContainText(fmt(summary.clients.total))
    await expect(tile(page, 'Sign-ins (24h)')).toContainText(fmt(summary.recent_logins_24h))
    await expect(tile(page, 'Failed sign-ins (24h)')).toContainText(fmt(summary.failed_logins_24h))
    for (const section of ['IAM Shortcuts', 'Application Access', 'Security Posture', 'Recent Activity']) {
      await expect(page.getByText(section, { exact: true })).toBeVisible()
    }
    await expectNoRawTranslationKeys(page, '/dashboard')
  })

  test('C-DSH-02 the summary counts the seeded users and clients (the stack has at least the QA operators and the console clients)', async ({ page, operator }) => {
    const summary = await openDashboard(page)
    const users = await operator.api<{ total: number }>('GET', '/api/v1/users?page=1&limit=1')
    const clients = await operator.api<{ total: number }>('GET', '/api/v1/clients?page=1&limit=1')
    // Parallel tests create users and clients, so the totals can only have grown since the page loaded.
    expect(users.total).toBeGreaterThanOrEqual(summary.users.total)
    expect(clients.total).toBeGreaterThanOrEqual(summary.clients.total)
    expect(summary.users.active + summary.users.inactive + summary.users.suspended + summary.users.pending).toBeLessThanOrEqual(summary.users.total)
    expect(summary.users.total).toBeGreaterThan(0)
  })

  test('C-DSH-03 big numbers are grouped, and the lockout count reads right for 0, 1 and many (plural catalog copy)', async ({ page }) => {
    await page.route(SUMMARY, (route) => route.fulfill({ status: 200, json: summaryOf() }))
    for (const [count, copy] of [[0, '0 account lockouts to date'], [1, '1 account lockout to date'], [2, '2 account lockouts to date'], [12345, '12345 account lockouts to date']] as const) {
      await page.route(LOCKOUTS, (route) => route.fulfill({ status: 200, json: { success: true, data: { count }, message: 'ok' } }))
      await page.goto('/dashboard')
      await expect(tile(page, 'Users')).toContainText('1,234,567')
      await expect(page.getByText('1,200,000 active / 100 pending')).toBeVisible()
      await expect(page.getByText(copy.replace(/(\d{2})(\d{3})/, '$1,$2'))).toBeVisible()
      await expectNoRawTranslationKeys(page, `dashboard, ${count} lockouts`)
    }
  })

  test('C-DSH-04 Recent Activity lists the latest five events as the API returned them; View all opens /monitoring?tab=logs', async ({ page }) => {
    const events = page.waitForResponse((r) => RECENT.test(new URL(r.url()).pathname + new URL(r.url()).search))
    await page.goto('/dashboard')
    const body = (await (await events).json()) as { data: { rows: { event_type: string }[] } }
    const rows = body.data.rows
    expect(rows.length).toBeGreaterThan(0)
    expect(rows.length).toBeLessThanOrEqual(5)
    const humanize = (v: string) => {
      const t = v.replace(/[._]/g, ' ').trim()
      return t.charAt(0).toUpperCase() + t.slice(1)
    }
    await expect(page.getByText(humanize(rows[0].event_type), { exact: true }).first()).toBeVisible()
    await page.getByRole('button', { name: 'View all' }).click()
    await expect(page).toHaveURL(/\/monitoring\?tab=logs$/)
  })

  test('C-DSH-05 an admin with two-factor enrolled sees the quiet confirmation, not the prompt', async ({ page }) => {
    await openDashboard(page)
    await expect(page.getByText('Two-factor authentication is enabled')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Set up MFA' })).toHaveCount(0)
  })

  test('C-DSH-06 every shortcut goes where it says; Back returns to the dashboard', async ({ page }) => {
    const shortcuts: [string, RegExp][] = [
      ['Users & Roles', /\/users(\?|$)/],
      ['Security Policies', /\/security(\?|$)/],
      ['Services & APIs', /\/services(\?|$)/],
      ['Identity Providers', /\/providers\/identity(\?|$)/],
      ['Create OAuth Client', /\/clients(\?|$)/],
      ['Multi-Factor Auth', /\/security\?tab=mfa(&|$)/],
      ['Password Policy', /\/security\?tab=password(&|$)/],
      ['Sessions', /\/security\?tab=sessions(&|$)/],
      ['Threat Protection', /\/security\?tab=threat(&|$)/],
      ['IP Restrictions', /\/security\?tab=ip-restrictions(&|$)/],
    ]
    for (const [name, url] of shortcuts) {
      await openDashboard(page)
      await page.getByRole('button', { name: new RegExp(`^${name}`) }).click()
      await expect(page, name).toHaveURL(url)
      await page.goBack()
      await expect(page).toHaveURL(/\/dashboard$/)
    }
  })

  test('C-DSH-07 View Documentation does something: it opens the documentation', async ({ page, context }) => {
    knownBug('UIX-255', 'the dashboard\'s View Documentation button has no handler and does nothing')
    await openDashboard(page)
    const url = page.url()
    const opened = context.waitForEvent('page', { timeout: 2000 }).then(() => true, () => false)
    await page.getByRole('button', { name: 'View Documentation' }).click()
    const navigated = await Promise.race([opened, page.waitForURL((u) => u.toString() !== url, { timeout: 2000 }).then(() => true, () => false)])
    expect(navigated).toBe(true)
  })

  test('C-DSH-08 the page reloads without a prompt and keeps its state; the cards load again', async ({ page }) => {
    await openDashboard(page)
    let prompted = false
    page.on('dialog', (d) => {
      prompted = true
      void d.dismiss()
    })
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
    await expect(page.getByText('Recent Activity', { exact: true })).toBeVisible()
    expect(prompted).toBe(false)
  })
})

test.describe('read failures (the page has no writes: its server-error cases are its reads)', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-DSH-20 GET /dashboard/summary answers 500 (stubbed): the four tiles read Unavailable, nothing spins forever, the rest of the page works', async ({ page }) => {
    await page.route(SUMMARY, (route) => route.fulfill(SERVER_ERROR))
    await page.goto('/dashboard')
    await expect(page.getByText('Unavailable')).toHaveCount(4)
    await expect(page.getByRole('button', { name: 'Users & Roles' })).toBeVisible()
    await expect(page.getByText('Recent Activity', { exact: true })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'dashboard, summary failed')
    await expectAccessible(page, 'dashboard, summary failed')
  })

  test('C-DSH-21 the lockout count failing leaves the tile and its plain detail; the events feed failing says so', async ({ page }) => {
    await page.route(LOCKOUTS, (route) => route.fulfill(SERVER_ERROR))
    await page.route((url) => RECENT.test(url.pathname + url.search), (route) => route.fulfill(SERVER_ERROR))
    await page.goto('/dashboard')
    await expect(page.getByText('Watch for brute-force activity')).toBeVisible()
    await expect(page.getByText('Failed to load recent activity')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'dashboard, count and feed failed')
  })

  test('C-DSH-22 the MFA status failing hides the banner instead of guessing; the page still loads', async ({ page }) => {
    await page.route(MFA_STATUS, (route) => route.fulfill(SERVER_ERROR))
    await page.goto('/dashboard')
    await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
    await expect(tile(page, 'Users')).not.toContainText('Unavailable')
    await expect(page.getByText(/Two-factor authentication|Secure your account/)).toHaveCount(0)
  })

  test('C-DSH-23 an empty feed shows its empty state', async ({ page }) => {
    await page.route((url) => RECENT.test(url.pathname + url.search), (route) =>
      route.fulfill({ status: 200, json: { success: true, data: { rows: [], total: 0, page: 1, limit: 5, total_pages: 0 }, message: 'ok' } }),
    )
    await page.goto('/dashboard')
    await expect(page.getByText('No activity yet')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'dashboard, empty feed')
  })
})

test.describe('an admin without two-factor', () => {
  test('C-DSH-30 the prompt is shown; Set up MFA opens the identity app\'s account area in a new tab and leaves the console where it is', async ({ page, context, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-nomfa', roleIds: [await operator.superAdminRole()] })
    await signInToConsole(page, user)
    await openDashboard(page)
    await expect(page.getByText('Secure your account with two-factor authentication')).toBeVisible()
    await expectAccessible(page, 'dashboard, MFA prompt')
    await expectNoRawTranslationKeys(page, 'dashboard, MFA prompt')
    const opened = context.waitForEvent('page')
    await page.getByRole('button', { name: 'Set up MFA' }).click()
    const tab = await opened
    await expect(tab).toHaveURL(/^https:\/\/identity\.e2e\.localhost:4001\/account\/mfa/)
    await expect(page).toHaveURL(/\/dashboard$/)
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-DSH-40 without tenant:read the summary is refused (403 from the browser) and the tiles say Unavailable', async ({ page, lesserUser }) => {
    await signInToConsole(page, lesserUser)
    const refused = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/v1/dashboard/summary')
    await page.goto('/dashboard')
    expect((await refused).status()).toBe(403)
    expect((await pageFetch(page, 'GET', '/api/v1/dashboard/summary')).status).toBe(403)
    await expect(page.getByText('Unavailable')).toHaveCount(4)
    await expectNoRawTranslationKeys(page, 'dashboard, no tenant:read')
  })

  test('C-DSH-41 without auth_event:read the lockout count is never requested and no lockout detail is shown', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['tenant:read'], 'qa-dsh-tenant')
    await signInToConsole(page, await readyUser({ roleIds: [role.id] }))
    const asked: string[] = []
    page.on('request', (r) => {
      if (new URL(r.url()).pathname === '/api/v1/auth-events/count') asked.push(r.url())
    })
    await openDashboard(page)
    await expect(page.getByText('Watch for brute-force activity')).toBeVisible()
    await expect(page.getByText(/account lockouts? to date/)).toHaveCount(0)
    expect(asked).toEqual([])
  })

  test('C-DSH-42 a role without the dashboard\'s read permissions is not shown error states for cards it was never meant to see', async ({ page, lesserUser }) => {
    knownBug('UIX-258', 'the dashboard shows Unavailable tiles and "Failed to load recent activity" to a role without tenant:read and auth_event:read instead of hiding those cards')
    await signInToConsole(page, lesserUser)
    await openDashboard(page)
    await expect(page.getByText('Unavailable')).toHaveCount(0)
    await expect(page.getByText('Failed to load recent activity')).toHaveCount(0)
  })

  test('C-DSH-43 the events feed is refused (403) to a role without auth_event:read', async ({ page, lesserUser }) => {
    await signInToConsole(page, lesserUser)
    expect((await pageFetch(page, 'GET', '/api/v1/auth-events?page=1&limit=5')).status).toBe(403)
    expect((await pageFetch(page, 'GET', '/api/v1/auth-events/count?event_type=authn_login_lock')).status).toBe(403)
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-DSH-50 the summary has no tenant selector: another tenant\'s dashboard is not addressable (404), and the page never asks for one', async ({ page, admin, operator, otherTenant }) => {
    expect((await operator.raw('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/dashboard/summary`)).status()).toBe(404)
    await signInToConsole(page, admin)
    // The sign-in landing load is a dashboard load too; end it before listening so only this load is counted.
    await leaveLandingPage(page)
    const asked: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/dashboard/')) asked.push(new URL(r.url()).pathname + new URL(r.url()).search)
    })
    await openDashboard(page)
    // The invariant is which endpoint is asked, not how often: the one summary, with no tenant in its path or query.
    expect([...new Set(asked)]).toEqual(['/api/v1/dashboard/summary'])
  })
})

test.describe('keyboard and accessibility', () => {
  test('C-DSH-60 keyboard only: Tab reaches the shortcuts in order and Enter follows one', async ({ page, admin }) => {
    await signInToConsole(page, admin)
    await openDashboard(page)
    const first = page.getByRole('button', { name: /^Users & Roles/ })
    await first.focus()
    await expect(first).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: /^Security Policies/ })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: /^Services & APIs/ })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: /^Identity Providers/ })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/providers\/identity(\?|$)/)
  })

  test('C-DSH-61 axe scan and raw-key check: the loaded dashboard', async ({ page, admin }) => {
    await signInToConsole(page, admin)
    await openDashboard(page)
    await expect(page.getByText('Two-factor authentication is enabled')).toBeVisible()
    await expectAccessible(page, '/dashboard')
    await expectNoRawTranslationKeys(page, '/dashboard')
  })
})
