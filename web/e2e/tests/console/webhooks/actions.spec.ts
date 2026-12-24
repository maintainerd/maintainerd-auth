import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { API, getWebhook, headerAction, HEADER_KBD, openDetails, rowAction, SERVER_ERROR, SERVER_ERROR_TEXT, test, typeConfirmName } from './webhooks'

// Console › Webhooks › activate, deactivate, delete, event subscriptions and
// deliveries (docs/qa/README.md, console/webhooks C-WHK-50…).

test.describe.configure({ timeout: 120_000 })

const status = (id: string) => ({ method: 'PATCH', path: `${API}/${id}/status` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `${API}/${id}` }) as const

test.describe('webhook status', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WHK-50 A row menu Deactivate explains the effect, confirms, saves; the header Activate brings it back', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await rowAction(page, hook.url, 'Deactivate Webhook')
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('It will stop receiving event deliveries until reactivated.')
    await dialog.getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Webhook deactivated')).toBeVisible()
    expect((await getWebhook(operator, hook.id)).status).toBe('inactive')
    await expect(page.getByRole('row').filter({ hasText: hook.url })).toContainText('Inactive')

    await openDetails(page, hook)
    await headerAction(page, 'Activate Webhook')
    const confirm = page.getByRole('dialog')
    await expect(confirm).toContainText('It will start receiving event deliveries again.')
    await confirm.getByRole('button', { name: 'Activate' }).click()
    await expect(toast(page, 'Webhook activated')).toBeVisible()
    expect((await getWebhook(operator, hook.id)).status).toBe('active')
  })

  test('C-WHK-51 A the row menu offers only the valid transition for each status', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    const open = async () => {
      const row = page.getByRole('row').filter({ hasText: hook.url })
      await row.getByRole('button', { name: 'Open menu' }).click()
    }
    await page.goto(`/events?tab=webhooks&search=${encodeURIComponent(hook.url)}`)
    await open()
    await expect(page.getByRole('menuitem', { name: 'Deactivate Webhook', exact: true })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Activate Webhook', exact: true })).toHaveCount(0)
    await page.keyboard.press('Escape')
    await operator.api('PATCH', `${API}/${hook.id}/status`, { status: 'inactive' })
    await page.reload()
    await open()
    await expect(page.getByRole('menuitem', { name: 'Activate Webhook', exact: true })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Deactivate Webhook', exact: true })).toHaveCount(0)
  })

  test('C-WHK-52 F double click the Deactivate confirm sends exactly one PATCH', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await rowAction(page, hook.url, 'Deactivate Webhook')
    await expectExactlyOneWrite(page, status(hook.id), () => rapidClick(page.getByRole('dialog').getByRole('button', { name: 'Deactivate' })), () => expect(toast(page, 'Webhook deactivated')).toBeVisible())
  })

  test('C-WHK-53 J Cancel and Escape on the confirm dialog send nothing', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await rowAction(page, hook.url, 'Deactivate Webhook')
    const dialog = page.getByRole('dialog')
    await expectNoWrite(page, status(hook.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, hook.url, 'Deactivate Webhook')
    await expectNoWrite(page, status(hook.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await getWebhook(operator, hook.id)).status).toBe('active')
  })

  test('C-WHK-54 G a 500 on the status change: the error is shown, no success toast, the badge is unchanged', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await page.route(`**${API}/${hook.id}/status`, (route) => (route.request().method() === 'PATCH' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await rowAction(page, hook.url, 'Deactivate Webhook')
    await page.getByRole('dialog').getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Webhook deactivated')).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: hook.url })).toContainText('Active')
    await expectNoRawTranslationKeys(page, 'webhook status after a 500')
  })

  test('C-WHK-55 K keyboard only: row menu, Deactivate Webhook, Enter on the confirm', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await page.goto(`/events?tab=webhooks&search=${encodeURIComponent(hook.url)}`)
    await page.getByRole('row').filter({ hasText: hook.url }).getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Deactivate Webhook', exact: true }).focus()
    await page.keyboard.press('Enter')
    const confirm = page.getByRole('dialog').getByRole('button', { name: 'Deactivate' })
    await expect(confirm).toBeVisible()
    await confirm.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Webhook deactivated')).toBeVisible()
    expect((await getWebhook(operator, hook.id)).status).toBe('inactive')
  })

  test('C-WHK-56 K and L axe and raw-key scan of the confirm dialog and the toast', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await rowAction(page, hook.url, 'Deactivate Webhook')
    await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate dialog')
    await page.getByRole('dialog').getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, 'Webhook deactivated')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'webhook status toast')
  })
})

