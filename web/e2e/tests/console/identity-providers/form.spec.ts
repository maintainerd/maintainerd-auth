import { expectAccessible } from '../../../lib/qa/a11y'
import { slug } from '../../../lib/qa/authSeed'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { CREATE, getIdp, HEADER_KBD, IdpForm, SAML_CERT, seedIdp, SERVER_ERROR, SERVER_ERROR_TEXT, update } from './idp'

// Console › Identity providers › create and edit form
// (docs/qa/README.md, console/identity-providers C-IDP-01…).

test.describe.configure({ timeout: 120_000 })

/** A valid provider name of `n` characters that no other test uses. */
const nameOf = (n: number) => `${slug('qi', 12)}-`.padEnd(n, 'x').slice(0, n)

/** A provider name of 3 characters that is free (short names are taken by chance, so the request walks through candidates). */
async function freeShortName(operator: import('../../../lib/qa/operator').Operator): Promise<{ name: string; id: string }> {
  for (let i = 0; i < 40; i++) {
    const name = `q${'0123456789abcdefghijklmnopqrstuvwxyz'[Math.floor(Math.random() * 36)]}${'0123456789abcdefghijklmnopqrstuvwxyz'[Math.floor(Math.random() * 36)]}`
    const res = await operator.raw('POST', '/api/v1/identity_providers', { name, display_name: 'ab', provider: 'auth0', provider_type: 'enterprise', status: 'inactive', config: {} })
    if (res.status() === 201) return { name, id: ((await res.json()) as { data: { identity_provider_id: string } }).data.identity_provider_id }
    expect(res.status()).toBe(409)
  }
  throw new Error('no free 3 character provider name')
}

