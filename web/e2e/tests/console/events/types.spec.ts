import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { eventTypes, HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT, TENANT_TYPES_API, tenantType, TYPES_API, TYPES_URL } from './events'

// Console › Events › event types: the catalog and the tenant-wide on/off switch
// per type (docs/qa/README.md, console/events C-EVT-30…37). Slots 30-39 of the
// event type catalog (events.ts).

test.describe.configure({ timeout: 90_000 })

test.describe('event types', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-EVT-30 the switch turns a type off for the tenant and on again: toast, the API override, the dimmed row', async ({ page, operator }) => {
    knownBug('PLT-042', 'the first switch-off of an event type is stored as enabled (the create path drops the false), so the switch snaps back on')
    const type = (await eventTypes(operator))[30]
    await page.goto(TYPES_URL)
    const off = page.getByRole('switch', { name: `Disable ${type.key}` })
    try {
      await off.click()
      await expect(toast(page, `${type.key} disabled`)).toBeVisible()
      await expect(page.getByRole('switch', { name: `Enable ${type.key}` })).not.toBeChecked()
      expect((await tenantType(operator, type.uuid))?.enabled).toBe(false)
      await page.reload()
      await expect(page.getByRole('switch', { name: `Enable ${type.key}` })).not.toBeChecked()
      await page.getByRole('switch', { name: `Enable ${type.key}` }).click()
      await expect(toast(page, `${type.key} enabled`)).toBeVisible()
      await expect(page.getByRole('switch', { name: `Disable ${type.key}` })).toBeChecked()
      expect((await tenantType(operator, type.uuid))?.enabled).toBe(true)
    } finally {
      await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: true })
    }
  })

  test('C-EVT-31 the catalog is grouped by category with counts; search matches key, category and description; a miss says so', async ({ page, operator }) => {
    const catalog = await eventTypes(operator)
    await page.goto(TYPES_URL)
    const categories = [...new Set(catalog.map((t) => t.category))]
    for (const category of categories) {
      const count = catalog.filter((t) => t.category === category).length
      await expect(page.getByText(count === 1 ? '1 event type' : `${count} event types`, { exact: true }).first()).toBeVisible()
    }
    const search = page.getByRole('textbox', { name: /Search event types/ })
    const sample = catalog[31]
    await search.fill(sample.key)
    await expect(page.getByRole('switch', { name: new RegExp(`^(Enable|Disable) ${sample.key.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`) })).toHaveCount(1)
    await search.fill(sample.category.toLowerCase())
    const inCategory = catalog.filter((t) => t.category === sample.category).length
    await expect(page.getByRole('switch')).toHaveCount(inCategory)
    await search.fill(sample.description.slice(0, 12).toUpperCase())
    await expect(page.getByText(sample.key, { exact: true }).first()).toBeVisible()
    await search.fill(`no-such-event-${'x'.repeat(200)}`)
    await expect(page.getByText('No matching event types')).toBeVisible()
    await expect(page.getByRole('switch')).toHaveCount(0)
    await search.fill('')
    await expect(page.getByRole('switch')).toHaveCount(catalog.length)
    await expectNoRawTranslationKeys(page, 'event types search')
  })

  test('C-EVT-32 the toggle API refuses a missing or malformed event type id, and an unknown one is a 404', async ({ operator }) => {
    const bad = await operator.raw('PUT', TENANT_TYPES_API, { enabled: false })
    expect(bad.status()).toBe(400)
    expect(await bad.text()).toContain('event_type_id is required')
    const malformed = await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: 'nope', enabled: false })
    expect(malformed.status()).toBe(400)
    expect(await malformed.text()).toContain('event_type_id must be a UUID')
    const unknown = await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: '01a2a10e-496a-7198-9112-000000000000', enabled: false })
    expect(unknown.status()).toBe(404)
  })

  test('C-EVT-33 the toggle answered with 500: shown, the switch stays where the server has it, nothing is saved', async ({ page, operator }) => {
    const type = (await eventTypes(operator))[32]
    await page.route(`**${TENANT_TYPES_API}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await page.goto(TYPES_URL)
    await page.getByRole('switch', { name: `Disable ${type.key}` }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, `${type.key} disabled`)).toHaveCount(0)
    await expect(page.getByRole('switch', { name: `Disable ${type.key}` })).toBeChecked()
    expect((await tenantType(operator, type.uuid))?.enabled ?? true).toBe(true)
    await expectNoRawTranslationKeys(page, 'event type toggle error')
  })

  test('C-EVT-34 the Event Types tab of an event-route:read admin shows a type the tenant switched off as off', async ({ page, operator, readyUser }) => {
    knownBug('UIX-272', 'the Event Types tab offers every on/off switch to an admin without webhook-endpoint:update, and shows state it cannot read')
    const type = (await eventTypes(operator))[33]
    const reader = await operator.role(['event-route:read'], 'qa-evt-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    try {
      await operator.api('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: false })
      await page.context().clearCookies()
      await signInToConsole(page, lesser)
      await page.goto(TYPES_URL)
      await expect(page.getByText(type.key, { exact: true })).toBeVisible()
      // The tenant's overrides are readable with webhook-endpoint:read only: the tab must not claim "enabled".
      await expect(page.getByRole('switch', { name: `Disable ${type.key}` })).toHaveCount(0)
    } finally {
      await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: true })
    }
  })

  test('C-EVT-35 keyboard: Tab to a switch, Space flips it; the focus stays on it. axe and raw keys on the tab', async ({ page, operator }) => {
    const type = (await eventTypes(operator))[34]
    // An override row exists already: the first switch-off of a type is PLT-042 (C-EVT-30).
    await operator.api('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: true })
    await page.goto(TYPES_URL)
    const sw = page.getByRole('switch', { name: `Disable ${type.key}` })
    await expectAccessible(page, 'event types tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'event types tab')
    try {
      await sw.focus()
      await page.keyboard.press('Space')
      await expect(toast(page, `${type.key} disabled`)).toBeVisible()
      await expect(page.getByRole('switch', { name: `Enable ${type.key}` })).toBeFocused()
      await expectNoRawTranslationKeys(page, 'event types tab, one type off')
    } finally {
      await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: true })
    }
  })

  test('C-EVT-38 a switched-off event type is still readable: the dimmed row meets the contrast threshold', async ({ page, operator }) => {
    knownBug('UIX-283', 'the row of a disabled event type is dimmed with opacity-50, which drops its key and description below the 4.5:1 contrast of WCAG 1.4.3')
    const type = (await eventTypes(operator))[36]
    await operator.api('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: false })
    await operator.api('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: false }) // the second call stores it (PLT-042)
    try {
      await page.goto(TYPES_URL)
      await expect(page.getByRole('switch', { name: `Enable ${type.key}` })).not.toBeChecked()
      await expectAccessible(page, 'event types tab, one type off', HEADER_KBD)
    } finally {
      await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: true })
    }
  })

  test('C-EVT-36 the catalog API is the same for the browser as for the operator and lists every category', async ({ page, operator }) => {
    await page.goto(TYPES_URL)
    const fromPage = await pageFetch(page, 'GET', TYPES_API)
    expect(fromPage.status).toBe(200)
    const rows = (fromPage.body as { data: { key: string }[] }).data
    expect(rows.map((r) => r.key).sort()).toEqual((await eventTypes(operator)).map((t) => t.key).sort())
  })

  test('C-EVT-37 the API stores the first switch-off of an event type as disabled, and answers what it stored', async ({ operator }) => {
    knownBug('PLT-042', 'the first switch-off of an event type is stored as enabled (the create path drops the false), so the switch snaps back on')
    const type = (await eventTypes(operator))[35]
    try {
      const first = await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: false })
      expect(first.status()).toBe(200)
      expect(((await first.json()) as { data: { enabled: boolean } }).data.enabled).toBe(false)
      expect((await tenantType(operator, type.uuid))?.enabled).toBe(false)
    } finally {
      await operator.raw('PUT', TENANT_TYPES_API, { event_type_id: type.uuid, enabled: true })
    }
  })
})
