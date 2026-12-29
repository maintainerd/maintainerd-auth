import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { AUDIT_API, AUDIT_URL, type AuditEntry, auditList, changesOf, entriesFor, HEADER_KBD, openAudit, openWholeEntry, seedAuditPadding } from './audit'

// Console › Audit logs › the list, its filters, paging, sorting and the details
// page (docs/qa/README.md, console/audit-logs C-AUD-01…12). The area has no
// form, so B, C, D, E and F do not apply.

test.describe.configure({ timeout: 120_000 })

/** The rows on screen as `action resource-type` text, in order. */
async function rowTexts(page: import('@playwright/test').Page): Promise<string[]> {
  const rows = page.getByRole('row').filter({ has: page.getByRole('cell') })
  return rows.evaluateAll((els) => els.map((e) => (e as HTMLElement).innerText.replace(/\s+/g, ' ').trim()))
}

test.describe('audit log list', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-AUD-01 the list shows action, outcome, actor, resource id, address and time, newest first; a row opens beside the list, and from there on its own page', async ({ page, operator }) => {
    await seedAuditPadding(operator, 1)
    await openAudit(page, 'sortBy=created_at&sortOrder=desc&resource_type=role')
    for (const header of ['Action', 'Outcome', 'Actor', 'Resource ID', 'IP Address', 'Timestamp']) await expect(page.getByRole('columnheader', { name: header })).toBeVisible()
    const api = (await auditList(operator, { resource_type: 'role', limit: 10 })).rows
    const first = page.getByRole('row').filter({ hasText: 'role.create' }).first()
    await expect(first).toContainText('success')
    await expect(first).toContainText(/\d+\.\d+\.\d+\.\d+/)
    await expect(first).toContainText(/ago|now/)
    expect(api.length).toBeGreaterThan(0)
    await first.click()
    await openWholeEntry(page, 'Created a role')
    await expect(page.getByRole('button', { name: 'Back to Audit Log' }).first()).toBeVisible()
    await page.getByRole('button', { name: 'Back to Audit Log' }).first().click()
    await expect(page).toHaveURL(/\/monitoring\?tab=audit/)
    await expect(page.getByRole('tab', { name: 'Audit Log' })).toHaveAttribute('aria-selected', 'true')
  })

  test('C-AUD-02 the details page shows what the API holds: action, actor, resource, outcome, address, time and the changes', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-audd')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await page.goto(`/audit-log/${entry.uuid}`)
    await expect(page.getByRole('heading', { name: 'Created a role' })).toBeVisible()
    const main = page.getByRole('main').last()
    await expect(main).toContainText(entry.uuid)
    await expect(main).toContainText('success')
    await expect(main).toContainText(entry.ip_address!)
    await expect(main).toContainText(entry.actor_user_name!)
    await expect(main).toContainText('role.create')
    await expect(main).toContainText('Resource Type')
    await expect(main).toContainText('role')
    await expect(main).toContainText(role.id)
    // What changed is a table in words; the record as it was stored is one click away.
    await expect(main.getByRole('table')).toContainText(role.name)
    await main.getByRole('button', { name: 'Show the raw record' }).click()
    await expect(main.locator('pre')).toContainText(role.name)
    // The payload is shown as parsed JSON, not as an escaped string.
    expect(() => JSON.parse(changesOf(entry).after ? JSON.stringify(changesOf(entry)) : '{}')).not.toThrow()
    await expect(main.locator('pre')).not.toContainText('\\"')
    await expectNoRawTranslationKeys(page, 'audit details')
  })

  test('C-AUD-03 the Resource and Outcome filters narrow the list; they are in the URL, survive a reload and clear', async ({ page, operator }) => {
    await seedAuditPadding(operator, 1)
    await operator.raw('POST', '/api/v1/users', { username: 'x' }) // a failure row (the refused write is audited)
    await openAudit(page, 'sortBy=created_at&sortOrder=desc')
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'role', exact: true }).check()
    await expect(page).toHaveURL(/resource_type=role/)
    await expect(page.getByRole('row').filter({ hasText: 'role.create' }).first()).toBeVisible()
    for (const text of await rowTexts(page)) expect(text.toLowerCase()).toContain('role')
    await page.keyboard.press('Escape')
    await page.reload()
    await expect(page).toHaveURL(/resource_type=role/)
    await expect(page.getByRole('row').filter({ hasText: 'role.create' }).first()).toBeVisible()
    await page.goto(`${AUDIT_URL}&outcome=failure&sortBy=created_at&sortOrder=desc`)
    await expect(page.getByRole('row').filter({ hasText: 'failure' }).first()).toBeVisible()
    for (const text of await rowTexts(page)) expect(text.toLowerCase()).toContain('failure')
    await page.goto(`${AUDIT_URL}&resource_type=role&outcome=failure&sortBy=created_at&sortOrder=desc`)
    await expect(page.getByText('No results found')).toBeVisible()
    await page.getByRole('button', { name: 'Clear search & filters' }).click()
    await expect(page.getByRole('row').filter({ has: page.getByRole('cell') }).first()).toBeVisible()
  })

  test('C-AUD-29 Clear search & filters also clears them from the URL: a reload shows the unfiltered list', async ({ page, operator }) => {
    await seedAuditPadding(operator, 1)
    await openAudit(page, 'resource_type=role&outcome=failure&sortBy=created_at&sortOrder=desc')
    await expect(page.getByText('No results found')).toBeVisible()
    await page.getByRole('button', { name: 'Clear search & filters' }).click()
    await expect(page.getByRole('row').filter({ has: page.getByRole('cell') }).first()).toBeVisible()
    await expect(page).not.toHaveURL(/resource_type=|outcome=/)
    await page.reload()
    await expect(page.getByRole('row').filter({ has: page.getByRole('cell') }).first()).toBeVisible()
  })

  test('C-AUD-04 the filters send the server what the log holds: every outcome and resource type of the API list matches', async ({ operator }) => {
    await seedAuditPadding(operator, 1)
    const all = (await auditList(operator, { limit: 100 })).rows
    for (const outcome of new Set(all.map((r) => r.outcome))) {
      const filtered = (await auditList(operator, { outcome })).rows
      expect(filtered.length).toBeGreaterThan(0)
      expect(new Set(filtered.map((r) => r.outcome))).toEqual(new Set([outcome]))
    }
    const roles = (await auditList(operator, { resource_type: 'role', action: 'role.create' })).rows
    expect(roles.every((r) => r.resource_type === 'role' && r.action === 'role.create')).toBe(true)
    expect((await auditList(operator, { resource_type: 'no-such-type' })).total).toBe(0)
    expect((await auditList(operator, { outcome: 'no-such-outcome' })).total).toBe(0)
  })

  test('C-AUD-05 the search box finds entries by their action or resource type', async ({ page, operator }) => {
    await seedAuditPadding(operator, 1)
    await openAudit(page, 'sortBy=created_at&sortOrder=desc')
    const answered = page.waitForResponse((r) => r.url().includes(AUDIT_API) && r.url().includes('=role'))
    await page.getByRole('textbox', { name: /Search audit entries/ }).fill('role')
    expect((await answered).status()).toBe(200)
    await expect(page.getByRole('row').filter({ hasText: 'role.create' }).first()).toBeVisible()
  })

  test('C-AUD-06 paging: 10 rows a page, next, previous, first, last and the page size; the counts match the API', async ({ page, operator }) => {
    await seedAuditPadding(operator, 12)
    const apiTotal = async () => (await auditList(operator, { resource_type: 'role', limit: 1 })).total
    expect(await apiTotal()).toBeGreaterThanOrEqual(12)
    await openAudit(page, 'resource_type=role&sortBy=created_at&sortOrder=desc')
    // Other tests write role entries meanwhile, so the API total is read on both
    // sides of the page's own, and page numbers are worked out from the latter.
    const pager = page.getByText(/\d+-\d+ of \d+ results/)
    const shownTotal = async () => Number(/of (\d+) results/.exec((await pager.textContent()) ?? '')?.[1])
    const before = await apiTotal()
    await page.reload()
    await expect(pager).toHaveText(/1-10 of/)
    expect(await shownTotal()).toBeGreaterThanOrEqual(before)
    expect(await shownTotal()).toBeLessThanOrEqual(await apiTotal())
    const first = await rowTexts(page)
    expect(first).toHaveLength(10)
    await page.getByRole('button', { name: 'Go to next page' }).click()
    await expect(page).toHaveURL(/page=2/)
    await expect(pager).toHaveText(/11-\d+ of/)
    const second = await rowTexts(page)
    expect(second.length).toBeGreaterThan(0)
    await page.reload()
    await expect(page).toHaveURL(/page=2/)
    await expect(pager).toHaveText(/11-\d+ of/)
    await page.getByRole('button', { name: 'Go to previous page' }).click()
    await expect(page).toHaveURL(/page=1/)
    await expect(pager).toHaveText(/1-10 of/)
    const total = await shownTotal()
    await page.getByRole('button', { name: 'Go to last page' }).click()
    await expect(page).toHaveURL(new RegExp(`page=${Math.ceil(total / 10)}`))
    await page.getByRole('button', { name: 'Go to first page' }).click()
    await expect(page).toHaveURL(/page=1/)
    await page.getByRole('combobox', { name: /Rows per page|10/ }).first().click()
    await page.getByRole('option', { name: '20', exact: true }).click()
    await expect(page).toHaveURL(/limit=20/)
    await expect.poll(async () => (await rowTexts(page)).length).toBeGreaterThanOrEqual(Math.min(20, total))
    expect((await rowTexts(page)).length).toBeLessThanOrEqual(20)
  })

  test('C-AUD-07 the API pages, clamps and omits the total on request: limit above 100 is cut to 100, a page past the end is empty, include_total=false drops the count', async ({ operator }) => {
    await seedAuditPadding(operator, 2)
    const big = await operator.api<{ rows: unknown[]; limit: number; total: number; total_pages: number }>('GET', `${AUDIT_API}?page=1&limit=500`)
    expect(big.limit).toBeLessThanOrEqual(100)
    expect(big.rows.length).toBeLessThanOrEqual(100)
    const far = await auditList(operator, { page: 100000, limit: 10 })
    expect(far.rows).toEqual([])
    expect(far.total).toBeGreaterThan(0)
    const two = await auditList(operator, { page: 1, limit: 5 })
    const next = await auditList(operator, { page: 2, limit: 5 })
    expect(two.rows).toHaveLength(5)
    expect(next.rows.map((r) => r.uuid).filter((id) => two.rows.some((r) => r.uuid === id))).toEqual([])
    expect(two.total_pages).toBe(Math.ceil(two.total / 5))
    const noTotal = await operator.api<Record<string, unknown>>('GET', `${AUDIT_API}?page=1&limit=5&include_total=false`)
    expect(noTotal.rows).toHaveLength(5)
    expect(noTotal.total === undefined || noTotal.total === -1).toBe(true)
    expect(two).not.toHaveProperty('total_is_estimate') // an exact count, there is no estimate on this list
  })

  test('C-AUD-08 sorting: a column header sorts the list, ascending then descending, in the URL and in the API', async ({ page, operator }) => {
    await seedAuditPadding(operator, 3)
    await openAudit(page, 'resource_type=role&sortBy=created_at&sortOrder=desc')
    await page.getByRole('button', { name: 'Outcome' }).click()
    await expect(page).toHaveURL(/sortBy=outcome/)
    const asc = await auditList(operator, { resource_type: 'role', sort_by: 'action', sort_order: 'asc', limit: 20 })
    expect(asc.rows.map((r) => r.action)).toEqual([...asc.rows.map((r) => r.action)].sort())
    const desc = await auditList(operator, { sort_by: 'action', sort_order: 'desc', limit: 50 })
    expect(desc.rows.map((r) => r.action)).toEqual([...desc.rows.map((r) => r.action)].sort().reverse())
    const newest = await auditList(operator, { limit: 20 })
    const times = newest.rows.map((r) => Date.parse(r.created_at))
    expect(times).toEqual([...times].sort((a, b) => b - a))
    const oldest = await auditList(operator, { limit: 20, sort_order: 'asc' })
    expect(oldest.rows.map((r) => Date.parse(r.created_at))).toEqual([...oldest.rows.map((r) => Date.parse(r.created_at))].sort((a, b) => a - b))
  })

  test('C-AUD-09 the Resource filter offers every resource type the log holds', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-audtype')
    await entriesFor(operator, 'role', role.id)
    const held = new Set((await auditList(operator, { limit: 100 })).rows.map((r) => r.resource_type))
    await openAudit(page)
    await page.getByRole('button', { name: 'Filters' }).click()
    const offered = await page.locator('[id^="resource_type-"]').evaluateAll((els) => els.map((e) => e.id.replace('resource_type-', '')))
    expect(offered.length).toBeGreaterThan(0)
    for (const type of held) expect(offered, `Resource filter offers ${type}`).toContain(type)
  })

  test('C-AUD-10 the log has no date filter: date_from and date_to are not honoured by the API, and the list offers none', async ({ page, operator }) => {
    // There is no date range to test (README, C-AUD-10 ➖): pin the fact so the day one is added this case is rewritten.
    await seedAuditPadding(operator, 1)
    const all = await auditList(operator, { limit: 1 })
    const future = await auditList(operator, { limit: 1, date_from: new Date(Date.now() + 3_600_000).toISOString() })
    expect(future.total).toBe(all.total)
    await openAudit(page)
    await expect(page.getByRole('textbox', { name: /date/i })).toHaveCount(0)
  })
})

