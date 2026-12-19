import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { api, IDENTITY_API } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { ClientForm, getClientUris, HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT, type ClientApi } from './clients'

// Console › Clients › create (docs/qa/README.md, console/clients C-CLI-01…).

test.describe.configure({ timeout: 90_000 })

const CREATE = { method: 'POST', path: '/api/v1/clients' } as const
const SECRET = /^[A-Za-z0-9_-]{43,}$/

async function findByName(operator: { api<T>(m: 'GET', u: string): Promise<T> }, name: string): Promise<ClientApi[]> {
  const res = await operator.api<{ rows: ClientApi[] }>('GET', `/api/v1/clients?page=1&limit=10&name=${encodeURIComponent(name)}`)
  return res.rows.filter((c) => c.name === name)
}

test.describe('create client', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-01 happy path, traditional web app: saved as entered; the secret is shown once and never again', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-trad')
    await form.fillBasics({ name, displayName: `Traditional ${name}`, type: 'traditional', domain: 'app.example.com' })
    await form.redirect().fill('https://app.example.com/callback')
    await page.getByRole('button', { name: 'Add Redirect URI' }).click()
    await form.redirect(2).fill('https://app.example.com/callback2')
    await form.logout().fill('https://app.example.com/logged-out')
    await form.create.click()

    await expect(toast(page, 'Client created successfully')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Client created' })).toBeVisible()
    const secret = await page.getByText(SECRET).first().textContent()
    expect(secret).toMatch(SECRET)
    const [saved] = await findByName(operator, name)
    expect(saved).toMatchObject({ name, display_name: `Traditional ${name}`, client_type: 'traditional', domain: 'app.example.com', status: 'active' })
    const uris = await getClientUris(operator, saved.client_id)
    expect(uris.filter((u) => u.type === 'redirect_uri').map((u) => u.uri).sort()).toEqual(['https://app.example.com/callback', 'https://app.example.com/callback2'])
    expect(uris.filter((u) => u.type === 'logout_uri').map((u) => u.uri)).toEqual(['https://app.example.com/logged-out'])

    await page.getByRole('button', { name: 'I have stored these credentials' }).click()
    await expect(page).toHaveURL(/\/clients(\?|$)/)
    // Shown once: not in the client record, and not on the Credentials tab.
    expect(JSON.stringify(await operator.api('GET', `/api/v1/clients/${saved.client_id}`))).not.toContain(secret!)
    await page.goto(`/clients/${saved.client_id}?tab=credentials`)
    await expect(page.getByText('Secrets are never retrievable after creation.')).toBeVisible()
    await expect(page.getByText(SECRET)).toHaveCount(0)
  })

  test('C-CLI-02 happy path, single page app: no secret, public client, URIs and web origins saved', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-spa')
    await form.fillBasics({ name, displayName: `Single page ${name}`, type: 'spa' })
    await form.redirect().fill('https://spa.example.com/callback')
    await form.logout().fill('https://spa.example.com/logout')
    await form.origin().fill('https://spa.example.com')
    await form.create.click()
    await expect(toast(page, 'Client created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/clients(\?|$)/)
    await expect(page.getByRole('heading', { name: 'Client created' })).toHaveCount(0)
    const [saved] = await findByName(operator, name)
    expect(saved.client_type).toBe('spa')
    const config = await operator.api<{ token_endpoint_auth_method: string; require_pkce: boolean; grant_types: string[] }>('GET', `/api/v1/clients/${saved.client_id}/config`)
    expect(config).toMatchObject({ token_endpoint_auth_method: 'none', require_pkce: true })
    expect(config.grant_types.sort()).toEqual(['authorization_code', 'refresh_token'])
    const uris = await getClientUris(operator, saved.client_id)
    expect(uris.map((u) => `${u.type} ${u.uri}`).sort()).toEqual([
      'cors_origin_uri https://spa.example.com',
      'logout_uri https://spa.example.com/logout',
      'redirect_uri https://spa.example.com/callback',
    ])
  })

  test('C-CLI-03 happy path, native mobile app: a reverse-domain custom scheme redirect is accepted', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-mob')
    await form.fillBasics({ name, displayName: `Mobile ${name}`, type: 'mobile' })
    await form.redirect().fill('com.example.app:/callback')
    await form.create.click()
    await expect(toast(page, 'Client created successfully')).toBeVisible()
    const [saved] = await findByName(operator, name)
    expect((await getClientUris(operator, saved.client_id)).map((u) => u.uri)).toEqual(['com.example.app:/callback'])
  })

  test('C-CLI-04 happy path, machine to machine: scopes saved, the shown secret mints a token, a wrong one does not', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-m2m')
    await form.fillBasics({ name, displayName: `Machine ${name}`, type: 'm2m' })
    await form.scopes.fill('user:read')
    await form.create.click()
    await expect(toast(page, 'Client created successfully')).toBeVisible()
    const secret = (await page.getByText(SECRET).first().textContent())!
    const [saved] = await findByName(operator, name)
    const config = await operator.api<{ grant_types: string[]; allowed_scopes: string[] }>('GET', `/api/v1/clients/${saved.client_id}/config`)
    expect(config).toMatchObject({ grant_types: ['client_credentials'], allowed_scopes: ['user:read'] })
    const ctx = await api(IDENTITY_API)
    try {
      const form_ = (client_secret: string) => ({ grant_type: 'client_credentials', client_id: saved.identifier, client_secret, scope: 'user:read' })
      expect((await ctx.post('/api/v1/oauth/token', { form: form_(secret) })).status()).toBe(200)
      expect((await ctx.post('/api/v1/oauth/token', { form: form_(`${secret}x`) })).status()).toBeGreaterThanOrEqual(400)
    } finally {
      await ctx.dispose()
    }
  })

  test('C-CLI-05 required fields empty: inline errors, summary, no request', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Name')).toHaveText('Client name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.summary).toContainText('2 fields need attention')
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
    await expect(form.displayName).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-CLI-06 invalid formats: a domain that is not a host, a short display name; no request', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    await form.fillBasics({ name: uniqueName('qa-fmt'), displayName: 'short', domain: 'not a host!' })
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Display Name')).toHaveText('Display name must be at least 8 characters')
    await expect(form.error('Domain')).toHaveText('Domain must be a hostname or an https URL')
    await expect(form.summary).toContainText('2 fields need attention')
  })

  test('C-CLI-07 invalid redirect URIs are refused with their reason, per client type; no request', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    await form.fillBasics({ name: uniqueName('qa-uri'), displayName: 'Redirect URI rules', type: 'spa' })
    const cases: [string, string, 'spa' | 'mobile'][] = [
      ['http://app.example.com/cb', 'Redirect URI must use https (http is only allowed for 127.0.0.1 and [::1])', 'spa'],
      ['https://app.example.com/cb#frag', 'Redirect URI must not contain a fragment', 'spa'],
      ['javascript:alert(1)', 'Redirect URI must not use the javascript: scheme', 'spa'],
      ['https://user:pw@app.example.com/cb', 'Redirect URI must not contain embedded credentials', 'spa'],
      ['com.example.app:/cb', 'Redirect URI scheme "com.example.app" is only allowed for mobile clients', 'spa'],
      ['myapp:/cb', 'A custom scheme must be a reverse-domain name (e.g. com.example.app)', 'mobile'],
    ]
    let type: 'spa' | 'mobile' = 'spa'
    for (const [uri, message, forType] of cases) {
      if (forType !== type) {
        await form.chooseType(forType)
        type = forType
      }
      await form.redirect().fill(uri)
      await expectNoWrite(page, CREATE, () => form.redirect().press('Enter'), () => expect(toast(page, message)).toBeVisible())
    }
    // The field is type=url: a relative path is stopped by the browser itself.
    await form.redirect().fill('/relative/path')
    await expectNoWrite(page, CREATE, () => form.redirect().press('Enter'), () => expect.poll(() => form.redirect().evaluate((el: HTMLInputElement) => el.validity.valid)).toBe(false))
    // Loopback http is the one http a native or browser app may use.
    await form.chooseType('spa')
    await form.redirect().fill('http://127.0.0.1:8123/cb')
    await expect(form.create).toBeEnabled()
  })

  test('C-CLI-08 invalid OAuth settings are refused with their reason; no request', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    await form.fillBasics({ name: uniqueName('qa-set'), displayName: 'OAuth settings rules', type: 'traditional' })
    await form.redirect().fill('https://app.example.com/cb')
    // Refresh lifetime below the access lifetime: the number input's own minimum stops the submit.
    const refresh = page.getByRole('spinbutton', { name: /^Refresh Token Lifetime/ })
    await page.getByRole('spinbutton', { name: /^Access Token Lifetime/ }).fill('3600')
    await refresh.fill('60')
    await expectNoWrite(page, CREATE, () => form.create.click(), () =>
      expect.poll(() => refresh.evaluate((el: HTMLInputElement) => el.validationMessage)).toContain('3600'),
    )
    await refresh.fill('7200')
    // private_key_jwt needs the client's public keys.
    await page.getByRole('combobox', { name: /^Token Endpoint Auth Method/ }).click()
    await page.getByRole('option', { name: 'Private Key JWT' }).click()
    const jwks = page.getByRole('textbox', { name: /^Inline JWK Set/ })
    await expectNoWrite(page, CREATE, () => form.redirect().press('Enter'), () => expect(toast(page, /private_key_jwt verifies the client assertion/)).toBeVisible())
    await jwks.fill('{not json')
    await expectNoWrite(page, CREATE, () => form.redirect().press('Enter'), () => expect(toast(page, 'JWK Set must be valid JSON')).toBeVisible())
    await jwks.fill('{"keys":[{"kty":"RSA","n":"x","e":"AQAB","d":"private"}]}')
    await expectNoWrite(page, CREATE, () => form.redirect().press('Enter'), () => expect(toast(page, /contains the private key component "d"/)).toBeVisible())
  })

  test('C-CLI-09 the console only offers token endpoint auth methods the server accepts', async ({ page, operator }) => {
    knownBug('UIX-228', 'TLS Client Auth and Self-Signed TLS Client Auth are offered, but the server refuses them (400) on save')
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-mtls')
    await form.fillBasics({ name, displayName: 'mTLS auth method', type: 'traditional' })
    await form.redirect().fill('https://app.example.com/cb')
    await page.getByRole('combobox', { name: /^Token Endpoint Auth Method/ }).click()
    const offered = await page.getByRole('option').allTextContents()
    expect(offered).not.toContain('TLS Client Auth')
    expect(offered).not.toContain('Self-Signed TLS Client Auth')
    expect(await findByName(operator, name)).toHaveLength(0)
  })

  test('C-CLI-10 boundaries: name 2/3/50/51, display name 7/8/200/201, domain 2/3/253/254; unicode and whitespace-only', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const check = async (field: 'name' | 'displayName' | 'domain', label: 'Name' | 'Display Name' | 'Domain', cases: [string, string | null][]) => {
      for (const [value, message] of cases) {
        await form[field].fill(value)
        await form[field].blur()
        await expect(form.error(label), `${field} of ${value.length}`).toHaveText(message ? [message] : [])
      }
    }
    await check('name', 'Name', [
      ['ab', 'Client name must be at least 3 characters'],
      ['abc', null],
      ['a'.repeat(50), null],
      ['a'.repeat(51), 'Client name must not exceed 50 characters'],
    ])
    await check('displayName', 'Display Name', [
      ['a'.repeat(7), 'Display name must be at least 8 characters'],
      ['a'.repeat(8), null],
      ['d'.repeat(200), null],
      ['d'.repeat(201), 'Display name must not exceed 200 characters'],
      ['Ünïcødé 客户端 app', null],
    ])
    const host = (n: number) => `${'a'.repeat(n - 4)}.com`
    await check('domain', 'Domain', [
      ['ab', 'Domain must be at least 3 characters'],
      ['abc', null],
      [host(253), null],
      [host(254), 'Domain must not exceed 253 characters'],
      ['', null],
    ])
  })

  test('C-CLI-11 a whitespace-only display name is refused', async ({ page }) => {
    knownBug('TEN-028', 'a display name of eight spaces passes both the form and the server: the client is saved with a blank name')
    const form = new ClientForm(page)
    await form.openCreate()
    await form.fillBasics({ name: uniqueName('qa-blank'), displayName: '        ' })
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Display Name')).toBeVisible())
  })

  test('C-CLI-12 the name field keeps the letters typed: capitals are lower-cased, not dropped; other symbols are dropped', async ({ page }) => {
    knownBug('UIX-223', 'FormSlugField and the client name field strip capital letters before lower-casing, so "Qa-App" gives "a-pp"')
    const form = new ClientForm(page)
    await form.openCreate()
    await form.name.pressSequentially('Qa-App_One')
    await expect(form.name).toHaveValue('qa-app_one')
  })

  test('C-CLI-13 boundaries saved by the server: 3 and 50 character names, 8 and 200 character display names, 253 character domain', async ({ page, operator }) => {
    const form = new ClientForm(page)
    const tag = randomBytes(3).toString('hex').slice(0, 6)
    const cases = [
      { name: `a${tag}`.slice(0, 3), displayName: 'e'.repeat(8), domain: '' },
      { name: `qa-max-${tag}`.padEnd(50, 'z'), displayName: 'd'.repeat(200), domain: `${'a'.repeat(249)}.com` },
    ]
    for (const c of cases) {
      await form.openCreate()
      await form.fillBasics({ name: c.name, displayName: c.displayName, type: 'spa', domain: c.domain })
      await form.redirect().fill('https://spa.example.com/cb')
      await form.create.click()
      await expect(toast(page, 'Client created successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/clients(\?|$)/)
      const [saved] = await findByName(operator, c.name)
      expect(saved.display_name).toBe(c.displayName)
      expect(saved.domain ?? "").toBe(c.domain)
    }
  })

  test('C-CLI-14 the server enforces the same limits as the form (crafted requests)', async ({ operator }) => {
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    const ok = { name: uniqueName('qa-api'), display_name: 'Crafted request client', client_type: 'spa', status: 'active', config }
    const bad: Record<string, unknown>[] = [
      { ...ok, name: 'ab' },
      { ...ok, name: 'a'.repeat(51) },
      { ...ok, display_name: 'a'.repeat(7) },
      { ...ok, display_name: 'a'.repeat(201) },
      { ...ok, client_type: 'desktop' },
      { ...ok, client_type: '' },
      { ...ok, status: 'suspended' },
      { ...ok, domain: 'ab' },
      { ...ok, domain: `${'a'.repeat(250)}.com` },
      { ...ok, domain: 'bad host!' },
      { ...ok, config: undefined },
      { ...ok, config: { ...config, padding: 'x'.repeat(17 * 1024) } },
      { ...ok, config: { ...config, grant_types: ['client_credentials'] } },
      { ...ok, config: { ...config, token_endpoint_auth_method: 'client_secret_basic' } },
    ]
    for (const body of bad) {
      expect((await operator.raw('POST', '/api/v1/clients', body)).status(), JSON.stringify(body).slice(0, 100)).toBe(400)
    }
  })

  test('C-CLI-15 the server refuses a client name outside the lowercase slug the form allows', async ({ operator }) => {
    knownBug('TEN-027', 'the API accepts client names with capitals, spaces and symbols; only the console enforces ^[a-z0-9_-]+$')
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    for (const name of ['Has Space!', 'UPPER-CASE', 'dots.and/slashes']) {
      const res = await operator.raw('POST', '/api/v1/clients', { name: `${name}-${randomBytes(2).toString('hex').slice(0, 4)}`, display_name: 'Crafted name client', client_type: 'spa', status: 'active', config })
      expect(res.status(), name).toBe(400)
    }
  })

  test('C-CLI-16 duplicate name: refused on the field, nothing created', async ({ page, operator }) => {
    knownBug('UIX-224', 'a duplicate name is answered 409 but shown only as a toast: the Name field carries no error')
    const existing = await seedClientNamed(operator)
    const form = new ClientForm(page)
    await form.openCreate()
    await form.fillBasics({ name: existing, displayName: 'Another display name', type: 'spa' })
    await form.redirect().fill('https://spa.example.com/cb')
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(page).toHaveURL(/\/clients\/create$/)
    expect(await findByName(operator, existing)).toHaveLength(1)
  })

  test('C-CLI-17 duplicates: the server answers 409 for a retyped name; display names may repeat', async ({ operator }) => {
    const existing = await seedClientNamed(operator)
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    const body = (name: string, display_name = 'A brand new display name') => ({ name, display_name, client_type: 'spa', status: 'active', config })
    expect((await operator.raw('POST', '/api/v1/clients', body(existing))).status()).toBe(409)
    const first = await findByName(operator, existing)
    expect((await operator.raw('POST', '/api/v1/clients', body(uniqueName('qa-same'), first[0].display_name))).status()).toBe(201)
  })

  test('C-CLI-135 a name differing only by case is the same client: the server refuses it', async ({ operator }) => {
    knownBug('TEN-027', 'the API accepts client names with capitals and treats "QA-X" and "qa-x" as two clients; only the console enforces ^[a-z0-9_-]+$')
    const existing = await seedClientNamed(operator)
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    const res = await operator.raw('POST', '/api/v1/clients', { name: existing.toUpperCase(), display_name: 'Same name other case', client_type: 'spa', status: 'active', config })
    expect([400, 409]).toContain(res.status())
  })

  test('C-CLI-18 double submit: one POST, one client', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-dbl')
    await form.fillBasics({ name, displayName: `Double ${name}`, type: 'traditional' })
    await form.redirect().fill('https://app.example.com/cb')
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'Client created successfully')).toBeVisible())
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-19 server error on create: the message is shown, the form keeps its values', async ({ page, operator }) => {
    await page.route('**/api/v1/clients', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-500')
    await form.fillBasics({ name, displayName: `Failing ${name}`, type: 'spa' })
    await form.redirect().fill('https://spa.example.com/cb')
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /created successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(/\/clients\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.redirect()).toHaveValue('https://spa.example.com/cb')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'create form after a 500')
    expect(await findByName(operator, name)).toHaveLength(0)
  })

  test('C-CLI-20 the client is created but its URIs fail to save: the user is told, and is not left to create a second client', async ({ page, operator }) => {
    await page.route(/\/api\/v1\/clients\/[^/]+\/uris$/, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-uri500')
    await form.fillBasics({ name, displayName: `URIs fail ${name}`, type: 'spa' })
    await form.redirect().fill('https://spa.example.com/cb')
    await form.create.click()
    await expect(toast(page, /Client created, but its URIs were not saved/)).toBeVisible()
    const [saved] = await findByName(operator, name)
    await expect(page).toHaveURL(new RegExp(`/clients/${saved.client_id}/edit$`))
    expect(await getClientUris(operator, saved.client_id)).toEqual([])
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-21 the secret survives a failed URI save: a confidential client shows its credentials with the reason', async ({ page, operator }) => {
    await page.route(/\/api\/v1\/clients\/[^/]+\/uris$/, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-sec500')
    await form.fillBasics({ name, displayName: `Secret kept ${name}`, type: 'traditional' })
    await form.redirect().fill('https://app.example.com/cb')
    await form.create.click()
    await expect(page.getByRole('heading', { name: 'Client created' })).toBeVisible()
    await expect(page.getByText(SECRET).first()).toBeVisible()
    await expect(page.getByText(/The client was created, but its URIs were not saved/)).toBeVisible()
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-22 refresh mid-form: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-reload')
    await form.name.fill(name)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
    expect(await findByName(operator, name)).toHaveLength(0)
  })

  test('C-CLI-23 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-back')
    await form.name.fill(name)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await page.getByRole('button', { name: 'Back to Clients' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/clients(\?|$)/)

    await form.openCreate()
    await form.fillBasics({ name, displayName: `Back ${name}`, type: 'spa' })
    await form.redirect().fill('https://spa.example.com/cb')
    await form.create.click()
    await expect(toast(page, 'Client created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/clients\/create$/))
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-24 keyboard only: fill the basics and submit without a pointer', async ({ page, operator }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-kbd')
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.type(`Keyboard ${name}`)
    await page.keyboard.press('Tab')
    await expect(form.clientType).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await form.redirect().focus()
    await page.keyboard.type('https://spa.example.com/cb')
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Client created successfully')).toBeVisible()
    const [saved] = await findByName(operator, name)
    expect(saved).toMatchObject({ client_type: 'spa', status: 'active' })
  })

  test('C-CLI-25 keyboard only: choosing a client type keeps focus on the field', async ({ page }) => {
    knownBug('UIX-235', 'picking an option in a select with the keyboard drops focus to <body> (the client type select is also re-created when its value changes)')
    const form = new ClientForm(page)
    await form.openCreate()
    await form.clientType.focus()
    await page.keyboard.press('Enter')
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await expect(form.clientType).toHaveText('Traditional Web Application')
    await expect(form.clientType).toBeFocused()
  })

  test('C-CLI-26 axe scan and raw-key check: the form for each client type, then with errors shown', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    for (const type of ['spa', 'traditional', 'mobile', 'm2m'] as const) {
      await form.chooseType(type)
      await expectAccessible(page, `/clients/create (${type})`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `/clients/create (${type})`)
    }
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/clients/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/clients/create with errors')
  })

  test('C-CLI-27 axe scan and raw-key check: the credentials panel shown after creating a confidential client', async ({ page }) => {
    const form = new ClientForm(page)
    await form.openCreate()
    const name = uniqueName('qa-panel')
    await form.fillBasics({ name, displayName: `Panel ${name}`, type: 'traditional' })
    await form.redirect().fill('https://app.example.com/cb')
    await form.create.click()
    await expect(page.getByRole('heading', { name: 'Client created' })).toBeVisible()
    // A toast's progress bar is a paused animation while the window is unfocused: close it before scanning.
    await toast(page, 'Client created successfully').getByRole('button').click()
    await expect(toast(page, 'Client created successfully')).toBeHidden()
    await expectAccessible(page, 'credentials panel', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'credentials panel')
  })
})

/** A client name that exists in this tenant. */
async function seedClientNamed(operator: { api<T>(m: 'POST', u: string, b: unknown): Promise<T> }): Promise<string> {
  const name = uniqueName('qa-exists')
  await operator.api('POST', '/api/v1/clients', {
    name,
    display_name: `Existing ${name}`,
    client_type: 'spa',
    status: 'active',
    config: { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' },
  })
  return name
}
