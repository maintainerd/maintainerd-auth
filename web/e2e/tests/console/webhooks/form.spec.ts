import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { API, findByUrl, getWebhook, HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT, secretPanel, test, uniqueUrl, WebhookForm } from './webhooks'

// Console › Webhooks › create and edit form (docs/qa/README.md,
// console/webhooks C-WHK-01…). Endpoints are tenant-wide and capped at 50, so
// every test removes what it created (the `hooks` fixture).

test.describe.configure({ timeout: 120_000 })

const CREATE = { method: 'POST', path: API } as const
const update = (id: string) => ({ method: 'PUT', path: `${API}/${id}` }) as const

/** A valid https URL of exactly `n` characters. */
const urlOfLength = (n: number) => {
  const base = uniqueUrl('len')
  return base + '/'.padEnd(n - base.length, 'p')
}

test.describe('create webhook', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WHK-01 A happy path: every field saved as entered; the one-time secret page; the API returns the endpoint', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('create')
    await form.openCreate()
    await form.url.fill(url)
    await form.description.fill('Created by the QA suite ✓')
    await form.subscribeAll.click()
    await form.maxRetries.fill('5')
    await form.timeout.fill('45')
    await form.chooseStatus('Inactive')
    await form.create.click()
    await expect(toast(page, 'Webhook created successfully')).toBeVisible()

    const secret = secretPanel(page)
    await expect(secret.heading).toBeVisible()
    const shown = (await secret.value.innerText()).trim()
    expect(shown.length, 'a signing secret is shown').toBeGreaterThan(20)
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect(created).toMatchObject({ url, description: 'Created by the QA suite ✓', subscribe_all: false, max_retries: 5, timeout_seconds: 45, status: 'inactive' })

    await secret.done.click()
    await expect(page).toHaveURL(new RegExp(`/webhooks/${created.webhook_endpoint_id}$`))
    await expect(page.getByRole('heading', { name: url })).toBeVisible()
  })

  test('C-WHK-02 A the signing secret is shown once: not in the API, the details page, the list or the page after leaving', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('secret')
    await form.openCreate()
    await form.url.fill(url)
    await form.create.click()
    const secret = secretPanel(page)
    await expect(secret.heading).toBeVisible()
    const shown = (await secret.value.innerText()).trim()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)

    for (const path of [`${API}/${created.webhook_endpoint_id}`, `${API}?page=1&limit=50&url=${encodeURIComponent(url)}`]) {
      const text = await (await operator.raw('GET', path)).text()
      expect(text, path).not.toContain(shown)
      expect(text, `${path} has no signing_secret field`).not.toMatch(/signing_secret/)
    }
    await secret.done.click()
    await expect(page.getByRole('heading', { name: url })).toBeVisible()
    expect(await page.evaluate(() => document.body.innerText)).not.toContain(shown)
    await page.goBack()
    expect(await page.evaluate(() => document.body.innerText), 'Back does not bring the secret back').not.toContain(shown)
    await page.goto('/events?tab=webhooks&search=' + encodeURIComponent(url))
    await expect(page.getByRole('row').filter({ hasText: url })).toHaveCount(1)
    expect(await page.evaluate(() => document.body.innerText)).not.toContain(shown)
  })

  test('C-WHK-03 A the secret page copies the secret to the clipboard and says so', async ({ page, context, operator, hooks }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    const form = new WebhookForm(page)
    const url = uniqueUrl('copy')
    await form.openCreate()
    await form.url.fill(url)
    await form.create.click()
    const secret = secretPanel(page)
    const shown = (await secret.value.innerText()).trim()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    await secret.copy.click()
    await expect(toast(page, 'Signing secret copied to clipboard')).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(shown)
  })

  test('C-WHK-04 B required fields empty: one message each, the summary counts them, aria-invalid, no POST', async ({ page }) => {
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.maxRetries.fill('')
    await form.timeout.fill('')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error(form.url)).toHaveText(/required/i)
    await expect(form.error(form.maxRetries)).toBeVisible()
    await expect(form.error(form.timeout)).toBeVisible()
    await expect(form.summary).toContainText(/3 fields need attention/)
    for (const c of [form.url, form.maxRetries, form.timeout]) await expect(c).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-WHK-05 C format rules: not a URL, retries and timeout out of range or fractional, description too long; no POST', async ({ page }) => {
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.url.fill('not a url')
    await form.maxRetries.fill('11')
    await form.timeout.fill('121')
    await form.description.fill('d'.repeat(501))
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error(form.url)).toContainText(/valid URL/i)
    await expect(form.error(form.maxRetries)).toContainText(/10/)
    await expect(form.error(form.timeout)).toContainText(/120/)
    await expect(form.error(form.description)).toContainText(/500/)
    await form.maxRetries.fill('1.5')
    await form.timeout.fill('1.5')
    await expect(form.error(form.maxRetries)).toContainText(/whole|integer/i)
    await expect(form.error(form.timeout)).toContainText(/whole|integer/i)
    await form.maxRetries.fill('-1')
    await form.timeout.fill('0')
    await expect(form.error(form.maxRetries)).toContainText(/0/)
    await expect(form.error(form.timeout)).toContainText(/1/)
  })

  test('C-WHK-06 C a plain http:// URL is refused by the form before any request (the server only accepts https)', async ({ page }) => {
    knownBug('UIX-287', 'the webhook form accepts http:// and private addresses; the server refuses them, so the person learns only after a round trip')
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.url.fill('http://hooks.qa.example/plain')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.error(form.url)).toBeVisible())
    await expect(form.error(form.url)).toContainText(/https/i)
  })

  test('C-WHK-07 C the server refuses http:// and internal addresses: its reason is shown on the URL field, nothing is created', async ({ page, operator }) => {
    const form = new WebhookForm(page)
    await form.openCreate()
    for (const [bad, reason] of [
      ['http://hooks.qa.example/plain', /https/i],
      ['https://169.254.169.254/latest/meta-data', /not allowed|private/i],
      ['https://10.0.0.5/hook', /not allowed|private/i],
    ] as const) {
      await form.url.fill(bad)
      const res = await expectExactlyOneWrite(page, CREATE, () => form.url.press('Enter'), () => expect(form.error(form.url)).toBeVisible())
      expect(res.status(), bad).toBe(400)
      await expect(form.error(form.url), bad).toContainText(reason)
      expect(await findByUrl(operator, bad)).toHaveLength(0)
      await expect(form.create).toBeEnabled()
    }
  })

  test('C-WHK-08 D retries 10 and timeout 120 (the upper limits) are accepted by the form and saved by the server', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('lim')
    await form.openCreate()
    await form.url.fill(url)
    await form.maxRetries.fill('10')
    await form.timeout.fill('120')
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect(created).toMatchObject({ max_retries: 10, timeout_seconds: 120 })
  })

  test('C-WHK-20 D Max retries 0 (never retry) is saved as 0, and a timeout of 1 second as 1', async ({ page, operator, hooks }) => {
    knownBug('PLT-048', 'webhook create mishandles values at its limits: max_retries 0 is stored as 3, timeout_seconds 0 is accepted, and a URL over the column width is a 500')
    const form = new WebhookForm(page)
    const url = uniqueUrl('zero')
    await form.openCreate()
    await form.url.fill(url)
    await form.maxRetries.fill('0')
    await form.timeout.fill('1')
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect(created).toMatchObject({ max_retries: 0, timeout_seconds: 1 })
  })

  test('C-WHK-09 D the server enforces the same limits as the form (crafted requests)', async ({ operator, hooks }) => {
    knownBug('PLT-048', 'webhook create mishandles values at its limits: max_retries 0 is stored as 3, timeout_seconds 0 is accepted, and a URL over the column width is a 500')
    const ok = { url: uniqueUrl('bad'), status: 'active', max_retries: 3, timeout_seconds: 30, subscribe_all: true }
    const bad: Record<string, unknown>[] = [
      { ...ok, max_retries: -1 },
      { ...ok, max_retries: 11 },
      { ...ok, timeout_seconds: 0 },
      { ...ok, timeout_seconds: 121 },
      { ...ok, description: 'd'.repeat(501) },
      { ...ok, status: 'suspended' },
      { ...ok, url: '' },
      { ...ok, url: 'not a url' },
    ]
    for (const body of bad) {
      const res = await operator.raw('POST', API, body)
      if (res.status() === 201) hooks.track((await res.json()).data.webhook_endpoint_id)
      expect(res.status(), JSON.stringify(body).slice(0, 80)).toBe(400)
    }
  })

  test('C-WHK-22 D the server refuses a URL longer than the form allows (2049 characters) with a 400', async ({ operator, hooks }) => {
    knownBug('PLT-048', 'webhook create mishandles values at its limits: max_retries 0 is stored as 3, timeout_seconds 0 is accepted, and a URL over the column width is a 500')
    const res = await operator.raw('POST', API, { url: urlOfLength(2049), status: 'active', max_retries: 3, timeout_seconds: 30, subscribe_all: true })
    if (res.status() === 201) hooks.track((await res.json()).data.webhook_endpoint_id)
    expect(res.status()).toBe(400)
  })

  test('C-WHK-10 D a URL of 2048 characters is saved; 2049 is refused by the form', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.url.fill(urlOfLength(2049))
    await form.url.blur()
    await expect(form.error(form.url)).toContainText(/2048/)
    const url = urlOfLength(2048)
    await form.url.fill(url)
    await expect(form.error(form.url)).toHaveCount(0)
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect(created.url).toHaveLength(2048)
  })

  test('C-WHK-11 D a description of 500 characters is saved; 501 is refused', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.description.fill('d'.repeat(501))
    await form.description.blur()
    await expect(form.error(form.description)).toContainText(/500/)
    const url = uniqueUrl('desc')
    await form.url.fill(url)
    await form.description.fill('d'.repeat(500))
    await expect(form.error(form.description)).toHaveCount(0)
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect(created.description).toHaveLength(500)
  })

  test('C-WHK-21 D a description of 500 Japanese characters (1500 bytes) is saved as typed', async ({ page, operator, hooks }) => {
    knownBug('IAM-040', 'server length limits count bytes, not characters')
    const form = new WebhookForm(page)
    const url = uniqueUrl('jp')
    await form.openCreate()
    await form.url.fill(url)
    await form.description.fill('日'.repeat(500))
    await expect(form.error(form.description)).toHaveCount(0)
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect([...created.description]).toHaveLength(500)
  })

  test('C-WHK-12 D 400 emoji are 400 characters: the form accepts them (it counts UTF-16 units, so it refuses past 250)', async ({ page }) => {
    knownBug('IAM-040', 'length limits are not counted in characters: the form counts UTF-16 units, the server bytes')
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.url.fill(uniqueUrl('emoji'))
    await form.description.fill('😀'.repeat(400))
    await form.description.blur()
    await expect(form.error(form.description)).toHaveCount(0)
  })

  test('C-WHK-13 D leading and trailing spaces around the URL are not stored', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('space')
    await form.openCreate()
    await form.url.fill(`  ${url}  `)
    await form.create.click()
    await expect(page.getByRole('alert').or(secretPanel(page).heading).first()).toBeVisible()
    const created = await findByUrl(operator, url)
    for (const c of created) hooks.track(c.webhook_endpoint_id)
    expect(created.length <= 1).toBe(true)
    const all = await operator.api<{ rows: { url: string; webhook_endpoint_id: string }[] }>('GET', `${API}?page=1&limit=50&url=${encodeURIComponent(url.slice(0, 40))}`)
    for (const r of all.rows) {
      hooks.track(r.webhook_endpoint_id)
      expect(r.url, 'stored without padding').toBe(r.url.trim())
    }
  })

  test('C-WHK-14 E two endpoints may share a URL when the server accepts it; the answer is the same on the form and the API', async ({ page, operator, hooks }) => {
    const first = await hooks.seed()
    const res = await operator.raw('POST', API, { url: first.url, status: 'active', max_retries: 3, timeout_seconds: 30, subscribe_all: true })
    const form = new WebhookForm(page)
    await form.openCreate()
    await form.url.fill(first.url)
    const ui = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(page.getByRole('alert').or(secretPanel(page).heading).first()).toBeVisible())
    expect(ui.status(), 'the form and the API agree on a repeated URL').toBe(res.status())
    for (const w of await findByUrl(operator, first.url)) hooks.track(w.webhook_endpoint_id)
  })

  test('C-WHK-15 F double click Create Webhook sends exactly one POST; one endpoint exists', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('double')
    await form.openCreate()
    await form.url.fill(url)
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(secretPanel(page).heading).toBeVisible())
    const found = await findByUrl(operator, url)
    for (const w of found) hooks.track(w.webhook_endpoint_id)
    expect(found).toHaveLength(1)
  })

  test('C-WHK-16 G a 500 on create: the message is shown, the form keeps its values and is usable, no secret page', async ({ page }) => {
    await page.route(`**${API}`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new WebhookForm(page)
    const url = uniqueUrl('err')
    await form.openCreate()
    await form.url.fill(url)
    await form.description.fill('kept')
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Webhook created successfully')).toHaveCount(0)
    await expect(secretPanel(page).heading).toHaveCount(0)
    await expect(page).toHaveURL(/\/webhooks\/create$/)
    await expect(form.url).toHaveValue(url)
    await expect(form.description).toHaveValue('kept')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'create form after a 500')
  })

  test('C-WHK-17 J reload mid-form asks first, nothing is created; Cancel and Back ask Keep editing or Discard; Back after the secret page sends no POST', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('reload')
    await form.openCreate()
    await form.url.fill(url)
    const prompted = page.waitForEvent('dialog').then(async (d) => {
      expect(d.type()).toBe('beforeunload')
      await d.accept()
    })
    await page.reload()
    await prompted
    await expect(form.url).toHaveValue('')
    expect(await findByUrl(operator, url)).toHaveLength(0)

    await form.url.fill(url)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.url).toHaveValue(url)
    await form.cancel.click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/events\?tab=webhooks/)
    expect(await findByUrl(operator, url)).toHaveLength(0)

    await form.openCreate()
    await form.url.fill(url)
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    for (const w of await findByUrl(operator, url)) hooks.track(w.webhook_endpoint_id)
    await expectNoWrite(page, CREATE, () => page.evaluate(() => history.back()), () => expect(page).not.toHaveURL(/\/webhooks\/create$/))
    expect(await findByUrl(operator, url)).toHaveLength(1)
  })

  test('C-WHK-18 K keyboard only: fill the form with the keys, Enter submits, Tab to the continue button, Enter opens the details', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    const url = uniqueUrl('kbd')
    await form.openCreate()
    await form.url.focus()
    await page.keyboard.type(url)
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.subscribeAll).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.maxRetries).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.timeout).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(form.status).toHaveText('Inactive')
    await expect(form.status).toBeFocused()
    await form.url.press('Enter')
    const secret = secretPanel(page)
    await expect(secret.heading).toBeVisible()
    const [created] = await findByUrl(operator, url)
    hooks.track(created.webhook_endpoint_id)
    expect(created.status).toBe('inactive')
    await secret.done.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`/webhooks/${created.webhook_endpoint_id}$`))
  })

  test('C-WHK-19 K and L axe and raw-key scan: the empty form, with every error, and the secret page', async ({ page, operator, hooks }) => {
    const form = new WebhookForm(page)
    await form.openCreate()
    await expectAccessible(page, '/webhooks/create', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/webhooks/create')
    await form.maxRetries.fill('')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/webhooks/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/webhooks/create with errors')
    const url = uniqueUrl('scan')
    await form.url.fill(url)
    await form.maxRetries.fill('3')
    await form.create.click()
    await expect(secretPanel(page).heading).toBeVisible()
    for (const w of await findByUrl(operator, url)) hooks.track(w.webhook_endpoint_id)
    await expectAccessible(page, 'webhook secret page', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'webhook secret page')
  })
})