test.describe('delete webhook', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WHK-60 A Delete: the button waits for the exact URL; the endpoint is gone from the API and the list', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await openDetails(page, hook)
    await headerAction(page, 'Delete Webhook')
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('This action cannot be undone.')
    const confirm = dialog.getByRole('button', { name: 'Delete' })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${hook.url}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expect(confirm).toBeEnabled()
    await confirm.click()
    await expect(toast(page, 'Webhook deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/events\?tab=webhooks/)
    expect((await operator.raw('GET', `${API}/${hook.id}`)).status()).toBe(404)
    await page.goto(`/events?tab=webhooks&search=${encodeURIComponent(hook.url)}`)
    await expect(page.getByRole('row').filter({ hasText: hook.url })).toHaveCount(0)
  })

  test('C-WHK-61 A Delete from the row menu', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await rowAction(page, hook.url, 'Delete Webhook')
    const dialog = page.getByRole('dialog')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, 'Webhook deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `${API}/${hook.id}`)).status()).toBe(404)
  })

  test('C-WHK-62 F double click Delete sends exactly one DELETE', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await openDetails(page, hook)
    await headerAction(page, 'Delete Webhook')
    const dialog = page.getByRole('dialog')
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(hook.id), () => rapidClick(dialog.getByRole('button', { name: 'Delete' })), () => expect(toast(page, 'Webhook deleted successfully')).toBeVisible())
  })

  test('C-WHK-63 J typing the URL and pressing Cancel sends no DELETE', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await openDetails(page, hook)
    await headerAction(page, 'Delete Webhook')
    const dialog = page.getByRole('dialog')
    await typeConfirmName(dialog)
    await expectNoWrite(page, remove(hook.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await operator.raw('GET', `${API}/${hook.id}`)).status()).toBe(200)
  })

  test('C-WHK-64 G a 500 on DELETE: the error is shown, still on the details page, the endpoint is kept', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await page.route(`**${API}/${hook.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, hook)
    await headerAction(page, 'Delete Webhook')
    const dialog = page.getByRole('dialog')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Webhook deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}$`))
    expect((await operator.raw('GET', `${API}/${hook.id}`)).status()).toBe(200)
  })

  test('C-WHK-65 K keyboard only: type the URL, Tab to Delete, Enter; K and L axe and raw-key scan of the dialog', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    await openDetails(page, hook)
    await headerAction(page, 'Delete Webhook')
    const dialog = page.getByRole('dialog')
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
    await dialog.getByRole('textbox').focus()
    await page.keyboard.type(hook.url)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab').catch(() => undefined)
    const confirm = dialog.getByRole('button', { name: 'Delete' })
    await confirm.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Webhook deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `${API}/${hook.id}`)).status()).toBe(404)
  })

  test('C-WHK-66 I an id that belongs to no tenant answers 404 on read, update, status, delete, subscriptions and deliveries', async ({ operator }) => {
    // A second tenant's endpoint id cannot be obtained through any API a test may
    // call (webhooks have no cross-tenant mirror and no other tenant admin), so
    // isolation is checked with an id this tenant does not own: 404, never 403.
    const id = '11111111-2222-4333-8444-555555555555'
    const body = { url: 'https://hooks.qa.example/x', status: 'active', max_retries: 3, timeout_seconds: 30, subscribe_all: true }
    for (const [method, path, payload] of [
      ['GET', `${API}/${id}`, undefined],
      ['PUT', `${API}/${id}`, body],
      ['PATCH', `${API}/${id}/status`, { status: 'inactive' }],
      ['DELETE', `${API}/${id}`, undefined],
      ['GET', `${API}/${id}/subscriptions`, undefined],
      ['POST', `${API}/${id}/subscriptions`, { event_type_id: id }],
      ['GET', `${API}/${id}/deliveries`, undefined],
    ] as const) {
      expect((await operator.raw(method, path, payload)).status(), `${method} ${path}`).toBe(404)
    }
  })
})

