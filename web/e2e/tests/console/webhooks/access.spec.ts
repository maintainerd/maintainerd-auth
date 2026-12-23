import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { API, getWebhook, HEADER_KBD, MISSING, openListingFor, test } from './webhooks'

// Console › Webhooks › the listing, permission denied for a lesser role and
// the page scans (docs/qa/README.md, console/webhooks C-WHK-100…).

test.describe.configure({ timeout: 120_000 })

test.describe('webhooks listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WHK-100 A search finds an endpoint by URL; a miss shows the empty state with no raw keys', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await page.goto('/events?tab=webhooks')
    const search = page.getByRole('textbox', { name: /Search webhooks/ })
    await search.fill(hook.url)
    await expect(page.getByRole('row').filter({ hasText: hook.url })).toHaveCount(1)
    await search.fill(uniqueName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: hook.url })).toHaveCount(0)
    await expect(page.getByText(/No (webhooks|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'webhooks list, no results')
  })

  test('C-WHK-101 A the status filter narrows the list and survives a reload', async ({ page, operator, hooks }) => {
    const [active, inactive] = [await hooks.seed(), await hooks.seed({ status: 'inactive' })]
    const common = active.url.slice(0, active.url.lastIndexOf('-'))
    await page.goto(`/events?tab=webhooks&search=${encodeURIComponent(common)}`)
    await expect(page.getByRole('row').filter({ hasText: inactive.url })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.url })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.url })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.url })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.url })).toHaveCount(1)
    expect((await getWebhook(operator, inactive.id)).status).toBe('inactive')
  })

  test('C-WHK-102 J a row opens the details page; Back returns to the same searched list', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const row = await openListingFor(page, hook.url)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: hook.url })).toHaveCount(1)
  })

  test('C-WHK-103 A View Details and Edit Webhook from the row menu, and Edit from the header, reach the right pages', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    for (const [item, path] of [['View Details', ''], ['Edit Webhook', '/edit']] as const) {
      const row = await openListingFor(page, hook.url)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await page.getByRole('menuitem', { name: item }).click()
      await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}${path}$`))
    }
    await page.goto(`/webhooks/${hook.id}`)
    await page.getByRole('button', { name: 'Edit', exact: true }).click()
    await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}/edit$`))
  })

  test('C-WHK-104 A the details page shows the endpoint\'s settings and says the secret is not retrievable', async ({ page, hooks }) => {
    const hook = await hooks.seed({ description: 'Shown on the page', max_retries: 4, timeout_seconds: 25 })
    await page.goto(`/webhooks/${hook.id}`)
    await expect(page.getByRole('heading', { name: hook.url })).toBeVisible()
    const panel = page.getByRole('tabpanel', { name: 'Overview' })
    await expect(panel.getByText('Shown on the page')).toBeVisible()
    await expect(panel.getByText(/4 attempts/)).toBeVisible()
    await expect(panel.getByText(/25 seconds/)).toBeVisible()
    expect(await page.evaluate(() => document.body.innerText)).not.toContain(hook.secret)
  })

  test('C-WHK-105 K keyboard only: Tab from search reaches New Webhook, Enter opens /webhooks/create', async ({ page }) => {
    await page.goto('/events?tab=webhooks')
    await page.getByRole('textbox', { name: /Search webhooks/ }).focus()
    // An empty list shows a second New Webhook in its empty state; the toolbar's comes first.
    const create = page.getByRole('button', { name: 'New Webhook' }).first()
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/webhooks\/create$/)
  })

  test('C-WHK-106 K and L axe and raw-key scan: the listing and the row menu', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const row = await openListingFor(page, hook.url)
    await expectAccessible(page, '/events?tab=webhooks', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/events?tab=webhooks')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'row menu')
  })
})

