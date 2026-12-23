import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import { freeType, openRoutes, ROUTES_API, ROUTES_URL, RouteForm, routeAction, routeFor, routeRow, seedRoute, typeConfirmName } from './events'

// Console › Events › event routes: create, edit, enable, disable, delete and the
// listing (docs/qa/README.md, console/events C-EVT-01…19). Each case owns one
// event type of the catalog (slots 0-9, see events.ts) so the cases run in parallel.

test.describe.configure({ timeout: 90_000 })

test.describe('event routes', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-EVT-01 create a route from the form: toast, back on the list, the API holds an enabled RabbitMQ route', async ({ page, operator }) => {
    const type = await freeType(operator, 0)
    const form = new RouteForm(page)
    await form.openCreate()
    await expect(page.getByRole('heading', { name: 'Create Event Route' })).toBeVisible()
    await form.chooseType(type.key)
    await expectExactlyOneWrite(page, { method: 'POST', path: ROUTES_API }, () => form.create.click(), () => expect(toast(page, 'Route created')).toBeVisible())
    await expect(page).toHaveURL(/\/events\?tab=routes/)
    const row = routeRow(page, type.key)
    await openRoutes(page, type.key)
    await expect(row).toContainText('rabbitmq')
    await expect(row).toContainText('Enabled')
    expect(await routeFor(operator, type.key)).toMatchObject({ event_type_id: type.uuid, channel: 'rabbitmq', enabled: true })
  })

  test('C-EVT-02 edit a route: the type is read-only, the Enabled switch saves; from the row menu and by clicking the row', async ({ page, operator }) => {
    const route = await seedRoute(operator, 1)
    await routeAction(page, route.event_type_key, 'Edit Route')
    const form = new RouteForm(page)
    await expect(page.getByRole('heading', { name: `Edit ${route.event_type_key}` })).toBeVisible()
    await expect(page.getByRole('combobox', { name: /Event type/ })).toHaveCount(0)
    await expect(form.enabled).toBeChecked()
    await form.enabled.click()
    await expect(form.enabled).not.toBeChecked()
    await form.update.click()
    await expect(toast(page, 'Route updated')).toBeVisible()
    await expect(page).toHaveURL(/\/events\?tab=routes/)
    expect((await routeFor(operator, route.event_type_key))?.enabled).toBe(false)
    await openRoutes(page, route.event_type_key)
    await expect(routeRow(page, route.event_type_key)).toContainText('Disabled')
    // A click on the row opens the same form.
    await routeRow(page, route.event_type_key).getByText(route.event_type_key).click()
    await expect(page).toHaveURL(new RegExp(`/event-routes/${route.uuid}/edit`))
    await expect(form.enabled).not.toBeChecked()
  })

  test('C-EVT-03 disable asks first and says what stops; enable asks nothing; both are saved and toasted', async ({ page, operator }) => {
    const route = await seedRoute(operator, 2)
    await routeAction(page, route.event_type_key, 'Disable Route')
    const dialog = page.getByRole('dialog', { name: 'Disable Route' })
    await expect(dialog).toContainText(`${route.event_type_key} events will stop being published to rabbitmq until the route is enabled again.`)
    await dialog.getByRole('button', { name: 'Disable', exact: true }).click()
    await expect(toast(page, 'Route disabled')).toBeVisible()
    expect((await routeFor(operator, route.event_type_key))?.enabled).toBe(false)
    await expect(routeRow(page, route.event_type_key)).toContainText('Disabled')
    // Enabling is not destructive: no dialog.
    await routeAction(page, route.event_type_key, 'Enable Route')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(toast(page, 'Route enabled')).toBeVisible()
    expect((await routeFor(operator, route.event_type_key))?.enabled).toBe(true)
    await expect(routeRow(page, route.event_type_key)).toContainText('Enabled')
  })

  test('C-EVT-04 delete types the key to confirm; toast, gone from the list and the API, and the type can be routed again', async ({ page, operator }) => {
    const route = await seedRoute(operator, 3)
    await routeAction(page, route.event_type_key, 'Delete Route')
    const dialog = page.getByRole('dialog', { name: 'Delete Route' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${route.event_type_key}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, { method: 'DELETE', path: `${ROUTES_API}/${route.uuid}` }, () => confirm.click(), () => expect(toast(page, 'Route deleted')).toBeVisible())
    await expect(routeRow(page, route.event_type_key)).toHaveCount(0)
    expect(await routeFor(operator, route.event_type_key)).toBeUndefined()
    expect((await operator.raw('GET', `${ROUTES_API}/${route.uuid}`)).status()).toBe(404)
    const form = new RouteForm(page)
    await form.openCreate()
    await form.type.click()
    await expect(page.getByRole('option', { name: route.event_type_key, exact: true })).toBeVisible()
  })

  test('C-EVT-05 the create form offers only event types without a route; the list searches by key and filters by status; both survive a reload', async ({ page, operator }) => {
    const [on, off] = [await seedRoute(operator, 4), await seedRoute(operator, 5, false)]
    const form = new RouteForm(page)
    await form.openCreate()
    await form.type.click()
    await expect(page.getByRole('option', { name: on.event_type_key, exact: true })).toHaveCount(0)
    await expect(page.getByRole('option', { name: off.event_type_key, exact: true })).toHaveCount(0)
    await page.keyboard.press('Escape')

    await openRoutes(page)
    const search = page.getByRole('textbox', { name: /Search routes/ })
    await search.fill(on.event_type_key)
    await expect(routeRow(page, on.event_type_key)).toHaveCount(1)
    await expect(routeRow(page, off.event_type_key)).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`search=${on.event_type_key.replace('.', '\\.')}`))
    await page.goto(`${ROUTES_URL}&search=${off.event_type_key}&status=enabled`)
    await expect(page.getByText('No results found')).toBeVisible()
    await page.goto(`${ROUTES_URL}&search=${off.event_type_key}&status=disabled`)
    await expect(routeRow(page, off.event_type_key)).toHaveCount(1)
    await page.reload()
    await expect(routeRow(page, off.event_type_key)).toHaveCount(1)
    await expect(page).toHaveURL(/status=disabled/)
    await page.goto(`${ROUTES_URL}&search=${encodeURIComponent('no-such-event-' + 'x'.repeat(200))}`)
    await expect(page.getByText('No results found')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'routes empty search')
  })

  test('C-EVT-06 the tab is in the URL: Event Routes and Event Types survive a reload; Webhooks is the first tab', async ({ page }) => {
    await page.goto('/events')
    await expect(page.getByRole('tab', { name: 'Webhooks' })).toHaveAttribute('aria-selected', 'true')
    await page.getByRole('tab', { name: 'Event Routes' }).click()
    await expect(page).toHaveURL(/[?&]tab=routes/)
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Event Routes' })).toHaveAttribute('aria-selected', 'true')
    await page.getByRole('tab', { name: 'Event Types' }).click()
    await expect(page).toHaveURL(/[?&]tab=types/)
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Event Types' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('switch', { name: /^(Enable|Disable) api\.created$/ })).toBeVisible()
  })

  test('C-EVT-07 empty form: the event type is required, on the field, aria-invalid, and no POST', async ({ page }) => {
    const form = new RouteForm(page)
    await form.openCreate()
    await expectNoWrite(page, { method: 'POST', path: ROUTES_API }, () => form.create.click(), () => expect(page.getByText('Event type is required')).toBeVisible())
    await expect(form.type).toHaveAttribute('aria-invalid', 'true')
    await expect(page).toHaveURL(/\/event-routes\/create$/)
    await expectNoRawTranslationKeys(page, 'route form required')
  })

  test('C-EVT-08 the server refuses a non-UUID, an unknown and a missing event type, and a bad route id', async ({ operator }) => {
    const bad = await operator.raw('POST', ROUTES_API, { event_type_id: 'not-a-uuid' })
    expect(bad.status()).toBe(400)
    expect(await bad.text()).toContain('event_type_id must be a UUID')
    const missing = await operator.raw('POST', ROUTES_API, {})
    expect(missing.status()).toBe(400)
    expect(await missing.text()).toContain('event_type_id is required')
    const unknown = await operator.raw('POST', ROUTES_API, { event_type_id: '01a2a10e-496a-7198-9112-000000000000' })
    expect([400, 404]).toContain(unknown.status())
    expect((await operator.raw('PUT', `${ROUTES_API}/not-a-uuid`, { enabled: true })).status()).toBe(400)
    expect((await operator.raw('GET', `${ROUTES_API}/not-a-uuid`)).status()).toBe(400)
    expect((await operator.raw('DELETE', `${ROUTES_API}/not-a-uuid`)).status()).toBe(400)
  })

  test('C-EVT-19 an update that does not say whether to enable or disable is refused, not read as "enable"', async ({ operator }) => {
    knownBug('PLT-045', 'PUT /event-routes/{id} with no "enabled" answers 200 and turns the route on: an empty or mistyped body silently re-enables a disabled route')
    const route = await seedRoute(operator, 6, false)
    const res = await operator.raw('PUT', `${ROUTES_API}/${route.uuid}`, {})
    expect(res.status()).toBe(400)
    expect((await routeFor(operator, route.event_type_key))?.enabled).toBe(false)
  })
})
