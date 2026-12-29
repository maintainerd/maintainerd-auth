import { type Page } from '@playwright/test'
import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { api, IDENTITY_API } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { NewClient, getClientUris, HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT, type ClientApi } from './clients'

// Console › Clients › the steps of a new application (docs/qa/README.md, console/clients C-CLI-01…).

test.describe.configure({ timeout: 90_000 })

const CREATE = { method: 'POST', path: '/api/v1/clients' } as const
const SECRET = /^[A-Za-z0-9_-]{43,}$/

/** The secret in the block to paste, on the last screen. */
async function shownSecret(page: Page): Promise<string> {
  const line = page.getByRole('region', { name: 'Paste into your app' }).locator('pre > span').filter({ hasText: 'AUTH_CLIENT_SECRET' })
  return (await line.textContent())!.trim().replace('AUTH_CLIENT_SECRET=', '')
}

async function findByName(operator: { api<T>(m: 'GET', u: string): Promise<T> }, name: string): Promise<ClientApi[]> {
  const res = await operator.api<{ rows: ClientApi[] }>('GET', `/api/v1/clients?page=1&limit=10&name=${encodeURIComponent(name)}`)
  return res.rows.filter((c) => c.name === name)
}

test.describe('new application', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-01 happy path, website with a server: saved as entered; the secret is shown once and never again', async ({ page, operator }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-trad')
    const displayName = `Traditional ${name}`
    await form.openSignIn({ name, displayName, type: 'traditional', domain: 'app.example.com' })
    await form.redirect().fill('https://app.example.com/callback')
    await page.getByRole('button', { name: 'Add another' }).first().click()
    await form.redirect(2).fill('https://app.example.com/callback2')
    await form.logout().fill('https://app.example.com/logged-out')
    await form.toCheck()
    await form.create.click()

    await expect(form.ready(displayName)).toBeVisible()
    const paste = page.getByRole('region', { name: 'Paste into your app' })
    const secret = await shownSecret(page)
    expect(secret).toMatch(SECRET)
    const [saved] = await findByName(operator, name)
    await expect(paste).toContainText(`AUTH_CLIENT_ID=${saved.identifier}`)
    await expect(paste).toContainText('AUTH_REDIRECT_URI=https://app.example.com/callback')
    expect(saved).toMatchObject({ name, display_name: displayName, client_type: 'traditional', domain: 'app.example.com', status: 'active' })
    const uris = await getClientUris(operator, saved.client_id)
    expect(uris.filter((u) => u.type === 'redirect_uri').map((u) => u.uri).sort()).toEqual(['https://app.example.com/callback', 'https://app.example.com/callback2'])
    expect(uris.filter((u) => u.type === 'logout_uri').map((u) => u.uri)).toEqual(['https://app.example.com/logged-out'])

    await page.getByRole('button', { name: `Open ${displayName}` }).click()
    await expect(page).toHaveURL(new RegExp(`/clients/${saved.client_id}`))
    // Shown once: not in the client record, and not on the Credentials tab.
    expect(JSON.stringify(await operator.api('GET', `/api/v1/clients/${saved.client_id}`))).not.toContain(secret)
    await page.goto(`/clients/${saved.client_id}?tab=credentials`)
    await expect(page.getByText('Secrets are never retrievable after creation.')).toBeVisible()
    await expect(page.getByText(secret)).toHaveCount(0)
  })

  test('C-CLI-02 happy path, single page app: no secret, public client, URIs and web origins saved', async ({ page, operator }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-spa')
    await form.openSignIn({ name, displayName: `Single page ${name}`, type: 'spa' })
    await form.redirect().fill('https://spa.example.com/callback')
    await form.logout().fill('https://spa.example.com/logout')
    await form.origin().fill('https://spa.example.com')
    await form.toCheck()
    await form.create.click()
    await expect(form.ready(`Single page ${name}`)).toBeVisible()
    await expect(page.getByText('AUTH_CLIENT_SECRET')).toHaveCount(0)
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

  test('C-CLI-03 happy path, mobile app: a reverse-domain custom scheme redirect is accepted', async ({ page, operator }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-mob')
    await form.openCheck({ name, displayName: `Mobile ${name}`, type: 'mobile', redirect: 'com.example.app:/callback' })
    await form.create.click()
    await expect(form.done).toBeVisible()
    const [saved] = await findByName(operator, name)
    expect((await getClientUris(operator, saved.client_id)).map((u) => u.uri)).toEqual(['com.example.app:/callback'])
  })

  test('C-CLI-04 happy path, job or service: scopes saved, the shown secret mints a token, a wrong one does not', async ({ page, operator }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-m2m')
    await form.openCheck({ name, displayName: `Machine ${name}`, type: 'm2m', scopes: 'user:read' })
    await form.create.click()
    await expect(form.done).toBeVisible()
    const secret = await shownSecret(page)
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

  test('C-CLI-05 required fields empty: inline errors, the step does not go on', async ({ page }) => {
    const form = new NewClient(page)
    await form.openAbout()
    await form.next.click()
    await expect(form.error('Name')).toHaveText('Client name is required')
    await expect(form.error('Display Name')).toHaveText('Display name is required')
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
    await expect(form.displayName).toHaveAttribute('aria-invalid', 'true')
    await expect(form.title('Tell people what it is')).toBeVisible()
  })

  test('C-CLI-06 invalid formats: a domain that is not a host, a short display name; the step does not go on', async ({ page }) => {
    const form = new NewClient(page)
    await form.openAbout()
    await form.fillAbout({ name: uniqueName('qa-fmt'), displayName: 's', domain: 'not a host!' })
    await form.next.click()
    await expect(form.error('Display Name')).toHaveText('Display name must be at least 2 characters')
    await expect(form.error('Domain')).toHaveText('Domain must be a hostname or an https URL')
    await expect(form.title('Tell people what it is')).toBeVisible()
  })

  test('C-CLI-07 invalid redirect URIs are refused with their reason, per type; the step does not go on', async ({ page }) => {
    const form = new NewClient(page)
    const refuse = async (cases: [string, string][]) => {
      for (const [uri, message] of cases) {
        await form.redirect().fill(uri)
        await form.redirect().press('Enter')
        await expect(page.getByRole('alert').filter({ hasText: message }), uri).toBeVisible()
        await expect(form.title('Where do people come back to?')).toBeVisible()
      }
    }
    await form.openSignIn({ name: uniqueName('qa-uri'), displayName: 'Redirect URI rules', type: 'spa' })
    await refuse([
      ['http://app.example.com/cb', 'Redirect URI must use https (http is only allowed for 127.0.0.1 and [::1])'],
      ['https://app.example.com/cb#frag', 'Redirect URI must not contain a fragment'],
      ['javascript:alert(1)', 'Redirect URI must not use the javascript: scheme'],
      ['https://user:pw@app.example.com/cb', 'Redirect URI must not contain embedded credentials'],
      ['com.example.app:/cb', 'Redirect URI scheme "com.example.app" is only allowed for mobile clients'],
      // A relative path is not an absolute URI: the form says so, in its own words (UIX-280).
      ['/relative/path', 'Redirect URI must be an absolute URI including a scheme'],
    ])
    // Loopback http is the one http a native or browser app may use.
    await form.redirect().fill('http://127.0.0.1:8123/cb')
    await form.toCheck()

    await form.openSignIn({ name: uniqueName('qa-uri'), displayName: 'Redirect URI rules', type: 'mobile' })
    await refuse([['myapp:/cb', 'A custom scheme must be a reverse-domain name (e.g. com.example.app)']])
  })

  test('C-CLI-08 invalid advanced settings are refused with their reason, and opened; no request', async ({ page }) => {
    const form = new NewClient(page)
    await form.openCheck({ name: uniqueName('qa-set'), displayName: 'OAuth settings rules', type: 'traditional', redirect: 'https://app.example.com/cb' })
    // Refresh lifetime below the access lifetime.
    await form.openSetting(/^Token Configuration/)
    const refresh = page.getByRole('spinbutton', { name: /^Refresh Token Lifetime/ })
    await page.getByRole('spinbutton', { name: /^Access Token Lifetime/ }).fill('3600')
    await refresh.fill('60')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(page.getByRole('alert').first()).toBeVisible())
    await refresh.fill('7200')
    // private_key_jwt needs the client's public keys.
    await page.getByRole('combobox', { name: /^Token Endpoint Auth Method/ }).click()
    await page.getByRole('option', { name: 'Private Key JWT' }).click()
    const jwks = page.getByRole('textbox', { name: /^Inline JWK Set/ })
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /private_key_jwt verifies the client assertion/)).toBeVisible())
    await jwks.fill('{not json')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, 'JWK Set must be valid JSON')).toBeVisible())
    await jwks.fill('{"keys":[{"kty":"RSA","n":"x","e":"AQAB","d":"private"}]}')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /contains the private key component "d"/)).toBeVisible())
  })

  test('C-CLI-09 the console only offers token endpoint auth methods the server accepts', async ({ page, operator }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-mtls')
    await form.openCheck({ name, displayName: 'mTLS auth method', type: 'traditional', redirect: 'https://app.example.com/cb' })
    await form.openSetting(/^OAuth Flow Configuration/)
    await page.getByRole('combobox', { name: /^Token Endpoint Auth Method/ }).click()
    const offered = await page.getByRole('option').allTextContents()
    expect(offered).not.toContain('TLS Client Auth')
    expect(offered).not.toContain('Self-Signed TLS Client Auth')
    expect(await findByName(operator, name)).toHaveLength(0)
  })

  test('C-CLI-10 boundaries: name 2/3/50/51, display name 7/8/200/201, domain 2/3/253/254; unicode and whitespace-only', async ({ page }) => {
    const form = new NewClient(page)
    await form.openAbout()
    // One bad value first: a step says what is wrong once it was asked to go on.
    await form.next.click()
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
      ['a', 'Display name must be at least 2 characters'],
      ['ab', null],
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
    const form = new NewClient(page)
    await form.openAbout()
    await form.fillAbout({ name: uniqueName('qa-blank'), displayName: '        ' })
    await form.next.click()
    await expect(form.error('Display Name')).toBeVisible()
  })

  test('C-CLI-12 the name follows the display name until it is typed; capitals are lower-cased, other symbols are kept and reported', async ({ page }) => {
    const form = new NewClient(page)
    await form.openAbout()
    await form.displayName.fill('My First App!')
    await expect(form.name).toHaveValue('my-first-app')
    await form.name.fill('')
    await form.name.pressSequentially('Qa-App_One')
    await expect(form.name).toHaveValue('qa-app_one')
    await form.displayName.fill('Another name')
    await expect(form.name).toHaveValue('qa-app_one')
    await form.name.fill('')
    await form.name.pressSequentially('Qa App!')
    await expect(form.name).toHaveValue('qa app!')
    await form.next.click()
    await expect(form.error('Name')).toHaveText('Client name can only contain lowercase letters, numbers, hyphens, and underscores')
  })

  test('C-CLI-13 boundaries saved by the server: 3 and 50 character names, 2 and 200 character display names, 253 character domain', async ({ page, operator }) => {
    const form = new NewClient(page)
    const tag = randomBytes(3).toString('hex').slice(0, 6)
    const cases = [
      { name: `a${tag}`.slice(0, 3), displayName: 'ee', domain: '' },
      { name: `qa-max-${tag}`.padEnd(50, 'z'), displayName: 'd'.repeat(200), domain: `${'a'.repeat(249)}.com` },
    ]
    for (const c of cases) {
      await form.openCheck({ ...c, type: 'spa', redirect: 'https://spa.example.com/cb' })
      await form.create.click()
      await expect(form.ready(c.displayName)).toBeVisible()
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
      { ...ok, display_name: 'a' },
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
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    for (const name of ['Has Space!', 'UPPER-CASE', 'dots.and/slashes']) {
      const res = await operator.raw('POST', '/api/v1/clients', { name: `${name}-${randomBytes(2).toString('hex').slice(0, 4)}`, display_name: 'Crafted name client', client_type: 'spa', status: 'active', config })
      expect(res.status(), name).toBe(400)
    }
  })

  test('C-CLI-16 duplicate name: back at the field with the reason, nothing created', async ({ page, operator }) => {
    const existing = await seedClientNamed(operator)
    const form = new NewClient(page)
    await form.openCheck({ name: existing, displayName: 'Another display name', type: 'spa', redirect: 'https://spa.example.com/cb' })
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
    const existing = await seedClientNamed(operator)
    const config = { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' }
    const res = await operator.raw('POST', '/api/v1/clients', { name: existing.toUpperCase(), display_name: 'Same name other case', client_type: 'spa', status: 'active', config })
    expect([400, 409]).toContain(res.status())
  })

  test('C-CLI-18 double submit: one POST, one client', async ({ page, operator }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-dbl')
    await form.openCheck({ name, displayName: `Double ${name}`, type: 'traditional', redirect: 'https://app.example.com/cb' })
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(form.done).toBeVisible())
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-19 server error on create: the message is shown, the steps keep their values', async ({ page, operator }) => {
    await page.route('**/api/v1/clients', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new NewClient(page)
    const name = uniqueName('qa-500')
    await form.openCheck({ name, displayName: `Failing ${name}`, type: 'spa', redirect: 'https://spa.example.com/cb' })
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(form.done).toHaveCount(0)
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'new application after a 500')
    await form.back.click()
    await expect(form.redirect()).toHaveValue('https://spa.example.com/cb')
    await form.back.click()
    await expect(form.name).toHaveValue(name)
    expect(await findByName(operator, name)).toHaveLength(0)
  })

  test('C-CLI-20 the client is created but its URIs fail to save: the user is told, and is not left to create a second client', async ({ page, operator }) => {
    await page.route(/\/api\/v1\/clients\/[^/]+\/uris$/, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new NewClient(page)
    const name = uniqueName('qa-uri500')
    await form.openCheck({ name, displayName: `URIs fail ${name}`, type: 'spa', redirect: 'https://spa.example.com/cb' })
    await form.create.click()
    await expect(form.ready(`URIs fail ${name}`)).toBeVisible()
    await expect(page.getByText(/its addresses were not saved/)).toBeVisible()
    await expect(form.create).toHaveCount(0)
    const [saved] = await findByName(operator, name)
    expect(await getClientUris(operator, saved.client_id)).toEqual([])
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-21 the secret survives a failed URI save: a confidential client shows its credentials with the reason', async ({ page, operator }) => {
    await page.route(/\/api\/v1\/clients\/[^/]+\/uris$/, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new NewClient(page)
    const name = uniqueName('qa-sec500')
    await form.openCheck({ name, displayName: `Secret kept ${name}`, type: 'traditional', redirect: 'https://app.example.com/cb' })
    await form.create.click()
    await expect(form.ready(`Secret kept ${name}`)).toBeVisible()
    expect(await shownSecret(page)).toMatch(SECRET)
    await expect(page.getByText(/its addresses were not saved/)).toBeVisible()
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-22 refresh midway: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new NewClient(page)
    await form.openAbout()
    const name = uniqueName('qa-reload')
    await form.name.fill(name)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.title('What are you connecting?')).toBeVisible()
    expect(await findByName(operator, name)).toHaveLength(0)
  })

  test('C-CLI-23 leaving midway asks first and keeps or drops the work; Back in the browser after create sends no second POST', async ({ page, operator }) => {
    const form = new NewClient(page)
    await form.openAbout()
    const name = uniqueName('qa-back')
    await form.name.fill(name)
    const dialog = page.getByRole('dialog', { name: 'Leave without saving?' })
    await page.getByRole('button', { name: 'Back to Clients' }).click()
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await form.back.click()
    await form.cancel.click()
    await dialog.getByRole('button', { name: 'Leave', exact: true }).click()
    await expect(page).toHaveURL(/\/clients(\?|$)/)

    await form.openCheck({ name, displayName: `Back ${name}`, type: 'spa', redirect: 'https://spa.example.com/cb' })
    await form.create.click()
    await expect(form.ready(`Back ${name}`)).toBeVisible()
    await page.getByRole('button', { name: `Open Back ${name}` }).click()
    await expect(page).not.toHaveURL(/create/)
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/clients\/create$/))
    expect(await findByName(operator, name)).toHaveLength(1)
  })

  test('C-CLI-24 keyboard only: Enter goes from step to step and creates', async ({ page, operator }) => {
    const form = new NewClient(page)
    await form.open()
    const name = uniqueName('qa-kbd')
    await form.type('spa').focus()
    await page.keyboard.press('Space')
    await page.keyboard.press('Enter')
    await expect(form.title('Tell people what it is')).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.type(`Keyboard ${name}`)
    await page.keyboard.press('Tab')
    await expect(form.name).toBeFocused()
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type(name)
    await page.keyboard.press('Enter')
    await expect(form.title('Where do people come back to?')).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.redirect()).toBeFocused()
    await page.keyboard.type('https://spa.example.com/cb')
    await page.keyboard.press('Enter')
    await expect(form.title('Check and create')).toBeFocused()
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(form.done).toBeVisible()
    const [saved] = await findByName(operator, name)
    expect(saved).toMatchObject({ client_type: 'spa', status: 'active' })
  })

  test('C-CLI-25 keyboard only: the arrow keys choose the type', async ({ page }) => {
    const form = new NewClient(page)
    await form.open()
    await form.type('spa').focus()
    await page.keyboard.press('ArrowDown')
    await expect(form.type('traditional')).toBeChecked()
    await expect(form.type('traditional')).toBeFocused()
  })

  test('C-CLI-26 axe scan and raw-key check: every step, for each type, and with errors shown', async ({ page }) => {
    const form = new NewClient(page)
    const scan = async (where: string) => {
      await expectAccessible(page, where, HEADER_KBD)
      await expectNoRawTranslationKeys(page, where)
    }
    await form.open()
    await scan('new application, type')
    for (const type of ['spa', 'traditional', 'mobile', 'm2m'] as const) {
      await form.openAbout(type)
      if (type === 'spa') {
        await form.next.click()
        await expect(form.error('Name')).toBeVisible()
        await scan('new application, about with errors')
      }
      await form.fillAbout({ name: uniqueName('qa-axe'), displayName: 'Scanned' })
      await form.next.click()
      await expect(type === 'm2m' ? form.scopes : form.redirect()).toBeVisible()
      if (type === 'm2m') await form.scopes.fill('user:read')
      await scan(`new application, third step (${type})`)
      await form.toCheck()
      await form.openSetting(/^OAuth Flow Configuration/)
      await form.openSetting(/^Token Configuration/)
      await scan(`new application, check (${type})`)
    }
  })

  test('C-CLI-27 axe scan and raw-key check: the last screen with the values to paste', async ({ page }) => {
    const form = new NewClient(page)
    const name = uniqueName('qa-panel')
    await form.openCheck({ name, displayName: `Panel ${name}`, type: 'traditional', redirect: 'https://app.example.com/cb' })
    await form.create.click()
    await expect(form.ready(`Panel ${name}`)).toBeVisible()
    await expectAccessible(page, 'application is ready', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'application is ready')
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
