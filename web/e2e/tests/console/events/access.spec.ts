import { expect, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { routeFor, ROUTES_API, seedRoute, TENANT_TYPES_API, TYPES_API, eventTypes, tenantType, ROUTES_URL, TYPES_URL } from './events'

// Console › Events › permission denied for a lesser role and isolation
// (docs/qa/README.md, console/events C-EVT-20…27). Slots 20-29 of the event
// type catalog (events.ts).

test.describe.configure({ timeout: 90_000 })

const NO_ACCESS = "You don't have access"

test.describe('permission denied for a lesser role', () => {
  test('C-EVT-20 an event-route:read admin sees Event Routes and Event Types, not Webhooks, New Route, a row menu or the form routes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['event-route:read'], 'qa-evt-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const route = await seedRoute(operator, 20)
    await signInToConsole(page, lesser)
    await page.goto(`${ROUTES_URL}&search=${route.event_type_key}`)
    await expect(page.getByRole('tab', { name: 'Event Routes' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tab', { name: 'Webhooks' })).toHaveCount(0)
    await expect(page.getByRole('tab', { name: 'Event Types' })).toBeVisible()
    const row = page.getByRole('row').filter({ hasText: route.event_type_key })
    await expect(row).toHaveCount(1)
    await expect(page.getByRole('button', { name: 'New Route' })).toHaveCount(0)
    await expect(row.getByRole('button', { name: 'Open menu' })).toHaveCount(0)
    await row.getByText(route.event_type_key).click()
    await expect(page).not.toHaveURL(/\/event-routes\//)
    await page.goto('/event-routes/create')
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    await page.goto(`/event-routes/${route.uuid}/edit`)
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'event routes access denied')
  })

  test('C-EVT-21 the same admin is not offered the event type switches, which need webhook-endpoint:update', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['event-route:read'], 'qa-evt-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    await signInToConsole(page, lesser)
    await page.goto(TYPES_URL)
    await expect(page.getByText('api.created', { exact: true })).toBeVisible()
    const enabledSwitches = page.getByRole('switch').and(page.locator(':not([disabled])'))
    await expect(enabledSwitches).toHaveCount(0)
  })

  test('C-EVT-22 the same admin\'s browser sends create, update, delete and the event type toggle: every write is 403 and nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['event-route:read'], 'qa-evt-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const route = await seedRoute(operator, 21)
    const free = (await eventTypes(operator))[22]
    await signInToConsole(page, lesser)
    const attempts = [
      await pageFetch(page, 'POST', ROUTES_API, { event_type_id: free.uuid }),
      await pageFetch(page, 'PUT', `${ROUTES_API}/${route.uuid}`, { enabled: false }),
      await pageFetch(page, 'DELETE', `${ROUTES_API}/${route.uuid}`),
      await pageFetch(page, 'PUT', TENANT_TYPES_API, { event_type_id: free.uuid, enabled: false }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403])
    expect(await routeFor(operator, route.event_type_key)).toMatchObject({ enabled: true })
    expect(await routeFor(operator, free.key)).toBeUndefined()
    expect((await tenantType(operator, free.uuid))?.enabled ?? true).toBe(true)
    // What the role does hold still works.
    expect((await pageFetch(page, 'GET', ROUTES_API)).status).toBe(200)
    expect((await pageFetch(page, 'GET', TYPES_API)).status).toBe(200)
    expect((await pageFetch(page, 'GET', TENANT_TYPES_API)).status).toBe(403)
  })

  test('C-EVT-23 a webhook-endpoint:read admin sees Webhooks and Event Types, and the routes tab and API are closed to them', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['webhook-endpoint:read'], 'qa-whk-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    await signInToConsole(page, lesser)
    await page.goto(ROUTES_URL)
    await expect(page.getByRole('tab', { name: 'Webhooks' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tab', { name: 'Event Routes' })).toHaveCount(0)
    await expect(page.getByRole('tab', { name: 'Event Types' })).toBeVisible()
    expect((await pageFetch(page, 'GET', ROUTES_API)).status).toBe(403)
    expect((await pageFetch(page, 'GET', TYPES_API)).status).toBe(200)
    await page.goto('/event-routes/create')
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
  })

  test('C-EVT-24 an admin with no event permission gets "You don\'t have access" on /events and 403 on every event API', async ({ page, lesserUser }) => {
    await signInToConsole(page, lesserUser)
    await page.goto('/events')
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    const reads = [await pageFetch(page, 'GET', ROUTES_API), await pageFetch(page, 'GET', TYPES_API), await pageFetch(page, 'GET', TENANT_TYPES_API)]
    expect(reads.map((r) => r.status)).toEqual([403, 403, 403])
    await expectNoRawTranslationKeys(page, 'events access denied')
  })

  test('C-EVT-25 an admin who may write but has no step-up (password only) is refused create, update, delete and the toggle', async ({ page, operator, readyUser }) => {
    const writer = await operator.role(['event-route:read', 'event-route:create', 'event-route:update', 'event-route:delete', 'webhook-endpoint:read', 'webhook-endpoint:update'], 'qa-evt-writer')
    const lesser = await readyUser({ roleIds: [writer.id] }) // acr=1
    const route = await seedRoute(operator, 23)
    const free = (await eventTypes(operator))[24]
    await signInToConsole(page, lesser)
    const writes = [
      await pageFetch(page, 'POST', ROUTES_API, { event_type_id: free.uuid }),
      await pageFetch(page, 'PUT', `${ROUTES_API}/${route.uuid}`, { enabled: false }),
      await pageFetch(page, 'DELETE', `${ROUTES_API}/${route.uuid}`),
      await pageFetch(page, 'PUT', TENANT_TYPES_API, { event_type_id: free.uuid, enabled: false }),
    ]
    expect(writes.map((w) => w.status)).toEqual([403, 403, 403, 403])
    expect(JSON.stringify(writes[0].body)).toMatch(/step.?up/i)
    expect(await routeFor(operator, route.event_type_key)).toMatchObject({ enabled: true })
    expect(await routeFor(operator, free.key)).toBeUndefined()
  })
})

test.describe('isolation', () => {
  test('C-EVT-26 ids that are not this tenant\'s (another tenant\'s, unknown) answer 404 on read, update and delete, and create refuses them', async ({ page, admin, operator }) => {
    // The second tenant cannot be given an administrator through the public API
    // (a member added to it is a credential-less copy, and the root's cross-tenant
    // routes refuse to grant it a management role), so a route that exists in
    // another tenant cannot be seeded. An id the tenant does not own is what the
    // lookups see either way: they are tenant-scoped, never "forbidden", never data.
    const stranger = '01a2a10e-c94b-734c-afc6-6878e11a7b45'
    await signInToConsole(page, admin)
    const attempts = [
      await pageFetch(page, 'GET', `${ROUTES_API}/${stranger}`),
      await pageFetch(page, 'PUT', `${ROUTES_API}/${stranger}`, { enabled: false }),
      await pageFetch(page, 'DELETE', `${ROUTES_API}/${stranger}`),
      await pageFetch(page, 'POST', ROUTES_API, { event_type_id: stranger }),
      await pageFetch(page, 'PUT', TENANT_TYPES_API, { event_type_id: stranger, enabled: false }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([404, 404, 404, 404, 404])
    // Every route of this tenant's list is on an event type of this tenant's own catalog.
    const catalog = new Set((await eventTypes(operator)).map((t) => t.uuid))
    for (const route of await operator.api<{ event_type_id: string }[]>('GET', ROUTES_API)) expect(catalog.has(route.event_type_id)).toBe(true)
    await page.goto(`/event-routes/${stranger}/edit`)
    await expect(page.getByRole('heading', { name: /Edit/ })).toBeVisible()
    // The page says that the route is not there; it used to show a form without data (UIX-371).
    await expect(page.getByRole('heading', { name: 'Event route not found' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Update Route' })).toHaveCount(0)
  })
})
