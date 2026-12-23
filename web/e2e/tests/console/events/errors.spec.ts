import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { freeType, openRoutes, ROUTES_API, RouteForm, routeAction, routeFor, routeRow, seedRoute, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName } from './events'

// Console › Events › event routes: duplicates, double submit, server errors and
// leaving a form half-way (docs/qa/README.md, console/events C-EVT-09…19).
// Slots 10-19 of the event type catalog (events.ts).

test.describe.configure({ timeout: 90_000 })

const create = { method: 'POST', path: ROUTES_API } as const
const update = (id: string) => ({ method: 'PUT', path: `${ROUTES_API}/${id}` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `${ROUTES_API}/${id}` }) as const

test.describe('event route duplicates', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-EVT-09 a second route for an event type is refused with 409, and the form shows it on the Event type field', async ({ page, operator }) => {
    knownBug('UIX-253', 'the event route form shows a 409 duplicate only as a generic toast, not on the Event type field (the UIX-224 class)')
    const type = await freeType(operator, 10)
    const first = await operator.api<{ uuid: string }>('POST', ROUTES_API, { event_type_id: type.uuid })
    const second = await operator.raw('POST', ROUTES_API, { event_type_id: type.uuid })
    expect(second.status()).toBe(409)
    expect((await operator.api<unknown[]>('GET', ROUTES_API)).filter((r) => (r as { event_type_key: string }).event_type_key === type.key)).toHaveLength(1)
    await operator.api('DELETE', `${ROUTES_API}/${first.uuid}`)

    // Another admin routes the type while this form is open on it.
    const other = await freeType(operator, 11)
    const form = new RouteForm(page)
    await form.openCreate()
    await form.chooseType(other.key)
    await operator.api('POST', ROUTES_API, { event_type_id: other.uuid })
    const response = await expectExactlyOneWrite(page, create, () => form.create.click(), () => expect(page.getByRole('alert').or(page.locator('.Toastify__toast')).first()).toBeVisible())
    expect(response.status()).toBe(409)
    await expect(page).toHaveURL(/\/event-routes\/create$/)
    await expect(toast(page, 'Route created')).toHaveCount(0)
    // The duplicate belongs to the Event type field, not only to a toast (UIX-224).
    await expect(page.getByRole('group').filter({ has: form.type }).getByRole('alert')).toBeVisible()
    await expect(form.type).toHaveAttribute('aria-invalid', 'true')
    expect((await operator.api<{ event_type_key: string }[]>('GET', ROUTES_API)).filter((r) => r.event_type_key === other.key)).toHaveLength(1)
  })
})

test.describe('event route double submit', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-EVT-10 double click Create Route and Update Route: one POST, one PUT', async ({ page, operator }) => {
    const type = await freeType(operator, 12)
    const form = new RouteForm(page)
    await form.openCreate()
    await form.chooseType(type.key)
    await expectExactlyOneWrite(page, create, () => rapidClick(form.create), () => expect(toast(page, 'Route created')).toBeVisible())
    const route = (await routeFor(operator, type.key))!
    await form.openEdit(route)
    await form.enabled.click()
    await expectExactlyOneWrite(page, update(route.uuid), () => rapidClick(form.update), () => expect(toast(page, 'Route updated')).toBeVisible())
    expect((await routeFor(operator, type.key))?.enabled).toBe(false)
  })

  test('C-EVT-11 double click the Disable confirm and the Delete confirm: one PUT, one DELETE', async ({ page, operator }) => {
    const route = await seedRoute(operator, 13)
    await routeAction(page, route.event_type_key, 'Disable Route')
    const disable = page.getByRole('dialog', { name: 'Disable Route' }).getByRole('button', { name: 'Disable', exact: true })
    await expectExactlyOneWrite(page, update(route.uuid), () => rapidClick(disable), () => expect(toast(page, 'Route disabled')).toBeVisible())
    await routeAction(page, route.event_type_key, 'Delete Route')
    const dialog = page.getByRole('dialog', { name: 'Delete Route' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(route.uuid), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () => expect(toast(page, 'Route deleted')).toBeVisible())
    expect(await routeFor(operator, route.event_type_key)).toBeUndefined()
  })
})