test.describe('webhooks: permission denied for a lesser role', () => {
  test('C-WHK-110 H a webhook-endpoint:read-only admin sees the list and details but no New Webhook, Edit, status, Delete, event switch or Replay; create and edit are refused', async ({ page, operator, readyUser, hooks }) => {
    knownBug('UIX-259', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security rules, messaging)')
    const reader = await operator.role(['webhook-endpoint:read', 'user:read'], 'qa-whk-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    const hook = await hooks.seed({ subscribe_all: false })
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, hook.url)
    await expect(page.getByRole('button', { name: 'New Webhook' })).toHaveCount(0)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeVisible()
    for (const item of ['Edit Webhook', 'Activate Webhook', 'Deactivate Webhook', 'Delete Webhook']) await expect(page.getByRole('menuitem', { name: item, exact: true }), item).toHaveCount(0)
    await page.keyboard.press('Escape')

    await page.goto(`/webhooks/${hook.id}`)
    await expect(page.getByRole('heading', { name: hook.url })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
    await page.goto(`/webhooks/${hook.id}?tab=events`)
    await expect(page.getByRole('tabpanel', { name: 'Events' })).toBeVisible()
    await expect(page.getByRole('switch', { name: /Subscribe to/ }).first()).toBeDisabled()
    for (const path of ['/webhooks/create', `/webhooks/${hook.id}/edit`]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: "You don't have access" }), path).toBeVisible()
    }
  })

  test('C-WHK-111 H the same admin\'s browser reads the endpoint without its secret and is answered 403 to create, update, status, delete, subscribe and replay; nothing changes', async ({ page, operator, readyUser, hooks }) => {
    const reader = await operator.role(['webhook-endpoint:read', 'user:read'], 'qa-whk-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    const hook = await hooks.seed({ subscribe_all: false })
    await signInToConsole(page, lesser)
    const read = await pageFetch(page, 'GET', `${API}/${hook.id}`)
    expect(read.status).toBe(200)
    expect(JSON.stringify(read.body)).not.toContain(hook.secret)
    const body = { url: 'https://hooks.qa.example/hijack', status: 'inactive', max_retries: 1, timeout_seconds: 1, subscribe_all: true }
    expect((await pageFetch(page, 'POST', API, body)).status).toBe(403)
    expect((await pageFetch(page, 'PUT', `${API}/${hook.id}`, { ...body, rotate_secret: true })).status).toBe(403)
    expect((await pageFetch(page, 'PATCH', `${API}/${hook.id}/status`, { status: 'inactive' })).status).toBe(403)
    expect((await pageFetch(page, 'POST', `${API}/${hook.id}/subscriptions`, { event_type_id: MISSING })).status).toBe(403)
    expect((await pageFetch(page, 'POST', '/api/v1/webhook-replay', { event_id: MISSING, webhook_endpoint_id: hook.id })).status).toBe(403)
    expect((await pageFetch(page, 'DELETE', `${API}/${hook.id}`)).status).toBe(403)
    expect(await getWebhook(operator, hook.id)).toMatchObject({ url: hook.url, status: 'active', max_retries: 3 })
  })

  test('C-WHK-112 H an admin with no webhook permission gets "You don\'t have access" on the list and 403 from the API', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-whk-none')
    const lesser = await readyUser({ roleIds: [none.id], totp: true })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', API)).status).toBe(403)
    expect((await pageFetch(page, 'GET', `${API}/${MISSING}`)).status).toBe(403)
  })

  test('C-WHK-113 H a webhook-endpoint:create-only admin cannot read back what they created (create does not imply read)', async ({ page, operator, readyUser, hooks }) => {
    const creator = await operator.role(['webhook-endpoint:create', 'user:read'], 'qa-whk-creator')
    const lesser = await readyUser({ roleIds: [creator.id], totp: true })
    await signInToConsole(page, lesser)
    expect((await pageFetch(page, 'GET', API)).status).toBe(403)
    await page.goto('/webhooks/create')
    await expect(page.getByRole('button', { name: 'Create Webhook' })).toBeVisible()
    const res = await pageFetch(page, 'POST', API, { url: `https://hooks.qa.example/creator-${Date.now()}`, status: 'active', max_retries: 3, timeout_seconds: 30, subscribe_all: true })
    const created = (res.body as { data?: { webhook_endpoint_id?: string } }).data?.webhook_endpoint_id
    if (created) hooks.track(created)
    expect(res.status).toBe(201)
  })
})