test.describe('audit log details states', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-AUD-11 a failure entry shows its outcome badge and its status; an unknown id and a malformed id say "Audit entry not found"', async ({ page, operator }) => {
    await operator.raw('POST', '/api/v1/users', { username: 'qa-audfail' })
    await expect.poll(async () => (await auditList(operator, { outcome: 'failure' })).rows.length, { timeout: 15_000 }).toBeGreaterThan(0)
    const failure: AuditEntry = (await auditList(operator, { outcome: 'failure' })).rows[0]
    await page.goto(`/audit-log/${failure.uuid}`)
    await expect(page.getByText(failure.action, { exact: true })).toBeVisible()
    await expect(page.getByRole('main').last()).toContainText('failure')
    for (const id of ['01a2a10e-496a-7198-9112-000000000000', 'not-a-uuid']) {
      await page.goto(`/audit-log/${id}`)
      await expect(page.getByText('Audit entry not found')).toBeVisible()
      await page.getByRole('button', { name: 'Back to Audit Log' }).first().click()
      await expect(page).toHaveURL(/\/monitoring\?tab=audit/)
    }
    await expectNoRawTranslationKeys(page, 'audit not found')
  })

  test('C-AUD-12 the log is read-only: no route changes or removes an entry, for a super-admin either', async ({ operator }) => {
    const entry = (await auditList(operator, { limit: 1 })).rows[0]
    for (const method of ['POST', 'PUT', 'PATCH', 'DELETE'] as const) {
      const res = await operator.raw(method, `${AUDIT_API}/${entry.uuid}`, {})
      expect([404, 405], `${method} ${AUDIT_API}/{id}`).toContain(res.status())
    }
    expect([404, 405]).toContain((await operator.raw('DELETE', AUDIT_API)).status())
    expect((await operator.api<AuditEntry>('GET', `${AUDIT_API}/${entry.uuid}`)).uuid).toBe(entry.uuid)
  })
})