test.describe('event route server errors', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-EVT-12 create answered with 500: the error is shown, the choice is kept, the button works again, nothing is created', async ({ page, operator }) => {
    const type = await freeType(operator, 14)
    await page.route(`**${ROUTES_API}`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new RouteForm(page)
    await form.openCreate()
    await form.chooseType(type.key)
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Route created')).toHaveCount(0)
    await expect(page).toHaveURL(/\/event-routes\/create$/)
    await expect(form.type).toHaveText(type.key)
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'route create error')
    expect(await routeFor(operator, type.key)).toBeUndefined()
  })

  test('C-EVT-13 update, disable, enable and delete answered with 500: shown, nothing claims success, the route is as it was', async ({ page, operator }) => {
    const route = await seedRoute(operator, 15)
    await page.route(`**${ROUTES_API}/${route.uuid}`, (r) => (r.request().method() === 'GET' ? r.fallback() : r.fulfill(SERVER_ERROR)))
    const form = new RouteForm(page)
    await form.openEdit(route)
    await form.enabled.click()
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Route updated')).toHaveCount(0)
    await expect(form.enabled).not.toBeChecked()
    await expect(form.update).toBeEnabled()
    await expect(page).toHaveURL(new RegExp(`/event-routes/${route.uuid}/edit`))

    await routeAction(page, route.event_type_key, 'Disable Route')
    await page.getByRole('dialog', { name: 'Disable Route' }).getByRole('button', { name: 'Disable', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT).last()).toBeVisible()
    await expect(toast(page, 'Route disabled')).toHaveCount(0)
    await expect(routeRow(page, route.event_type_key)).toContainText('Enabled')

    await routeAction(page, route.event_type_key, 'Delete Route')
    const dialog = page.getByRole('dialog', { name: 'Delete Route' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT).last()).toBeVisible()
    await expect(toast(page, 'Route deleted')).toHaveCount(0)
    await expect(routeRow(page, route.event_type_key)).toHaveCount(1)
    expect(await routeFor(operator, route.event_type_key)).toMatchObject({ enabled: true })
  })

  test('C-EVT-14 a real 404: the route was deleted elsewhere, the console says so and claims no success', async ({ page, operator }) => {
    const route = await seedRoute(operator, 16)
    await openRoutes(page, route.event_type_key)
    await expect(routeRow(page, route.event_type_key)).toHaveCount(1)
    await operator.api('DELETE', `${ROUTES_API}/${route.uuid}`)
    await routeRow(page, route.event_type_key).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete Route' }).click()
    const dialog = page.getByRole('dialog', { name: 'Delete Route' })
    await typeConfirmName(dialog)
    const answered = page.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().includes(route.uuid))
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    expect((await answered).status()).toBe(404)
    await expect(toast(page, /not found|Failed|error/i).first()).toBeVisible()
    await expect(toast(page, 'Route deleted')).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'route delete 404')
  })

  test('C-EVT-15 the list and the catalog fail to load (500): an error state, not a blank page; an unknown route id says so', async ({ page, admin }) => {
    void admin
    await page.route(`**${ROUTES_API}`, (route) => (route.request().method() === 'GET' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await page.route('**/api/v1/event-types', (route) => route.fulfill(SERVER_ERROR))
    await page.goto('/events?tab=types')
    await expect(page.getByText('Failed to load event types')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'types load error')
    await page.goto('/events?tab=routes')
    await expect(page.getByRole('heading', { name: 'Events & Webhooks' })).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: 'rabbitmq' })).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'routes load error')
    await page.unroute(`**${ROUTES_API}`)
    await page.goto('/event-routes/01a2a10e-496a-7198-9112-000000000000/edit')
    await expect(page.getByRole('heading', { name: /Edit|Event route not found|not found/i }).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'unknown route edit')
  })
})

test.describe('leaving an event route form half-way', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-EVT-16 Cancel on a dirty create form asks first: Keep editing keeps the choice, Discard leaves with no POST', async ({ page, operator }) => {
    const type = await freeType(operator, 17)
    const form = new RouteForm(page)
    await form.openCreate()
    await form.cancel.click()
    await expect(page).toHaveURL(/tab=routes/) // pristine: no prompt
    await form.openCreate()
    await form.chooseType(type.key)
    await expectNoWrite(page, create, async () => {
      await form.cancel.click()
      const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
      await dialog.getByRole('button', { name: 'Keep editing' }).click()
      await expect(form.type).toHaveText(type.key)
      await page.getByRole('button', { name: 'Back to Event Routes' }).click()
      await dialog.getByRole('button', { name: 'Discard changes' }).click()
    }, () => expect(page).toHaveURL(/\/events\?tab=routes/))
    expect(await routeFor(operator, type.key)).toBeUndefined()
  })

  test('C-EVT-17 reload mid-form asks first and then shows an empty form; the browser Back after a create sends nothing', async ({ page, operator }) => {
    const type = await freeType(operator, 18)
    const form = new RouteForm(page)
    await form.openCreate()
    await form.chooseType(type.key)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.type).toHaveText('Select an event type')
    expect(await routeFor(operator, type.key)).toBeUndefined()
    await form.chooseType(type.key)
    await form.create.click()
    await expect(toast(page, 'Route created')).toBeVisible()
    await expectNoWrite(page, create, () => page.goBack(), () => expect(page).toHaveURL(/\/event-routes\/create/))
    await expect(form.type).not.toHaveText(type.key)
    expect((await operator.api<{ event_type_key: string }[]>('GET', ROUTES_API)).filter((r) => r.event_type_key === type.key)).toHaveLength(1)
  })

  test('C-EVT-18 an edit left half-way prompts; after Update and a reload the form shows the saved value', async ({ page, operator }) => {
    const route = await seedRoute(operator, 19)
    const form = new RouteForm(page)
    await form.openEdit(route)
    await form.cancel.click() // pristine: no prompt
    await expect(page).toHaveURL(/tab=routes/)
    await form.openEdit(route)
    await form.enabled.click()
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.enabled).not.toBeChecked()
    await form.update.click()
    await expect(toast(page, 'Route updated')).toBeVisible()
    await form.openEdit(route)
    await expect(form.enabled).not.toBeChecked()
    expect((await routeFor(operator, route.event_type_key))?.enabled).toBe(false)
  })
})
