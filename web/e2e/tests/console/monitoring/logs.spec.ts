import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { type AuthEvent, EVENTS_API, eventList, eventPanel, HEADER_KBD, loadedRows, LOGS_URL, openLogs, openWholeEvent, rowTexts, seedSignIns } from './monitoring'

// Console › Monitoring › the sign-in (auth event) log: list, details, filters,
// date ranges, paging, search, export and count (docs/qa/README.md,
// console/monitoring C-MON-01…13). The area has no form, so B, C, D, E and F do
// not apply. Events are found by the address of a sign-in the case made itself.

test.describe.configure({ timeout: 120_000 })

test.describe('sign-in log', () => {
  test('C-MON-01 the list shows event, category, severity, result, address and time; a row opens beside the list, and from there on its own page', async ({ page, admin, operator, seedUser }) => {
    const { ip, failure } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    await openLogs(page, 'limit=50')
    for (const header of ['Event', 'Severity', 'Result', 'IP Address', 'Timestamp']) await expect(page.getByRole('columnheader', { name: header })).toBeVisible()
    const row = page.getByRole('row').filter({ hasText: ip }).filter({ hasText: failure.event_type })
    await expect(row.first()).toContainText('AUTHN')
    await expect(row.first()).toContainText('WARN')
    await expect(row.first()).toContainText('failure')
    await row.first().click()
    await openWholeEvent(page)
    await expect(page).toHaveURL(new RegExp(`/logs/${failure.auth_event_id}$`))
    // Scope to the detail region: the list stays beside it and shows the same
    // event type on every other sign-in-failure row in the tenant (C-MON-02
    // scopes the same way).
    await expect(page.getByRole('main').last().getByText(failure.event_type, { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Back to Monitoring' }).first().click()
    await expect(page).toHaveURL(/\/monitoring\?tab=logs/)
    await expect(page.getByRole('tab', { name: 'Sign-in Logs' })).toHaveAttribute('aria-selected', 'true')
  })

  test('C-MON-02 the details page shows what the API holds: ids, category, severity, result, address, agent, description and time', async ({ page, admin, operator, seedUser }) => {
    const { ip, success, failure } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    for (const event of [success, failure] as AuthEvent[]) {
      const detail = await operator.api<AuthEvent>('GET', `${EVENTS_API}/${event.auth_event_id}`)
      await page.goto(`/logs/${event.auth_event_id}`)
      await expect(page.getByText(event.event_type, { exact: true })).toBeVisible()
      const main = page.getByRole('main').last()
      await expect(main).toContainText(event.auth_event_id)
      await expect(main).toContainText(event.category)
      await expect(main).toContainText(event.severity)
      await expect(main).toContainText(ip)
      await expect(main).toContainText(detail.description!)
      await expect(main).toContainText(detail.user_agent ?? '')
      await expect(main).toContainText('Event Details')
      await expectNoRawTranslationKeys(page, `event ${event.event_type}`)
    }
  })

  test('C-MON-03 the Category, Severity and Result filters narrow the list and the API; invalid values are refused; they survive a reload', async ({ page, admin, operator, seedUser }) => {
    const { ip, failure } = await seedSignIns(operator, seedUser)
    const warn = await eventList(operator, { ip_address: ip, severity: 'WARN' })
    expect(warn.rows.map((r) => r.auth_event_id)).toEqual([failure.auth_event_id])
    expect((await eventList(operator, { ip_address: ip, result: 'success' })).rows.every((r) => r.result === 'success')).toBe(true)
    expect((await eventList(operator, { ip_address: ip, category: 'SYSTEM' })).total).toBe(0)
    expect((await eventList(operator, { ip_address: ip, category: 'AUTHN', severity: 'INFO', result: 'success' })).total).toBe(1)
    for (const [param, value, message] of [['category', 'NOPE', 'Category must be one of'], ['severity', 'LOUD', 'Severity must be one of'], ['result', 'maybe', 'Result must be one of']] as const) {
      const res = await operator.raw('GET', `${EVENTS_API}?${param}=${value}`)
      expect(res.status(), param).toBe(400)
      expect(await res.text()).toContain(message)
    }

    await signInToConsole(page, admin)
    await openLogs(page, 'limit=50')
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'CRITICAL', exact: true }).check()
    await expect(page).toHaveURL(/severity=CRITICAL/)
    await page.keyboard.press('Escape')
    await page.reload()
    await expect(page).toHaveURL(/severity=CRITICAL/)
    await expect(page.getByRole('textbox', { name: /Search events/ })).toBeVisible()
    for (const text of (await loadedRows(page)).filter((t) => !t.startsWith('No results'))) expect(text).toContain('CRITICAL')
    await page.goto(`${LOGS_URL}&result=failure&severity=WARN&limit=50`)
    await expect.poll(async () => (await loadedRows(page)).filter((t) => !t.startsWith('No results')).length).toBeGreaterThan(0)
    for (const text of await loadedRows(page)) {
      expect(text.toLowerCase()).toContain('failure')
      expect(text).toContain('WARN')
    }
  })

  test('C-MON-04 date ranges: date_from and date_to bound the list inclusively, a window that holds nothing is empty, an inverted one is refused', async ({ operator, seedUser }) => {
    const { ip, success, failure } = await seedSignIns(operator, seedUser)
    const at = (e: AuthEvent) => e.created_at
    const hour = 3_600_000
    const iso = (ms: number) => new Date(ms).toISOString()
    const around = (e: AuthEvent) => ({ from: iso(Date.parse(at(e)) - 60_000), to: iso(Date.parse(at(e)) + 60_000) })
    const w = around(success)
    expect((await eventList(operator, { ip_address: ip, date_from: w.from, date_to: w.to })).total).toBe(2)
    expect((await eventList(operator, { ip_address: ip, date_from: iso(Date.now() + hour) })).total).toBe(0)
    expect((await eventList(operator, { ip_address: ip, date_to: iso(Date.now() - hour) })).total).toBe(0)
    expect((await eventList(operator, { ip_address: ip, date_from: iso(Date.now() - hour), date_to: iso(Date.now() + hour) })).total).toBe(2)
    // An inverted range is refused, not answered with an empty list (PLT-044).
    const inverted = await operator.raw('GET', `${EVENTS_API}?ip_address=${ip}&date_from=${encodeURIComponent(iso(Date.now() + hour))}&date_to=${encodeURIComponent(iso(Date.now() - hour))}`)
    expect(inverted.status()).toBe(400)
    // The bounds themselves are inside the range (>= and <=).
    expect((await eventList(operator, { ip_address: ip, date_from: at(failure), date_to: at(failure) })).rows.map((r) => r.auth_event_id)).toEqual([failure.auth_event_id])
    // A range is honoured by the export as well.
    const csv = await operator.raw('GET', `${EVENTS_API}/export?format=csv&ip_address=${ip}&date_from=${encodeURIComponent(iso(Date.now() + hour))}`)
    expect((await csv.text()).trim().split('\n')).toHaveLength(1) // the header only
  })

  test('C-MON-05 an unparseable date is refused, not silently ignored', async ({ operator, seedUser }) => {
    const { ip } = await seedSignIns(operator, seedUser)
    for (const param of ['date_from', 'date_to']) {
      const res = await operator.raw('GET', `${EVENTS_API}?ip_address=${ip}&${param}=yesterday`)
      expect(res.status(), `${param}=yesterday`).toBe(400)
    }
  })

  test('C-MON-06 paging: limit and page, a page past the end, the clamp at 100, the total on request and off; the total is exact below the cap', async ({ operator, seedUser }) => {
    const { ip } = await seedSignIns(operator, seedUser)
    const one = await eventList(operator, { ip_address: ip, limit: 1, page: 1 })
    expect(one).toMatchObject({ total: 2, total_pages: 2, limit: 1, page: 1 })
    expect(one).not.toHaveProperty('total_is_estimate')
    const two = await eventList(operator, { ip_address: ip, limit: 1, page: 2 })
    expect(two.rows).toHaveLength(1)
    expect(two.rows[0].auth_event_id).not.toBe(one.rows[0].auth_event_id)
    expect(new Date(two.rows[0].created_at).getTime()).toBeLessThanOrEqual(new Date(one.rows[0].created_at).getTime()) // newest first
    expect((await eventList(operator, { ip_address: ip, limit: 1, page: 9 })).rows).toEqual([])
    const big = await operator.api<EventPageLoose>('GET', `${EVENTS_API}?page=1&limit=500`)
    expect(big.rows.length).toBeLessThanOrEqual(100)
    expect(big.limit).toBeLessThanOrEqual(100)
    const noTotal = await operator.api<EventPageLoose>('GET', `${EVENTS_API}?page=1&limit=3&ip_address=${ip}&include_total=false`)
    expect(noTotal.rows).toHaveLength(2)
    expect(noTotal.total === undefined || noTotal.total === -1).toBe(true)
  })

  test('C-MON-07 the pager shows the API total and moves between pages with the page in the URL', async ({ page, admin, operator, seedUser }) => {
    await seedSignIns(operator, seedUser)
    const before = (await eventList(operator, { limit: 1 })).total!
    await signInToConsole(page, admin)
    await openLogs(page, 'limit=10')
    const after = (await eventList(operator, { limit: 1 })).total!
    const shown = await page.getByText(/1-10 of [\d,]+\+? results/).innerText()
    const n = Number(/of ([\d,]+)/.exec(shown)![1].replace(/,/g, ''))
    expect(n).toBeGreaterThanOrEqual(before)
    expect(n).toBeLessThanOrEqual(after)
    const first = await rowTexts(page)
    await page.getByRole('button', { name: 'Go to next page' }).click()
    await expect(page).toHaveURL(/page=2/)
    await expect(page.getByText(/11-20 of /)).toBeVisible()
    expect(await rowTexts(page)).not.toEqual(first)
    await page.reload()
    await expect(page).toHaveURL(/page=2/)
    await expect(page.getByText(/11-20 of /)).toBeVisible()
    await page.getByRole('button', { name: 'Go to previous page' }).click()
    await expect(page).toHaveURL(/page=1/)
  })

  test('C-MON-08 the search box finds events by type prefix or by address', async ({ page, admin, operator, seedUser }) => {
    const { ip } = await seedSignIns(operator, seedUser)
    // The API matches each on its own (prefix, case-insensitive).
    expect((await eventList(operator, { event_type: 'AUTHN_LOGIN', ip_address: ip })).total).toBe(2)
    expect((await eventList(operator, { ip_address: ip.slice(0, ip.lastIndexOf('.')) })).total).toBeGreaterThanOrEqual(2)
    await signInToConsole(page, admin)
    await openLogs(page, 'limit=50')
    const answered = page.waitForResponse((r) => r.url().includes(EVENTS_API) && r.url().includes('search='))
    await page.getByRole('textbox', { name: /Search events/ }).fill(ip)
    await answered
    await expect(page.getByRole('row').filter({ hasText: ip }).first()).toBeVisible()
  })

  test('C-MON-09 the list is newest first, as the server orders it, and no column header offers a sort', async ({ page, admin }) => {
    await signInToConsole(page, admin)
    // limit=20 tells this list from the dashboard's own request, whose body is lost when the page moves on.
    const answered = page.waitForResponse((r) => r.url().includes(`${EVENTS_API}?`) && r.url().includes('limit=20') && r.url().includes('sort_order=desc'))
    await openLogs(page, 'limit=20')
    const rows = ((await (await answered).json()) as { data: { rows: AuthEvent[] } }).data.rows
    expect(rows.length).toBeGreaterThan(1)
    const times = rows.map((r) => Date.parse(r.created_at))
    expect(times, 'descending order').toEqual([...times].sort((a, b) => b - a))
    // The arrow and the buttons would promise an order the server ignores (DAT-011).
    for (const name of ['Event', 'Severity', 'Result', 'IP Address', 'Timestamp']) {
      await expect(page.getByRole('columnheader', { name })).toBeVisible()
      await expect(page.getByRole('button', { name })).toHaveCount(0)
    }
  })
})

type EventPageLoose = { rows: AuthEvent[]; limit: number; total?: number }

test.describe('sign-in log details states', () => {
  test('C-MON-10 an unknown or malformed event id says "Event not found"; an event of this tenant opens by its id after a reload', async ({ page, admin, operator, seedUser }) => {
    const { success } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    for (const id of ['01a2a10e-496a-7198-9112-000000000000', 'not-a-uuid']) {
      await page.goto(`/logs/${id}`)
      await expect(page.getByText('Event not found')).toBeVisible()
      await expectNoRawTranslationKeys(page, 'event not found')
    }
    await page.goto(`/logs/${success.auth_event_id}`)
    await page.reload()
    await expect(page.getByText(success.event_type, { exact: true })).toBeVisible()
    expect((await operator.raw('GET', `${EVENTS_API}/not-a-uuid`)).status()).toBe(400)
    expect((await operator.raw('GET', `${EVENTS_API}/01a2a10e-496a-7198-9112-000000000000`)).status()).toBe(404)
  })

  test('C-MON-11 the list is read-only: no route changes or removes an event', async ({ operator, seedUser }) => {
    const { success } = await seedSignIns(operator, seedUser)
    for (const method of ['POST', 'PUT', 'PATCH', 'DELETE'] as const) {
      expect([404, 405], method).toContain((await operator.raw(method, `${EVENTS_API}/${success.auth_event_id}`, {})).status())
    }
    expect((await operator.api<AuthEvent>('GET', `${EVENTS_API}/${success.auth_event_id}`)).auth_event_id).toBe(success.auth_event_id)
  })
})

test.describe('export and count', () => {
  test('C-MON-12 the API exports the filtered events as CSV and JSON, and the export itself is an event', async ({ operator, seedUser }) => {
    const { ip, failure } = await seedSignIns(operator, seedUser)
    const csv = await operator.raw('GET', `${EVENTS_API}/export?format=csv&ip_address=${ip}`)
    expect(csv.status()).toBe(200)
    expect(csv.headers()['content-type']).toContain('text/csv')
    expect(csv.headers()['content-disposition']).toMatch(/attachment; filename=".+\.csv"/)
    const lines = (await csv.text()).trim().split('\n')
    expect(lines[0]).toBe('auth_event_id,ip_address,user_agent,category,event_type,severity,result,description,error_reason,trace_id,metadata,created_at,actor_login,actor_user_id,target_login,target_user_id')
    expect(lines).toHaveLength(3)
    expect(lines.join('\n')).toContain(failure.auth_event_id)
    const json = await operator.raw('GET', `${EVENTS_API}/export?format=json&ip_address=${ip}&result=failure`)
    expect(json.status()).toBe(200)
    expect(json.headers()['content-type']).toContain('json')
    const body = JSON.parse(await json.text()) as AuthEvent[] | { rows: AuthEvent[] }
    const rows = Array.isArray(body) ? body : body.rows
    expect(rows.map((r) => r.auth_event_id)).toEqual([failure.auth_event_id])
    expect((await operator.raw('GET', `${EVENTS_API}/export?format=xml&ip_address=${ip}`)).status()).toBeGreaterThanOrEqual(400)
    // PCI 10.2.3: reading the trail is itself recorded.
    await expect.poll(async () => (await eventList(operator, { event_type: 'system_audit_export', limit: 5 })).rows.length, { timeout: 15_000 }).toBeGreaterThan(0)
  })

  test('C-MON-13 the Export menu opens the export with the filters, from the API', async ({ page, admin, operator, seedUser }) => {
    await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    await openLogs(page, 'severity=WARN')
    await page.getByRole('button', { name: 'Export' }).click()
    const requested = page.waitForRequest((r) => r.url().includes('/api/v1/auth-events/export'))
    const download = page.waitForEvent('download')
    await page.getByRole('menuitem', { name: 'CSV' }).click()
    const url = new URL((await requested).url())
    expect(url.pathname).toBe('/api/v1/auth-events/export')
    // Only what the endpoint accepts: not the console's own tab, sort or paging params (UIX-279).
    expect(Object.fromEntries(url.searchParams)).toEqual({ format: 'csv', severity: 'WARN' })
    expect((await download).suggestedFilename()).toMatch(/\.csv$/)
  })

  test('C-MON-14 the count endpoint needs an event type and counts the tenant\'s events of it', async ({ operator, seedUser }) => {
    await seedSignIns(operator, seedUser)
    const missing = await operator.raw('GET', `${EVENTS_API}/count`)
    expect(missing.status()).toBe(400)
    expect(await missing.text()).toContain('event_type query parameter is required')
    const fails = await operator.api<{ count: number }>('GET', `${EVENTS_API}/count?event_type=authn_login_fail`)
    expect(fails.count).toBeGreaterThanOrEqual(1)
    expect((await operator.api<{ count: number }>('GET', `${EVENTS_API}/count?event_type=no_such_event_type`)).count).toBe(0)
  })
})

test.describe('sign-in log axe and translation keys', () => {
  test('C-MON-30 axe and raw keys: the list, the open filters, the export menu, the empty search and the details page', async ({ page, admin, operator, seedUser }) => {
    const { success } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    await openLogs(page, 'limit=50')
    await expect.poll(async () => (await rowTexts(page)).length).toBeGreaterThan(0)
    await expectAccessible(page, 'sign-in log list', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'sign-in log list')
    await page.getByRole('button', { name: 'Filters' }).click()
    await expectAccessible(page, 'sign-in log filters', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'sign-in log filters')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Export' }).click()
    await expectAccessible(page, 'sign-in log export menu', { include: '[role="menu"]' })
    await page.keyboard.press('Escape')
    await page.goto(`${LOGS_URL}&category=SESSION&severity=CRITICAL&result=failure`)
    await expect(page.getByText('No results found')).toBeVisible()
    await expectAccessible(page, 'sign-in log empty', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'sign-in log empty')
    await openLogs(page, 'limit=50')
    await page.getByRole('row').filter({ hasText: success.event_type }).first().click()
    await expect(eventPanel(page)).toBeVisible()
    await expectAccessible(page, 'event beside the list', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'event beside the list')
    await page.goto(`/logs/${success.auth_event_id}`)
    await expect(page.getByText(success.event_type, { exact: true })).toBeVisible()
    await expectAccessible(page, 'event details', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'event details')
    await page.goto('/logs/01a2a10e-496a-7198-9112-000000000000')
    await expect(page.getByText('Event not found')).toBeVisible()
    await expectAccessible(page, 'event not found', HEADER_KBD)
  })

  test('C-MON-31 keyboard only: Tab to the search, Filters, Columns and Export; Escape returns to Export; Tab into a row and Enter opens the event beside the list, Escape returns to the row', async ({ page, admin, operator, seedUser }) => {
    const { ip, failure } = await seedSignIns(operator, seedUser)
    await signInToConsole(page, admin)
    await openLogs(page, 'limit=50')
    await page.getByRole('textbox', { name: /Search events/ }).focus()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Filters' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Columns' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Export' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'CSV' })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('button', { name: 'Export' })).toBeFocused()
    const row = page.getByRole('row').filter({ hasText: ip }).filter({ hasText: failure.event_type }).first()
    await row.focus()
    await expect(row).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(eventPanel(page)).toContainText(failure.event_type)
    await page.keyboard.press('Escape')
    await expect(eventPanel(page)).toBeHidden()
    await expect(row).toBeFocused()
  })
})
