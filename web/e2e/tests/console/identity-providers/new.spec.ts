import { expectAccessible } from '../../../lib/qa/a11y'
import { slug } from '../../../lib/qa/authSeed'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import type { Operator } from '../../../lib/qa/operator'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { CREATE, getIdp, HEADER_KBD, NewIdp, SAML_CERT, seedClient, SERVER_ERROR, SERVER_ERROR_TEXT, update, type IdpApi } from './idp'

// Console › Identity providers › the steps of a new one (UIX-389)
// (docs/qa/README.md, console/identity-providers C-IDP-60…).

test.describe.configure({ timeout: 120_000 })

const PUT = { method: 'PUT', path: /\/api\/v1\/identity_providers\/[^/]+$/ } as const

/** The newest provider of a kind; the steps name it themselves. */
async function newest(operator: Operator, provider: string): Promise<IdpApi> {
  const found = await operator.api<{ rows: { identity_provider_id: string; provider: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=20&sort_by=created_at&sort_order=desc')
  return getIdp(operator, found.rows.find((row) => row.provider === provider)!.identity_provider_id)
}

const count = async (operator: Operator) =>
  (await operator.api<{ total: number }>('GET', '/api/v1/identity_providers?page=1&limit=1&include_total=true')).total

test.describe('new identity provider', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-IDP-60 happy path: GitLab with its keys, off until the last step, then on for the chosen application', async ({ page, operator }) => {
    // The list has the first 100 applications by display name.
    const appName = `AA ${slug('qa-app', 30)}`
    const client = await seedClient(operator, undefined, appName)
    const form = new NewIdp(page)
    await form.openConnect('GitLab')
    const draft = await newest(operator, 'gitlab')
    expect(draft.status).toBe('inactive')
    await expect(page.getByText(/\/oauth\/callback\//).first()).toBeVisible()
    await form.connect({ clientId: 'gl-client', secret: 'gl-secret' })
    await form.app(appName).click()
    await form.next.click()
    await expect(form.title('Test it, then turn it on')).toBeVisible()
    expect((await getIdp(operator, draft.identity_provider_id)).status).toBe('inactive')
    await form.turnOn.click()
    await expect(form.title('GitLab is on')).toBeVisible()
    await expect(page.getByText('1 application shows its button from now on.')).toBeVisible()
    const saved = await getIdp(operator, draft.identity_provider_id)
    expect(saved).toMatchObject({ provider: 'gitlab', provider_type: 'social', provider_client_id: 'gl-client', status: 'active' })
    expect(JSON.stringify(saved)).not.toContain('gl-secret')
    const links = await operator.api<unknown>('GET', `/api/v1/clients/${client.id}/identity_providers`)
    expect(JSON.stringify(links)).toContain(draft.identity_provider_id)
    await page.getByRole('button', { name: 'Open GitLab' }).click()
    await expect(page).toHaveURL(new RegExp(draft.identity_provider_id))
  })

  test('C-IDP-61 a second provider of a kind gets the next free name instead of an error', async ({ page, operator }) => {
    const form = new NewIdp(page)
    await form.openConnect('LinkedIn')
    const first = await newest(operator, 'linkedin')
    await form.openConnect('LinkedIn')
    const second = await newest(operator, 'linkedin')
    expect(second.identity_provider_id).not.toBe(first.identity_provider_id)
    expect(second.name).toMatch(/^linkedin-\d$/)
  })

  test('C-IDP-62 going back and choosing another service changes the same provider: nothing is left behind', async ({ page, operator }) => {
    const form = new NewIdp(page)
    await form.openConnect('Facebook')
    const draft = await newest(operator, 'facebook')
    await form.back.click()
    await form.provider('X (Twitter)').check({ force: true })
    await expectNoWrite(page, CREATE, () => form.next.click(), () => expect(form.title('Connect X (Twitter)')).toBeVisible())
    expect((await getIdp(operator, draft.identity_provider_id)).provider).toBe('twitter')
  })

  test('C-IDP-63 the keys are required, and so is the issuer where it is not known; the step does not go on', async ({ page, operator }) => {
    const form = new NewIdp(page)
    await form.openConnect('Auth0')
    const draft = await newest(operator, 'auth0')
    await expectNoWrite(page, update(draft.identity_provider_id), () => form.next.click(), () => expect(form.errorOf(form.issuer)).toBeVisible())
    await expect(form.errorOf(form.clientId)).toBeVisible()
    await expect(form.errorOf(form.secret)).toBeVisible()
    await form.issuer.fill('http://auth.example.com')
    await form.issuer.blur()
    await expect(form.errorOf(form.issuer)).toContainText(/https/i)
    await expect(form.title('Connect Auth0')).toBeVisible()
  })

  test('C-IDP-64 SAML: our values are there to copy before theirs are filled in; theirs are checked and saved', async ({ page, operator }) => {
    const form = new NewIdp(page)
    await form.openConnect('SAML 2.0')
    const draft = await newest(operator, 'saml')
    await expect(page.getByText(new RegExp(`/federation/saml/metadata/${draft.identifier}`)).first()).toBeVisible()
    await expect(page.getByText(new RegExp(`/federation/saml/acs`)).first()).toBeVisible()
    await expectNoWrite(page, update(draft.identity_provider_id), () => form.next.click(), () => expect(form.errorOf(page.getByRole('textbox', { name: /^SSO URL/ }))).toBeVisible())
    await page.getByRole('textbox', { name: /^SSO URL/ }).fill('https://idp.example.com/saml2/sso')
    await page.getByRole('textbox', { name: /^IdP Entity ID/ }).fill('https://idp.example.com/saml2/metadata')
    await page.getByRole('textbox', { name: /^X.509 Certificate/ }).fill(SAML_CERT)
    await form.next.click()
    await expect(form.title('Who can use it?')).toBeVisible()
    await form.next.click()
    await form.turnOn.click()
    await expect(form.title('SAML 2.0 is on')).toBeVisible()
    const saved = await getIdp(operator, draft.identity_provider_id)
    expect(saved).toMatchObject({ provider_type: 'saml', status: 'active' })
    expect(saved.config).toMatchObject({ sso_url: 'https://idp.example.com/saml2/sso', entity_id: 'https://idp.example.com/saml2/metadata' })
  })

  test('C-IDP-65 a connection that cannot be reached is reported in the test, and can still be corrected', async ({ page }) => {
    const form = new NewIdp(page)
    await form.openConnect('Auth0')
    await form.connect({ issuer: `https://${slug('qa-none', 30)}.invalid` })
    await form.next.click()
    await expect(page.getByText('Failed', { exact: true }).first()).toBeVisible({ timeout: 30_000 })
    await expect(page.getByRole('button', { name: 'Check again' })).toBeVisible()
    await form.back.click()
    await form.back.click()
    await expect(form.issuer).toHaveValue(/\.invalid$/)
  })

  test('C-IDP-66 an issuer another provider has is refused on its field with a 409', async ({ page, operator }) => {
    const issuer = `https://${slug('qa-same', 30)}.auth0.com`
    await operator.api('POST', '/api/v1/identity_providers', { name: slug('qa-iss', 40), display_name: 'Has it', provider: 'auth0', provider_type: 'enterprise', issuer, provider_client_id: 'c', provider_client_secret: 's', status: 'active', config: {} })
    const form = new NewIdp(page)
    await form.openConnect('Auth0')
    await form.issuer.fill(issuer)
    await form.clientId.fill('c')
    await form.secret.fill('s')
    const res = await expectExactlyOneWrite(page, PUT, () => form.next.click(), () => expect(form.errorOf(form.issuer)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.title('Connect Auth0')).toBeVisible()
  })

  test('C-IDP-67 double click on Next: one POST, one provider', async ({ page, operator }) => {
    const form = new NewIdp(page)
    await form.open()
    await form.provider('GitHub').check({ force: true })
    const before = await count(operator)
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.next), () => expect(form.title('Connect GitHub')).toBeVisible())
    expect(await count(operator)).toBeLessThanOrEqual(before + 3) // other workers add providers of their own
  })

  test('C-IDP-68 server error on the first save: the message is shown, the step stays and works again', async ({ page }) => {
    await page.route('**/api/v1/identity_providers', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new NewIdp(page)
    await form.open()
    await form.provider('GitHub').check({ force: true })
    await form.next.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(form.next).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'new provider after a 500')
    await page.unroute('**/api/v1/identity_providers')
    await form.next.click()
    await expect(form.title('Connect GitHub')).toBeVisible()
  })

  test('C-IDP-69 leaving with keys typed in asks first; the provider stays in the list, switched off', async ({ page, operator }) => {
    const form = new NewIdp(page)
    await form.open()
    await form.cancel.click()
    await expect(page).toHaveURL(/\/providers\/identity(\?|$)/)
    await form.openConnect('Google')
    const draft = await newest(operator, 'google')
    await form.clientId.fill('half-typed')
    await page.getByRole('button', { name: 'Back to Identity Providers' }).click()
    const dialog = page.getByRole('dialog', { name: 'Leave without saving?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.clientId).toHaveValue('half-typed')
    await page.getByRole('button', { name: 'Back to Identity Providers' }).click()
    await dialog.getByRole('button', { name: 'Leave', exact: true }).click()
    await expect(page).toHaveURL(/\/providers\/identity(\?|$)/)
    expect(await getIdp(operator, draft.identity_provider_id)).toMatchObject({ status: 'inactive' })
  })

  test('C-IDP-70 keyboard only: the arrow keys choose the service, Enter goes on, the focus is on the new step', async ({ page }) => {
    const form = new NewIdp(page)
    await form.open()
    await form.provider('Google').focus()
    await page.keyboard.press('ArrowRight')
    await expect(form.provider('Microsoft Entra ID')).toBeChecked()
    await page.keyboard.press('ArrowRight')
    await expect(form.provider('GitHub')).toBeChecked()
    await page.keyboard.press('Enter')
    await expect(form.title('Connect GitHub')).toBeFocused()
    await form.clientId.fill('kbd')
    await form.secret.fill('kbd')
    await page.keyboard.press('Enter')
    await expect(form.title('Who can use it?')).toBeFocused()
  })

  test('C-IDP-71 axe scan and raw-key check: every step, with errors shown, and the last screen', async ({ page }) => {
    const form = new NewIdp(page)
    const scan = async (where: string) => {
      await expectAccessible(page, where, HEADER_KBD)
      await expectNoRawTranslationKeys(page, where)
    }
    await form.open()
    await scan('new provider, provider')
    for (const provider of ['SAML 2.0', 'GitHub'] as const) {
      await form.openConnect(provider)
      await form.next.click()
      await expect(page.getByRole('alert').first()).toBeVisible()
      await scan(`new provider, connect ${provider} with errors`)
    }
    await form.connect()
    await scan('new provider, who can use it')
    await form.next.click()
    await scan('new provider, test')
    await form.turnOn.click()
    await expect(form.title('GitHub is on')).toBeVisible()
    await scan('new provider, done')
  })
})