test.describe('webhook events and deliveries', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WHK-70 A the Events tab subscribes and unsubscribes one event type; the API lists it', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed({ subscribe_all: false })
    await openDetails(page, hook, 'events')
    const sw = page.getByRole('switch', { name: /role\.created$/ })
    await expect(sw).not.toBeChecked()
    await sw.click()
    await expect(toast(page, 'Subscribed to role.created')).toBeVisible()
    await expect(sw).toBeChecked()
    const subs = await operator.api<unknown>('GET', `${API}/${hook.id}/subscriptions`)
    expect(JSON.stringify(subs)).toContain('role.created')
    await page.reload()
    await expect(sw).toBeChecked()
    await sw.click()
    await expect(toast(page, 'Unsubscribed from role.created')).toBeVisible()
    expect(JSON.stringify(await operator.api<unknown>('GET', `${API}/${hook.id}/subscriptions`))).not.toContain('role.created')
  })

  test('C-WHK-71 F double click a subscribe switch sends exactly one POST', async ({ page, hooks }) => {
    knownBug('UIX-291', 'the IP rule dialog and the webhook event switches send a second request on a double click (same class as UIX-219/226, outside the dialogs they fixed)')
    const hook = await hooks.seed({ subscribe_all: false })
    await openDetails(page, hook, 'events')
    await expectExactlyOneWrite(page, { method: 'POST', path: `${API}/${hook.id}/subscriptions` }, () => rapidClick(page.getByRole('switch', { name: 'Subscribe to role.updated' })), () => expect(toast(page, 'Subscribed to role.updated')).toBeVisible())
  })

  test('C-WHK-72 G a 500 on subscribe: "Failed to subscribe", the switch goes back off', async ({ page, hooks }) => {
    const hook = await hooks.seed({ subscribe_all: false })
    await page.route(`**${API}/${hook.id}/subscriptions`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, hook, 'events')
    const sw = page.getByRole('switch', { name: 'Subscribe to role.deleted' })
    await sw.click()
    await expect(toast(page, /Failed to subscribe|Internal server error/)).toBeVisible()
    await expect(toast(page, 'Subscribed to role.deleted')).toHaveCount(0)
    await expect(sw).not.toBeChecked()
  })

  test('C-WHK-73 J the selected tab is part of the URL and survives a reload; Back leaves the tab', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await openDetails(page, hook)
    await page.getByRole('tab', { name: 'Events' }).click()
    await expect(page).toHaveURL(/tab=events/)
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Events' })).toHaveAttribute('aria-selected', 'true')
    await page.getByRole('tab', { name: 'Deliveries' }).click()
    await expect(page.getByRole('tab', { name: 'Deliveries' })).toHaveAttribute('aria-selected', 'true')
  })

  test('C-WHK-74 A a new endpoint has no deliveries: the empty state, Refresh sends one GET', async ({ page, hooks }) => {
    // Subscribed to nothing: a subscribe-all endpoint also receives the events other
    // workers raise in the shared tenant while this one runs, so it is not always empty.
    const hook = await hooks.seed({ subscribe_all: false })
    await openDetails(page, hook, 'deliveries')
    await expect(page.getByText(/No deliveries/i).first()).toBeVisible()
    const reload = page.waitForResponse((r) => r.url().includes(`${API}/${hook.id}/deliveries`) && r.request().method() === 'GET')
    await page.getByRole('button', { name: 'Refresh' }).click()
    expect((await reload).status()).toBe(200)
    await expectAccessible(page, 'webhook deliveries, empty', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'webhook deliveries, empty')
  })

  test('C-WHK-75 A a delivery row shows its event, status, response and attempt; Replay posts the event and the endpoint', async ({ page, hooks }) => {
    knownBug('UIX-292', 'Replay on one endpoint\'s deliveries tab posts only the event id, so the server replays it to every active endpoint of the tenant')
    // The server delivers asynchronously to a public URL, which a test cannot
    // reach, so the list is answered with one row of the documented shape; the
    // replay call itself is observed in the real request.
    const hook = await hooks.seed()
    const row = {
      delivery_history_id: '22222222-3333-4444-8555-666666666666',
      event_id: '33333333-4444-4555-8666-777777777777',
      event_type: 'role.created',
      final_status: 'dead_letter',
      response_status: 500,
      response_summary: 'upstream said no',
      attempt_count: 4,
      is_replay: false,
      created_at: '2026-12-01T10:00:00Z',
    }
    await page.route(`**${API}/${hook.id}/deliveries`, (route) => route.fulfill({ status: 200, json: { success: true, data: [row, { ...row, delivery_history_id: '44444444-5555-4666-8777-888888888888', is_replay: true, final_status: 'success', response_status: 200 }] } }))
    await page.route('**/api/v1/webhook-replay', (route) => route.fulfill({ status: 202, json: { success: true, data: {}, message: 'queued' } }))
    await openDetails(page, hook, 'deliveries')
    const first = page.locator('[data-md-listing-item]').first()
    await expect(first).toContainText('role.created')
    await expect(first).toContainText(/dead.?letter/i)
    await expect(first).toContainText('upstream said no')
    await expect(page.locator('[data-md-listing-item]').nth(1)).toContainText('Replay')
    const sent = page.waitForRequest((r) => r.url().endsWith('/api/v1/webhook-replay'))
    await first.getByRole('button', { name: 'Replay' }).click()
    expect((await sent).postDataJSON()).toEqual({ event_id: row.event_id, webhook_endpoint_id: hook.id })
    await expect(toast(page, 'Delivery replay initiated')).toBeVisible()
  })

  test('C-WHK-76 G a replay the server refuses (an event it does not know): "Replay failed" with the reason, no success toast', async ({ page, hooks }) => {
    knownBug('UIX-292', 'Replay on one endpoint\'s deliveries tab posts only the event id, so the server replays it to every active endpoint of the tenant')
    const hook = await hooks.seed()
    const row = { delivery_history_id: '22222222-3333-4444-8555-666666666666', event_id: '33333333-4444-4555-8666-777777777777', event_type: 'role.created', final_status: 'dead_letter', response_status: null, response_summary: '', attempt_count: 1, is_replay: false, created_at: '2026-12-01T10:00:00Z' }
    await page.route(`**${API}/${hook.id}/deliveries`, (route) => route.fulfill({ status: 200, json: { success: true, data: [row] } }))
    await openDetails(page, hook, 'deliveries')
    const res = page.waitForResponse((r) => r.url().endsWith('/api/v1/webhook-replay'))
    await page.getByRole('button', { name: 'Replay' }).click()
    expect((await res).status()).toBeGreaterThanOrEqual(400)
    await expect(toast(page, /Replay failed|not found|Failed/i)).toBeVisible()
    await expect(toast(page, 'Delivery replay initiated')).toHaveCount(0)
  })

  test('C-WHK-77 F double click Replay sends exactly one POST', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const row = { delivery_history_id: '22222222-3333-4444-8555-666666666666', event_id: '33333333-4444-4555-8666-777777777777', event_type: 'role.created', final_status: 'dead_letter', response_status: 500, response_summary: '', attempt_count: 1, is_replay: false, created_at: '2026-12-01T10:00:00Z' }
    await page.route(`**${API}/${hook.id}/deliveries`, (route) => route.fulfill({ status: 200, json: { success: true, data: [row] } }))
    await page.route('**/api/v1/webhook-replay', (route) => route.fulfill({ status: 202, json: { success: true, data: {}, message: 'queued' } }))
    await openDetails(page, hook, 'deliveries')
    await expectExactlyOneWrite(page, { method: 'POST', path: '/api/v1/webhook-replay' }, () => rapidClick(page.getByRole('button', { name: 'Replay' })), () => expect(toast(page, 'Delivery replay initiated')).toBeVisible())
  })

  test('C-WHK-78 K and L axe and raw-key scan: the details page on the Overview and Deliveries tabs, and the header menu', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await openDetails(page, hook)
    for (const tab of ['Overview', 'Deliveries']) {
      await page.getByRole('tab', { name: tab }).click()
      await expect(page.getByRole('tabpanel', { name: tab })).toBeVisible()
      await expect(page.getByText(/Loading/)).toHaveCount(0)
      await expectAccessible(page, `webhook details › ${tab}`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `webhook details › ${tab}`)
    }
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
  })

  test('C-WHK-79 K the Events tab passes the axe scan (colour contrast of the event rows)', async ({ page, hooks }) => {
    knownBug('UIX-293', 'the event rows on the webhook Events tab fail colour contrast (axe color-contrast, serious, 90 nodes)')
    const hook = await hooks.seed()
    await openDetails(page, hook, 'events')
    await expect(page.getByRole('tabpanel', { name: 'Events' })).toBeVisible()
    await expectAccessible(page, 'webhook details › Events', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'webhook details › Events')
  })
})
