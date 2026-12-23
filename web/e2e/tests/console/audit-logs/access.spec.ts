import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { AUDIT_API, AUDIT_URL, auditList, entriesFor, HEADER_KBD, NO_ACCESS, openAudit, SERVER_ERROR } from './audit'

// Console › Audit logs › server errors, permission denied for a lesser role,
// isolation and leaving the page (docs/qa/README.md, console/audit-logs
// C-AUD-20…26).

test.describe.configure({ timeout: 120_000 })

const UNKNOWN = '01a2a10e-496a-7198-9112-000000000000'

test.describe('server errors', () => {
  test('C-AUD-20 the list and an entry answered with 500: an error is shown, not a blank page and not "no entries"', async ({ page, admin, operator }) => {
    const role = await operator.role([], 'qa-aud500')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await signInToConsole(page, admin)
    await page.route(`**${AUDIT_API}?*`, (route) => route.fulfill(SERVER_ERROR))
    await page.goto(AUDIT_URL)
    await expect(page.getByRole('tab', { name: 'Audit Log' })).toBeVisible()
    await expect(page.getByText('No audit entries yet')).toHaveCount(0)
    await expect(page.getByText(/Internal server error|went wrong|Failed|try again/i).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'audit list error')
    await page.route(`**${AUDIT_API}/${entry.uuid}`, (route) => route.fulfill(SERVER_ERROR))
    await page.goto(`/audit-log/${entry.uuid}`)
    await expect(page.getByText("Couldn't load this page")).toBeVisible()
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'role.create' })).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'audit details error')
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-AUD-21 an audit:read admin reads the list and every entry, and nothing in the log offers a change', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['audit:read'], 'qa-audreader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const role = await operator.role([], 'qa-audvis')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await signInToConsole(page, lesser)
    await page.goto(`${AUDIT_URL}&resource_type=role&sortBy=created_at&sortOrder=desc`)
    await expect(page.getByRole('row').filter({ hasText: 'role.create' }).first()).toBeVisible()
    await page.goto(`/audit-log/${entry.uuid}`)
    await expect(page.getByRole('heading', { name: 'role.create' })).toBeVisible()
    expect((await pageFetch(page, 'GET', `${AUDIT_API}?page=1&limit=1`)).status).toBe(200)
    for (const method of ['PUT', 'PATCH', 'DELETE', 'POST'] as const) expect([403, 404, 405]).toContain((await pageFetch(page, method, `${AUDIT_API}/${entry.uuid}`, {})).status)
    expect((await operator.api<{ uuid: string }>('GET', `${AUDIT_API}/${entry.uuid}`)).uuid).toBe(entry.uuid)
  })

  test('C-AUD-22 an auth_event:read-only admin is not offered the Audit Log tab, and the audit routes and API refuse them', async ({ page, operator, readyUser }) => {
    knownBug('UIX-258', 'Monitoring offers both tabs to anyone who may read either, and opens the Sign-in Logs tab by default even for an admin who may read only the audit log')
    const reader = await operator.role(['auth_event:read'], 'qa-evtreader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const role = await operator.role([], 'qa-audhide')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await signInToConsole(page, lesser)
    await page.goto('/monitoring')
    await expect(page.getByRole('tab', { name: 'Sign-in Logs' })).toBeVisible()
    await expect(page.getByRole('tab', { name: 'Audit Log' })).toHaveCount(0)
    await page.goto(`/audit-log/${entry.uuid}`)
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    expect([(await pageFetch(page, 'GET', AUDIT_API)).status, (await pageFetch(page, 'GET', `${AUDIT_API}/${entry.uuid}`)).status]).toEqual([403, 403])
  })

  test('C-AUD-23 an audit:read-only admin opening Monitoring lands on a tab they can use', async ({ page, operator, readyUser }) => {
    knownBug('UIX-258', 'Monitoring offers both tabs to anyone who may read either, and opens the Sign-in Logs tab by default even for an admin who may read only the audit log')
    const reader = await operator.role(['audit:read'], 'qa-audonly')
    const lesser = await readyUser({ roleIds: [reader.id] })
    await signInToConsole(page, lesser)
    await page.goto('/monitoring')
    await expect(page.getByRole('tab', { name: 'Audit Log' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tab', { name: 'Sign-in Logs' })).toHaveCount(0)
    expect((await pageFetch(page, 'GET', '/api/v1/auth-events?page=1&limit=1')).status).toBe(403)
  })

  test('C-AUD-24 an admin with no audit permission gets "You don\'t have access" on Monitoring and the entry route, and 403 from the API', async ({ page, lesserUser, operator }) => {
    const role = await operator.role([], 'qa-audnone')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await signInToConsole(page, lesserUser)
    for (const path of ['/monitoring', '/monitoring?tab=audit', `/audit-log/${entry.uuid}`]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    }
    expect([(await pageFetch(page, 'GET', AUDIT_API)).status, (await pageFetch(page, 'GET', `${AUDIT_API}/${entry.uuid}`)).status]).toEqual([403, 403])
    await expectNoRawTranslationKeys(page, 'audit access denied')
    await expectAccessible(page, 'audit access denied', HEADER_KBD)
  })
})

test.describe('isolation', () => {
  test('C-AUD-25 an entry id that is not this tenant\'s answers 404; a write on another tenant is attributed to the root admin who made it', async ({ page, admin, operator, otherTenant }) => {
    // The second tenant cannot be given an administrator through the public API
    // (see events/access.spec.ts C-EVT-26), so an audit row of its own cannot be
    // seeded. What can be shown: an id this tenant does not own is a 404 and
    // never data, and the root's cross-tenant write is in the root's own log with
    // its actor (MTN-013).
    await signInToConsole(page, admin)
    expect((await pageFetch(page, 'GET', `${AUDIT_API}/${UNKNOWN}`)).status).toBe(404)
    await page.goto(`/audit-log/${UNKNOWN}`)
    await expect(page.getByText('Audit entry not found')).toBeVisible()
    const rows = await entriesFor(operator, 'user', otherTenant.user.id)
    expect(rows.map((r) => r.action)).toContain('user.create')
    expect(rows.find((r) => r.action === 'user.create')?.actor_user_name).toMatch(/^qa-operator-\d+ E2E$/)
    // Nothing of this tenant's list is addressed to the other tenant.
    const mine = (await auditList(operator, { resource_type: 'tenant', limit: 100 })).rows
    expect(mine.every((r) => r.resource_type === 'tenant')).toBe(true)
  })
})

test.describe('leaving the page', () => {
  test('C-AUD-26 Back from an entry returns to the same filtered, paged list; a reload of the entry stays on it', async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    for (let i = 0; i < 2; i++) await operator.role([], uniqueName('qa-audj').slice(0, 11))
    await openAudit(page, 'resource_type=role&outcome=success&sortBy=created_at&sortOrder=desc&page=1&limit=10')
    const listUrl = page.url()
    await page.getByRole('row').filter({ hasText: 'role.create' }).first().click()
    await expect(page).toHaveURL(/\/audit-log\//)
    await page.reload()
    await expect(page.getByRole('heading', { name: 'role.create' })).toBeVisible()
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: 'role.create' }).first()).toBeVisible()
    await page.goto('/monitoring?tab=audit')
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Audit Log' })).toHaveAttribute('aria-selected', 'true')
  })
})