test.describe('edit webhook', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WHK-30 A happy path: change every field; no secret page without a rotation; the API shows the edit', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed({ description: 'before' })
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    const next = uniqueUrl('edited')
    await form.url.fill(next)
    await form.description.fill('after')
    await form.maxRetries.fill('7')
    await form.timeout.fill('60')
    await form.chooseStatus('Inactive')
    await form.update.click()
    await expect(toast(page, 'Webhook updated successfully')).toBeVisible()
    await expect(secretPanel(page).heading).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}$`))
    expect(await getWebhook(operator, hook.id)).toMatchObject({ url: next, description: 'after', max_retries: 7, timeout_seconds: 60, status: 'inactive' })
  })

  test('C-WHK-31 A Rotate signing secret: a new secret is shown once and the old one is not returned again', async ({ page, operator, hooks }) => {
    knownBug('PLT-049', 'PUT with rotate_secret answers without a signing_secret, so the console has no new secret to show')
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.rotate.click()
    await form.update.click()
    await expect(toast(page, 'Webhook updated successfully')).toBeVisible()
    const secret = secretPanel(page)
    await expect(secret.heading).toBeVisible()
    const fresh = (await secret.value.innerText()).trim()
    expect(fresh).not.toBe(hook.secret)
    expect(fresh.length).toBeGreaterThan(20)
    const text = await (await operator.raw('GET', `${API}/${hook.id}`)).text()
    expect(text).not.toContain(fresh)
    expect(text).not.toContain(hook.secret)
    await secret.done.click()
    await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}$`))
    expect(await page.evaluate(() => document.body.innerText)).not.toContain(fresh)
  })

  test('C-WHK-32 B edit: empty URL, retries and timeout show their messages; no PUT', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.url.fill('')
    await form.maxRetries.fill('')
    await form.timeout.fill('')
    await expectNoWrite(page, update(hook.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.summary).toContainText(/3 fields need attention/)
  })

  test('C-WHK-33 C D edit: 11 retries, 121 seconds and a 501-character description are refused; boundary values are saved', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.maxRetries.fill('11')
    await form.timeout.fill('121')
    await form.description.fill('d'.repeat(501))
    await expectNoWrite(page, update(hook.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await form.maxRetries.fill('10')
    await form.timeout.fill('120')
    await form.description.fill('d'.repeat(500))
    await form.update.click()
    await expect(toast(page, 'Webhook updated successfully')).toBeVisible()
    expect(await getWebhook(operator, hook.id)).toMatchObject({ max_retries: 10, timeout_seconds: 120 })
  })

  test('C-WHK-34 E editing onto another endpoint\'s URL gives the same answer as creating one', async ({ page, operator, hooks }) => {
    const [a, b] = [await hooks.seed(), await hooks.seed()]
    const api = await operator.raw('PUT', `${API}/${b.id}`, { url: a.url, status: 'active', max_retries: 3, timeout_seconds: 30, subscribe_all: true })
    const form = new WebhookForm(page)
    await form.openEdit(b.id)
    await form.url.fill(a.url)
    const ui = await expectExactlyOneWrite(page, update(b.id), () => form.update.click(), () => expect(page.getByRole('alert').or(toast(page, 'Webhook updated successfully')).first()).toBeVisible())
    expect(ui.status()).toBe(api.status())
  })

  test('C-WHK-35 F double click Update Webhook sends exactly one PUT', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.description.fill('once')
    await expectExactlyOneWrite(page, update(hook.id), () => rapidClick(form.update), () => expect(toast(page, 'Webhook updated successfully')).toBeVisible())
  })

  test('C-WHK-36 F double click Update with Rotate signing secret rotates once: one PUT, one secret', async ({ page, hooks }) => {
    knownBug('PLT-049', 'PUT with rotate_secret answers without a signing_secret, so the console has no new secret to show')
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.rotate.click()
    await expectExactlyOneWrite(page, update(hook.id), () => rapidClick(form.update), () => expect(secretPanel(page).heading).toBeVisible())
  })

  test('C-WHK-37 G a 500 on update: shown, the edit stays in the form; a refused rotation shows no secret page', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    await page.route(`**${API}/${hook.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.description.fill('not saved')
    await form.rotate.click()
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Webhook updated successfully')).toHaveCount(0)
    await expect(secretPanel(page).heading).toHaveCount(0)
    await expect(form.description).toHaveValue('not saved')
    await expect(form.update).toBeEnabled()
  })

  test('C-WHK-38 G an unknown webhook id shows the not-found state on the details and edit pages', async ({ page }) => {
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      for (const path of [`/webhooks/${id}`, `/webhooks/${id}/edit`]) {
        await page.goto(path)
        await expect(page.getByRole('heading', { name: /not found/i }), path).toBeVisible()
        await expectNoRawTranslationKeys(page, path)
      }
    }
  })

  test('C-WHK-39 J Back with an unsaved edit asks first; saving, then reloading shows the saved value; a clean Cancel leaves', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.description.fill('draft')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.description).toHaveValue('draft')
    await form.update.click()
    await expect(toast(page, 'Webhook updated successfully')).toBeVisible()
    await form.openEdit(hook.id)
    await expect(form.description).toHaveValue('draft')
    await expect(page.locator('.Toastify__toast')).toHaveCount(0, { timeout: 20_000 })
    await form.cancel.click()
    await expect(page).toHaveURL(new RegExp(`/webhooks/${hook.id}$|/events`))
  })

  test('C-WHK-40 J a rotation that is turned on and never saved is a dirty form: Back asks first', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.rotate.click()
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
  })

  test('C-WHK-41 K keyboard only: type in the description, Space toggles the rotation switch, Enter in a number field saves', async ({ page, operator, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await form.description.focus()
    await page.keyboard.type('by keyboard')
    await form.rotate.focus()
    await page.keyboard.press('Space')
    await expect(form.rotate).toBeChecked()
    await page.keyboard.press('Space')
    await expect(form.rotate).not.toBeChecked()
    await form.maxRetries.press('Enter')
    await expect(toast(page, 'Webhook updated successfully')).toBeVisible()
    expect((await getWebhook(operator, hook.id)).description).toBe('by keyboard')
  })

  test('C-WHK-42 K and L axe and raw-key scan: the edit form and the discard dialog', async ({ page, hooks }) => {
    const hook = await hooks.seed()
    const form = new WebhookForm(page)
    await form.openEdit(hook.id)
    await expectAccessible(page, '/webhooks/:id/edit', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/webhooks/:id/edit')
    await form.description.fill('dirty')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})