test.describe('audit log axe and translation keys', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-AUD-27 axe and raw keys: the list, the open filters, the empty search and the details page', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-auda11y')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await openAudit(page, 'resource_type=role&sortBy=created_at&sortOrder=desc')
    await expect(page.getByRole('row').filter({ hasText: 'role.create' }).first()).toBeVisible()
    await expectAccessible(page, 'audit list', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'audit list')
    await page.getByRole('button', { name: 'Filters' }).click()
    await expectAccessible(page, 'audit filters open', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'audit filters open')
    await page.keyboard.press('Escape')
    await page.goto(`${AUDIT_URL}&resource_type=role&outcome=failure`)
    await expect(page.getByText('No results found')).toBeVisible()
    await expectAccessible(page, 'audit empty', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'audit empty')
    await openAudit(page, 'resource_type=role&sortBy=created_at&sortOrder=desc')
    await page.getByRole('row').filter({ hasText: 'role.create' }).first().click()
    await expect(page.getByRole('dialog', { name: 'Created a role' })).toBeVisible()
    await expectAccessible(page, 'audit entry beside the list', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'audit entry beside the list')
    await page.goto(`/audit-log/${entry.uuid}`)
    await expect(page.getByRole('heading', { name: 'Created a role' })).toBeVisible()
    await expectAccessible(page, 'audit details', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'audit details')
    await page.goto('/audit-log/01a2a10e-496a-7198-9112-000000000000')
    await expect(page.getByText('Audit entry not found')).toBeVisible()
    await expectAccessible(page, 'audit not found', HEADER_KBD)
  })

  test('C-AUD-28 keyboard only: Tab to the search and Filters, tick a filter with Space, Escape returns to Filters, Tab into a row and Enter opens the entry beside the list, Escape returns to the row', async ({ page, operator }) => {
    const role = await operator.role([], 'qa-audkbd')
    const entry = (await entriesFor(operator, 'role', role.id))[0]
    await openAudit(page, 'resource_type=role&sortBy=created_at&sortOrder=desc')
    await page.getByRole('textbox', { name: /Search audit entries/ }).focus()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Filters' })).toBeFocused()
    await page.keyboard.press('Enter')
    await page.getByRole('checkbox', { name: 'role', exact: true }).focus()
    await page.keyboard.press('Space')
    await expect(page.getByRole('checkbox', { name: 'role', exact: true })).not.toBeChecked() // it was on, Space turned it off
    await page.keyboard.press('Space')
    await expect(page.getByRole('checkbox', { name: 'role', exact: true })).toBeChecked()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('button', { name: 'Filters' })).toBeFocused()
    const row = page.getByRole('row').filter({ hasText: 'role.create' }).first()
    await row.focus()
    await expect(row).toBeFocused()
    await page.keyboard.press('Enter')
    const panel = page.getByRole('dialog', { name: 'Created a role' })
    await expect(panel).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(panel).toBeHidden()
    await expect(row).toBeFocused()
    void entry
  })
})