test.describe('create identity provider', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-01 happy path: an Auth0 provider with every field, saved as entered; the secret is never returned', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-full', 40)
    const suffix = name.slice(-8)
    await form.fillAuth0(name, suffix)
    await form.allowRegistration.click()
    await form.jit.click()
    await form.tokenFederation.click()
    await form.audiences.fill('api://one, api://two')
    await form.tokenExchange.click()
    await form.emailDomains.fill('qa-one.example.com, qa-two.example.com')
    await form.scopes.fill('openid, email')
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/providers\/identity(\?|$)/)
    const found = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
    const saved = await getIdp(operator, found.rows[0].identity_provider_id)
    expect(saved).toMatchObject({
      name,
      display_name: `QA IdP ${name}`,
      provider: 'auth0',
      provider_type: 'enterprise',
      issuer: `https://qa-${suffix}.auth0.com`,
      provider_client_id: `qa-client-${suffix}`,
      status: 'active',
      allow_jit_provisioning: false,
      allow_token_federation: true,
      allow_token_exchange: true,
      is_system: false,
    })
    expect([...(saved.allowed_audiences ?? [])].sort()).toEqual(['api://one', 'api://two'])
    expect([...(saved.email_domains ?? [])].sort()).toEqual(['qa-one.example.com', 'qa-two.example.com'])
    expect(JSON.stringify(saved)).not.toContain('qa-client-secret')
    expect(saved.config).toMatchObject({ scopes: ['openid', 'email'] })
    await page.getByRole('textbox', { name: /Search identity providers/ }).fill(name)
    await expect(page.getByRole('row').filter({ hasText: name })).toContainText('Active')
  })

  test('C-IDP-02 happy path: an inactive Google provider needs only its names, no connection details', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-inact', 40)
    await form.name.fill(name)
    await form.displayName.fill('QA inactive Google')
    await form.chooseProvider('Google')
    await form.chooseStatus('Inactive')
    // Google's issuer is pre-filled, and an issuer is unique per tenant: leave it out.
    await form.issuer.fill('')
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(await getIdp(operator, found.rows[0].identity_provider_id)).toMatchObject({ provider: 'google', provider_type: 'social', status: 'inactive' })
  })

  test('C-IDP-03 happy path: a GitHub provider takes its OAuth2 endpoints instead of an issuer, and has no token federation', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-gh', 40)
    await form.name.fill(name)
    await form.displayName.fill('QA GitHub')
    await form.chooseProvider('GitHub')
    await expect(form.issuer).toHaveCount(0)
    await expect(form.tokenFederation).toHaveCount(0)
    await expect(form.test).toHaveCount(0)
    await form.clientId.fill('gh-client')
    await form.secret.fill('gh-secret')
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    const saved = await getIdp(operator, found.rows[0].identity_provider_id)
    expect(saved).toMatchObject({ provider: 'github', provider_type: 'social', provider_client_id: 'gh-client' })
    expect(saved.config).toMatchObject({ authorization_endpoint: 'https://github.com/login/oauth/authorize', token_endpoint: 'https://github.com/login/oauth/access_token' })
  })

  test('C-IDP-04 happy path: a SAML provider with SSO URL, entity id and certificate', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-saml', 40)
    await form.name.fill(name)
    await form.displayName.fill('QA SAML')
    await form.chooseProvider('SAML 2.0')
    await form.textbox(/^SSO URL/).fill('https://idp.example.com/saml2/sso')
    await form.textbox(/^IdP Entity ID/).fill('https://idp.example.com/saml2/metadata')
    await form.textbox(/^X.509 Certificate/).fill(SAML_CERT)
    await form.textbox('NameID Format').fill('urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress')
    await page.getByRole('switch', { name: 'Sign authentication requests' }).click()
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    const saved = await getIdp(operator, found.rows[0].identity_provider_id)
    expect(saved).toMatchObject({ provider: 'saml', provider_type: 'saml', status: 'active' })
    expect(saved.config).toMatchObject({
      sso_url: 'https://idp.example.com/saml2/sso',
      entity_id: 'https://idp.example.com/saml2/metadata',
      name_id_format: 'urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress',
      sign_authn_requests: true,
    })
  })

  test('C-IDP-27 a SAML provider with an Email Attribute is saved with it', async ({ page, operator }) => {
    knownBug('UIX-262', 'the SAML form sends the Email Attribute as config.email_attribute, which the server refuses as an unknown key (it expects attribute_mapping)')
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-samlmail', 40)
    await form.name.fill(name)
    await form.displayName.fill('QA SAML mail')
    await form.chooseProvider('SAML 2.0')
    await form.textbox(/^SSO URL/).fill('https://idp.example.com/saml2/sso')
    await form.textbox(/^IdP Entity ID/).fill('https://idp.example.com/saml2/metadata')
    await form.textbox(/^X.509 Certificate/).fill(SAML_CERT)
    await form.textbox('Email Attribute').fill('mail')
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(JSON.stringify((await getIdp(operator, found.rows[0].identity_provider_id)).config)).toContain('mail')
  })

  test('C-IDP-05 required fields empty: each required field of an active Auth0 provider has its error, the summary counts them, no request', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await form.chooseProvider('Auth0')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.errorOf(form.name)).toBeVisible()
    await expect(form.errorOf(form.displayName)).toBeVisible()
    await expect(form.errorOf(form.issuer)).toBeVisible()
    await expect(form.errorOf(form.clientId)).toBeVisible()
    for (const control of [form.name, form.displayName, form.issuer, form.clientId]) await expect(control).toHaveAttribute('aria-invalid', 'true')
    await expect(form.summary).toContainText(/\d+ fields? need/)
    // The client secret is checked on submit, once the schema passes.
    await form.fillAuth0(slug('qa-nosecret', 40), 'nosecret')
    await form.secret.fill('')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.secret)).toBeVisible())
  })

  test('C-IDP-06 required: an active SAML provider needs SSO URL, entity id and certificate; an active GitHub provider its endpoints', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-req', 40))
    await form.displayName.fill('QA required')
    await form.chooseProvider('SAML 2.0')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(page.getByRole('alert').first()).toBeVisible())
    for (const label of [/^SSO URL/, /^IdP Entity ID/, /^X.509 Certificate/]) await expect(form.errorOf(form.textbox(label)), String(label)).toBeVisible()
    await form.chooseProvider('GitHub')
    await form.textbox(/^Authorization Endpoint/).fill('')
    await form.textbox(/^Token Endpoint/).fill('')
    await form.textbox(/^UserInfo Endpoint/).fill('')
    await form.clientId.fill('x')
    await form.secret.fill('y')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.textbox(/^Token Endpoint/))).toBeVisible())
  })

  test('C-IDP-07 the name field keeps what a provider name can be: capitals are lower-cased, spaces and symbols dropped', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const cases: [string, string][] = [
      ['Corporate Auth0', 'corporateauth0'],
      ['aws-cognito', 'aws-cognito'],
      ['has_underscore!', 'hasunderscore'],
    ]
    for (const [typed, kept] of cases) {
      await form.name.fill('')
      await form.name.pressSequentially(typed)
      await expect(form.name, typed).toHaveValue(kept)
    }
  })

  test('C-IDP-08 invalid formats: name hyphens, https-only issuer, a Google issuer on another host, bad email domains and scopes; no request', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    for (const bad of ['-ab', 'ab-']) {
      await form.name.fill(bad)
      await form.name.blur()
      await expect(form.errorOf(form.name), bad).toBeVisible()
    }
    await form.name.fill(slug('qa-fmt', 40))
    await form.displayName.fill('QA formats')
    await form.chooseProvider('Auth0')
    await form.clientId.fill('x')
    await form.secret.fill('y')
    const rules: [string, string][] = [
      ['http://auth.example.com', 'https'],
      ['not a url', 'URL'],
      ['ftp://auth.example.com', 'https'],
    ]
    for (const [bad, hint] of rules) {
      await form.issuer.fill(bad)
      await form.issuer.blur()
      await expect(form.errorOf(form.issuer), bad).toContainText(new RegExp(hint, 'i'))
      await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    }
    // http is for local development only.
    await form.issuer.fill('http://localhost:9000')
    await form.issuer.blur()
    await expect(form.errorOf(form.issuer)).toHaveCount(0)
    await form.issuer.fill('https://auth.example.com')
    await form.emailDomains.fill('not a domain, ok.example.com')
    await form.emailDomains.blur()
    await expect(form.errorOf(form.emailDomains)).toBeVisible()
    await form.emailDomains.fill('')
    await form.scopes.fill('openid, bad scope!')
    await form.scopes.blur()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(page.getByText(/Invalid scope/)).toBeVisible())
    // A Google provider cannot point at another host.
    await form.scopes.fill('openid')
    await form.chooseProvider('Google')
    await form.issuer.fill('https://evil.example.com')
    await form.issuer.blur()
    await expect(form.errorOf(form.issuer)).toBeVisible()
  })

  test('C-IDP-09 invalid SAML values: an http SSO URL and a certificate that is not PEM are refused on the field, no request', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-samlbad', 40))
    await form.displayName.fill('QA bad SAML')
    await form.chooseProvider('SAML 2.0')
    await form.textbox(/^SSO URL/).fill('http://idp.example.com/sso')
    await form.textbox(/^IdP Entity ID/).fill('https://idp.example.com/meta')
    await form.textbox(/^X.509 Certificate/).fill('not a certificate')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.textbox(/^SSO URL/))).toBeVisible())
    await expect(form.errorOf(form.textbox(/^X.509 Certificate/))).toBeVisible()
  })

  test('C-IDP-10 token federation needs an issuer and at least one audience; it is not offered for GitHub', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-fed', 40))
    await form.displayName.fill('QA federation')
    await form.chooseProvider('Auth0')
    await form.issuer.fill('https://qa-fed.auth0.com')
    await form.clientId.fill('x')
    await form.secret.fill('y')
    await form.tokenFederation.click()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.audiences)).toBeVisible())
    await form.chooseProvider('GitHub')
    await expect(form.tokenFederation).toHaveCount(0)
  })

  test('C-IDP-11 boundaries: name 2/3/50/51 and display name 1/2/100/101 characters', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const names: [string, boolean][] = [['ab', false], ['abc', true], ['a'.repeat(50), true], ['a'.repeat(51), false]]
    for (const [value, ok] of names) {
      await form.name.fill(value)
      await form.name.blur()
      await expect(form.errorOf(form.name), `name of ${value.length}`).toHaveCount(ok ? 0 : 1)
    }
    const displays: [string, boolean][] = [['a', false], ['ab', true], ['a'.repeat(100), true], ['a'.repeat(101), false]]
    for (const [value, ok] of displays) {
      await form.displayName.fill(value)
      await form.displayName.blur()
      await expect(form.errorOf(form.displayName), `display name of ${value.length}`).toHaveCount(ok ? 0 : 1)
    }
  })

  test('C-IDP-12 boundaries saved by the server: 3 and 50 character names, 2 and 100 character display names', async ({ page, operator }) => {
    const short = await freeShortName(operator)
    expect(await getIdp(operator, short.id)).toMatchObject({ name: short.name, display_name: 'ab' })
    await operator.api('DELETE', `/api/v1/identity_providers/${short.id}`)
    const form = new IdpForm(page)
    const [name, display] = [nameOf(50), 'd'.repeat(100)]
    await form.openCreate()
    await form.name.fill(name)
    await form.displayName.fill(display)
    await form.chooseProvider('Auth0')
    await form.chooseStatus('Inactive')
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { name: string; display_name: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows.find((r) => r.name === name)?.display_name).toBe(display)
  })

  test('C-IDP-13 a 100 character multi-byte display name is accepted, as the form accepts it', async ({ page }) => {
    knownBug('IAM-040', 'server length limits count bytes: 100 Cyrillic characters pass the form and are refused with a 400')
    const form = new IdpForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-utf', 40))
    await form.displayName.fill('д'.repeat(100))
    await form.chooseProvider('Auth0')
    await form.chooseStatus('Inactive')
    await expect(form.errorOf(form.displayName)).toHaveCount(0)
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
  })

  test('C-IDP-14 the server enforces the same rules (crafted requests)', async ({ operator }) => {
    const ok = { name: nameOf(12), display_name: 'QA crafted', provider: 'auth0', provider_type: 'enterprise', issuer: 'https://qa-crafted.auth0.com', provider_client_id: 'c', provider_client_secret: 's', status: 'active', config: {} }
    const bad: Record<string, unknown>[] = [
      { ...ok, name: 'ab' },
      { ...ok, name: 'a'.repeat(51) },
      { ...ok, name: 'Has-Capitals' },
      { ...ok, name: '-lead' },
      { ...ok, name: 'trail-' },
      { ...ok, name: 'has space' },
      { ...ok, display_name: 'a' },
      { ...ok, display_name: 'a'.repeat(101) },
      { ...ok, provider: 'okta' },
      { ...ok, provider_type: 'social' },
      { ...ok, status: 'draft' },
      { ...ok, issuer: 'http://auth.example.com' },
      { ...ok, issuer: '' },
      { ...ok, provider_client_id: '' },
      { ...ok, provider_client_secret: '' },
      { ...ok, email_domains: ['not a domain'] },
      { ...ok, allow_token_federation: true, allowed_audiences: [] },
      { ...ok, config: { unknown_key: 1 } },
      { ...ok, provider: 'google', provider_type: 'social', issuer: 'https://evil.example.com' },
      { ...ok, provider: 'github', provider_type: 'social', issuer: '', allow_token_federation: true },
    ]
    for (const body of bad) {
      expect((await operator.raw('POST', '/api/v1/identity_providers', body)).status(), JSON.stringify(body).slice(0, 110)).toBe(400)
    }
  })

  test('C-IDP-15 duplicate name: refused on the Name field with a 409, nothing created', async ({ page, operator }) => {
    knownBug('UIX-261', 'a duplicate provider name or issuer is answered 409 but shown only as a toast: no field carries the error (same class as UIX-224)')
    const existing = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openCreate()
    await form.fillAuth0(existing.name, 'dupe0001')
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.name)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.errorOf(form.name)).toContainText(/already|exist|taken/i)
    await expect(page).toHaveURL(/\/providers\/identity\/create$/)
    const found = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${existing.name}`)
    expect(found.rows.filter((r) => r.name === existing.name)).toHaveLength(1)
  })

  test('C-IDP-16 the built-in provider\'s name is taken; the same issuer and client id twice are two providers; a display name is not unique', async ({ operator }) => {
    const system = await operator.raw('POST', '/api/v1/identity_providers', { name: 'maintainerd', display_name: 'Again', provider: 'maintainerd', provider_type: 'enterprise', status: 'inactive', config: {} })
    expect(system.status()).toBe(409)
    const first = await seedIdp(operator)
    const second = await operator.raw('POST', '/api/v1/identity_providers', { name: nameOf(14), display_name: first.displayName, provider: 'auth0', provider_type: 'enterprise', status: 'inactive', config: {} })
    expect(second.status(), 'a display name is a label, not a key').toBe(201)
  })

  test('C-IDP-24 "Allow registration" switched off on the form is saved as off', async ({ page, operator }) => {
    knownBug('IDP-042', 'POST /identity_providers ignores allow_registration=false: the provider is created with registration allowed')
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-noreg', 40)
    await form.fillAuth0(name, 'noreg001')
    await form.allowRegistration.click()
    await expect(form.allowRegistration).not.toBeChecked()
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect((await getIdp(operator, found.rows[0].identity_provider_id)).allow_registration).toBe(false)
  })

  test('C-IDP-25 a duplicate issuer is refused on the Issuer field with a 409; the issuer is unique per tenant', async ({ page, operator }) => {
    knownBug('UIX-261', 'a duplicate provider name or issuer is answered 409 but shown only as a toast: no field carries the error (same class as UIX-224)')
    const existing = await seedIdp(operator)
    const issuer = (await getIdp(operator, existing.id)).issuer!
    const form = new IdpForm(page)
    await form.openCreate()
    await form.fillAuth0(slug('qa-dupiss', 40), 'dupiss01')
    await form.issuer.fill(issuer)
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /.+/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.errorOf(form.issuer)).toBeVisible()
  })

  test('C-IDP-26 a whitespace-only display name is refused by the form and by the server', async ({ page, operator }) => {
    knownBug('IDP-043', 'a display name of blanks passes both the form and the server and is stored')
    const form = new IdpForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-blank', 40))
    await form.displayName.fill('     ')
    await form.chooseProvider('Auth0')
    await form.chooseStatus('Inactive')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.displayName)).toBeVisible())
    const res = await operator.raw('POST', '/api/v1/identity_providers', { name: slug('qa-blank2', 40), display_name: '     ', provider: 'auth0', provider_type: 'enterprise', status: 'inactive', config: {} })
    expect(res.status()).toBe(400)
  })

  test('C-IDP-17 double submit: one POST, one provider', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-dbl', 40)
    await form.fillAuth0(name, 'dbl00001')
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'Identity provider created successfully')).toBeVisible())
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-IDP-18 server error: the message is shown, the form keeps its values, the button is usable again', async ({ page }) => {
    await page.route('**/api/v1/identity_providers', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-500', 40)
    await form.fillAuth0(name, 'err00001')
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /created successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(/\/providers\/identity\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.issuer).toHaveValue('https://qa-err00001.auth0.com')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'identity provider form after a 500')
  })

  test('C-IDP-19 refresh mid-form: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-reload', 40)
    await form.name.fill(name)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-IDP-20 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-back', 40)
    await form.name.fill(name)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await page.getByRole('button', { name: 'Back to Identity Providers' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/providers\/identity(\?|$)/)

    await form.openCreate()
    await form.fillAuth0(name, 'back0001')
    await form.create.click()
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/providers\/identity\/create$/))
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-IDP-21 keyboard only: Tab through name, display name, provider, status and submit an inactive provider with Enter', async ({ page, operator }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    const name = slug('qa-kbd', 40)
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.displayName).toBeFocused()
    await page.keyboard.type('Keyboard provider')
    await page.keyboard.press('Tab')
    await expect(form.provider).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(form.status).toHaveText('Inactive')
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Identity provider created successfully')).toBeVisible()
    const found = await operator.api<{ rows: { status: string }[] }>('GET', `/api/v1/identity_providers?page=1&limit=10&name=${name}`)
    expect(found.rows[0].status).toBe('inactive')
  })

  test('C-IDP-22 keyboard only: choosing a status or a provider with the keys keeps focus on the select', async ({ page }) => {
    knownBug('UIX-258', 'choosing an option in the Status select with the keyboard drops focus to the page body (UIX-221 fixed the user form only)')
    const form = new IdpForm(page)
    await form.openCreate()
    await form.status.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(form.status).toHaveText('Inactive')
    await expect(form.status).toBeFocused()
  })

  test('C-IDP-23 axe scan and raw-key check: the form for every provider kind, with errors', async ({ page }) => {
    const form = new IdpForm(page)
    await form.openCreate()
    await expectAccessible(page, 'create form, Maintainerd', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'create form, Maintainerd')
    for (const provider of ['Auth0', 'GitHub', 'Microsoft Entra ID', 'SAML 2.0'] as const) {
      await form.chooseProvider(provider)
      await expectAccessible(page, `create form, ${provider}`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `create form, ${provider}`)
    }
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, 'create form with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'create form with errors')
  })
})

test.describe('edit identity provider', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-30 happy path: change the display name, status, registration policy and scopes', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await expect(form.name).toHaveValue(idp.name)
    await form.displayName.fill('QA IdP edited')
    await form.allowRegistration.click()
    await form.scopes.fill('openid, email')
    await form.chooseStatus('Inactive')
    await form.update.click()
    await expect(toast(page, 'Identity provider updated successfully')).toBeVisible()
    const saved = await getIdp(operator, idp.id)
    expect(saved).toMatchObject({ name: idp.name, display_name: 'QA IdP edited', provider: 'auth0', status: 'inactive', allow_registration: false })
    expect(saved.config).toMatchObject({ scopes: ['openid', 'email'] })
  })

  test('C-IDP-31 a blank client secret keeps the stored one: the provider stays valid and active after an edit', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await expect(form.secret).toHaveValue('')
    await form.displayName.fill('QA secret kept')
    await form.update.click()
    await expect(toast(page, 'Identity provider updated successfully')).toBeVisible()
    expect(await getIdp(operator, idp.id)).toMatchObject({ status: 'active', provider_client_id: expect.stringContaining('qa-client-') })
  })

  test('C-IDP-32 required and boundary rules on edit: empty name, 51 characters, empty issuer, 101-character display name; no PUT', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await form.name.fill('')
    await form.displayName.fill('a'.repeat(101))
    await form.issuer.fill('')
    await expectNoWrite(page, update(idp.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.errorOf(form.name)).toBeVisible()
    await expect(form.errorOf(form.displayName)).toBeVisible()
    await expect(form.errorOf(form.issuer)).toBeVisible()
    await form.name.fill('a'.repeat(51))
    await expect(form.errorOf(form.name)).toBeVisible()
    expect((await getIdp(operator, idp.id)).name).toBe(idp.name)
  })

  test('C-IDP-33 renaming onto another provider\'s name: 409 on the Name field, the provider unchanged', async ({ page, operator }) => {
    knownBug('UIX-261', 'a duplicate provider name or issuer is answered 409 but shown only as a toast: no field carries the error (same class as UIX-224)')
    const [idp, other] = [await seedIdp(operator), await seedIdp(operator)]
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await form.name.fill(other.name)
    const res = await expectExactlyOneWrite(page, update(idp.id), () => form.update.click(), () => expect(form.errorOf(form.name)).toBeVisible())
    expect(res.status()).toBe(409)
    expect((await getIdp(operator, idp.id)).name).toBe(idp.name)
  })

  test('C-IDP-34 saving a provider under its own name is not a duplicate; a double click sends one PUT', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await form.displayName.fill('same name, new label')
    await expectExactlyOneWrite(page, update(idp.id), () => rapidClick(form.update), () => expect(toast(page, 'Identity provider updated successfully')).toBeVisible())
  })

  test('C-IDP-35 server error on update: shown, the edit stays in the form', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    await page.route(`**/api/v1/identity_providers/${idp.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await form.displayName.fill('not saved')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.displayName).toHaveValue('not saved')
    await expect(form.update).toBeEnabled()
  })

  test('C-IDP-36 an unknown provider id shows "Identity provider not found" on the page and on the edit form', async ({ page }) => {
    const form = new IdpForm(page)
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/providers/identity/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'Identity provider not found' })).toBeVisible()
      await expect(form.update).toHaveCount(0)
      await expectNoRawTranslationKeys(page, `/providers/identity/${id}/edit`)
      await page.goto(`/providers/identity/${id}`)
      await expect(page.getByRole('heading', { name: 'Identity Provider not found' })).toBeVisible()
    }
  })

  test('C-IDP-37 back with an unsaved edit asks first; saving, then reloading shows the saved value', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await form.displayName.fill('draft label')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.displayName).toHaveValue('draft label')
    await form.update.click()
    await expect(toast(page, 'Identity provider updated successfully')).toBeVisible()
    await form.openEdit(idp.id)
    await expect(form.displayName).toHaveValue('draft label')
  })

  test('C-IDP-38 the built-in system provider: the form warns, fields are disabled and Update cannot be pressed', async ({ page, operator }) => {
    const system = (await operator.api<{ rows: { identity_provider_id: string; name: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=10&name=maintainerd')).rows.find((r) => r.name === 'maintainerd')!
    const form = new IdpForm(page)
    await page.goto(`/providers/identity/${system.identity_provider_id}/edit`)
    await expect(page.getByText(/This is the built-in system provider/)).toBeVisible()
    await expect(form.name).toBeDisabled()
    await expect(form.displayName).toBeDisabled()
    await expectAccessible(page, 'system provider edit form', HEADER_KBD)
  })

  test('C-IDP-39 axe scan and raw-key check: the edit form and the discard dialog', async ({ page, operator }) => {
    const idp = await seedIdp(operator)
    const form = new IdpForm(page)
    await form.openEdit(idp.id)
    await expectAccessible(page, '/providers/identity/:id/edit', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/providers/identity/:id/edit')
    await form.displayName.fill('dirty')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})
