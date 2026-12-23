import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { eventList, EVENTS_API, HEADER_KBD, loginFrom, LOGS_URL, NO_ACCESS, openLogs, SERVER_ERROR, seedSignIns, uniqueIp } from './monitoring'

// Console › Monitoring › server errors, permission denied for a lesser role,
// isolation and leaving the page (docs/qa/README.md, console/monitoring
// C-MON-20…26).

test.describe.configure({ timeout: 120_000 })

test.describe('server errors', () => {
  test('C-MON-20 the list and an event answered with 500: an error is shown, not a blank page and not "no events"', async ({ page, admin, operator, seedUser }) => {
    const { success } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    await page.route(`**${EVENTS_API}?*`, (route) => route.fulfill(SERVER_ERROR))
    await page.goto(LOGS_URL)
    await expect(page.getByRole('tab', { name: 'Sign-in Logs' })).toBeVisible()
    await expect(page.getByText('No auth events yet')).toHaveCount(0)
    await expect(page.getByText(/Internal server error|went wrong|Failed|try again/i).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'sign-in log error')
    await page.route(`**${EVENTS_API}/${success.auth_event_id}`, (route) => route.fulfill(SERVER_ERROR))
    await page.goto(`/logs/${success.auth_event_id}`)
    await expect(page.getByText("Couldn't load this page")).toBeVisible()
    await expect(page.getByRole('heading', { name: success.event_type })).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'event details error')
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-MON-21 an auth_event:read admin reads the list, an event, the export and the count; nothing offers a change', async ({ page, operator, readyUser, seedUser }) => {
    const reader = await operator.role(['auth_event:read'], 'qa-evtread')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const { ip, success } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, lesser)
    await openLogs(page, 'limit=50')
    await expect.poll(async () => (await page.getByRole('row').filter({ has: page.getByRole('cell') }).count())).toBeGreaterThan(0)
    await page.goto(`/logs/${success.auth_event_id}`)
    await expect(page.getByRole('heading', { name: success.event_type })).toBeVisible()
    expect((await pageFetch(page, 'GET', `${EVENTS_API}?page=1&limit=1&ip_address=${ip}`)).status).toBe(200)
    expect((await pageFetch(page, 'GET', `${EVENTS_API}/count?event_type=authn_login_fail`)).status).toBe(200)
    expect((await pageFetch(page, 'GET', `${EVENTS_API}/export?format=csv&ip_address=${ip}`)).status).toBe(200)
    for (const method of ['PUT', 'PATCH', 'DELETE', 'POST'] as const) expect([403, 404, 405]).toContain((await pageFetch(page, method, `${EVENTS_API}/${success.auth_event_id}`, {})).status)
  })

  test('C-MON-22 an audit:read-only admin is refused every auth event route, and the refused export leaves no export event', async ({ page, operator, readyUser, seedUser }) => {
    const reader = await operator.role(['audit:read'], 'qa-audread2')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const { ip, success } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, lesser)
    const before = (await eventList(operator, { event_type: 'system_audit_export', limit: 1 })).total ?? 0
    const attempts = [
      await pageFetch(page, 'GET', `${EVENTS_API}?page=1&limit=1`),
      await pageFetch(page, 'GET', `${EVENTS_API}/${success.auth_event_id}`),
      await pageFetch(page, 'GET', `${EVENTS_API}/count?event_type=authn_login_fail`),
      await pageFetch(page, 'GET', `${EVENTS_API}/export?format=csv&ip_address=${ip}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403])
    await page.goto(`/logs/${success.auth_event_id}`)
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    const after = (await eventList(operator, { event_type: 'system_audit_export', limit: 1 })).total ?? 0
    expect(after - before, 'export events written by the refused request').toBe(0)
  })

  test('C-MON-23 an admin with no monitoring permission gets "You don\'t have access" and 403 from the API', async ({ page, lesserUser, operator, seedUser }) => {
    const { ip, success } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, lesserUser)
    for (const path of ['/monitoring', LOGS_URL, `/logs/${success.auth_event_id}`]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    }
    const calls = [`${EVENTS_API}?page=1&limit=1`, `${EVENTS_API}/${success.auth_event_id}`, `${EVENTS_API}/count?event_type=x`, `${EVENTS_API}/export?format=json&ip_address=${ip}`]
    for (const url of calls) expect((await pageFetch(page, 'GET', url)).status, url).toBe(403)
    await expectNoRawTranslationKeys(page, 'monitoring access denied')
    await expectAccessible(page, 'monitoring access denied', HEADER_KBD)
  })
})

test.describe('isolation', () => {
  test('C-MON-24 sign-ins in another tenant are not in this tenant\'s log, its list, its export or its count; the same sign-in here is', async ({ operator, otherTenant, seedUser }) => {
    // Another tenant's administrator cannot be had through the public API (see
    // events/access.spec.ts C-EVT-26), so its events cannot be read from its own
    // side; what is checked is that what its users do never reaches this tenant.
    const ip = uniqueIp()
    expect([401, 403]).toContain(await loginFrom(operator, ip, otherTenant.user.username, 'Wrong-Passw0rd!-nope', otherTenant.tenant))
    const local = await seedUser()
    expect(await loginFrom(operator, ip, local.username, 'Wrong-Passw0rd!-nope')).toBe(401)
    await expect.poll(async () => (await eventList(operator, { ip_address: ip })).total, { timeout: 15_000 }).toBe(1) // this tenant's own
    const rows = (await eventList(operator, { ip_address: ip })).rows
    expect(rows[0].description ?? '').not.toContain(otherTenant.user.username)
    const csv = await (await operator.raw('GET', `${EVENTS_API}/export?format=csv&ip_address=${ip}`)).text()
    expect(csv).not.toContain(otherTenant.user.username)
    expect(csv).not.toContain(otherTenant.tenant.name)
    expect((await eventList(operator, { ip_address: ip, event_type: 'authn_login_fail' })).total).toBe(1)
  })
})

test.describe('leaving the page', () => {
  test('C-MON-25 Back from an event returns to the same filtered, paged list; a reload of the event or of the tab stays put', async ({ page, admin, operator, seedUser }) => {
    const { failure } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    await openLogs(page, 'result=failure&severity=WARN&sortBy=created_at&sortOrder=desc&page=1&limit=50')
    const listUrl = page.url()
    const row = page.getByRole('row').filter({ hasText: failure.event_type }).first()
    await expect(row).toBeVisible()
    await row.click()
    await expect(page).toHaveURL(/\/logs\//)
    await page.reload()
    await expect(page.getByRole('main').last()).toContainText('Event Details')
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: failure.event_type }).first()).toBeVisible()
    await page.getByRole('tab', { name: 'Audit Log' }).click()
    await expect(page).toHaveURL(/tab=audit/)
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Audit Log' })).toHaveAttribute('aria-selected', 'true')
  })
})
