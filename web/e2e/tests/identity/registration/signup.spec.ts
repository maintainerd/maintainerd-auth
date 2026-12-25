import { expectIdentityAccessible as expectAccessible, liveTenant } from '../../../lib/qa/hosted'
import { expect, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { mailbox, hasCode, useMailSink } from '../../../lib/qa/mail'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY_API } from '../../../lib/stack'
import { REGISTER, RegisterForm, stubFlowContext, SIGNUP_PASSWORD, signUpByApi } from './register'

// Identity › Registration › the sign-up form at /register (docs/qa/README.md,
// identity/registration I-SGN-01…29). Every case runs on a tenant of its own
// (a new tenant opens self sign-up by default); the system tenant keeps it closed.

/**
 * A successful sign-up leaves the form for the next step (verification or profile)
 * as soon as the account refresh returns, so the button can already be gone when
 * the response is seen. Settled is: the form is back and enabled, or the page moved on.
 */
async function signUpDone(form: RegisterForm): Promise<boolean> {
  // Counts only, never a waiting check: the button can vanish between two calls.
  const buttons = await form.submit.count()
  return buttons === 0 || (await form.submit.and(form.submit.page().locator(':enabled')).count()) === 1
}

test.describe('sign-up form', () => {
  test.describe.configure({ timeout: 90_000 })
  test('I-SGN-01 A: an email and a password create the account and lead to the verification step', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    const email = `${uniqueName('qa-signup')}@e2e.test`
    const box = mailbox(email)
    await form.fill({ email, password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    await form.submit.click()
    await expect(page).toHaveURL(`${tenant.origin}/email-verification`)
    await expect(page.getByText(email)).toBeVisible()
    await box.next(hasCode)
    const [created] = (await operator.api<{ rows: { email: string; status: string; is_email_verified: boolean }[] }>('GET', `/api/v1/admin/tenants/${tenant.id}/users?page=1&limit=5&search=${email}`)).rows
    expect(created).toMatchObject({ email, is_email_verified: false })
  })

  test('I-SGN-02 A: the public API creates the account, mails a code, and the account verifies and signs in', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const username = uniqueName('qa-api')
    const { email, code } = await signUpByApi(tenant, username)
    const verify = await (await tenant.newApi()).post(`/api/v1/email-verification/verify?client_id=${tenant.clientId}`, { data: { email, otp: code } })
    expect(verify.status()).toBe(200)
    const login = await (await tenant.newApi()).post(`/api/v1/login?client_id=${tenant.clientId}`, { data: { username, password: SIGNUP_PASSWORD } })
    expect(login.status()).toBe(200)
  })

  test('I-SGN-03 B: nothing filled: an error under each required field, no request', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Confirm password')).toBeVisible())
    await expect(form.error('Email')).toHaveText('Email is required')
    await expect(form.error('Password')).toHaveText('Password is required')
    await expect(form.error('Confirm password')).toHaveText('Please confirm your password')
    await expect(page.getByText('You must accept the Terms of Service and Privacy Policy')).toBeVisible()
    for (const field of [form.email, form.password, form.confirm]) await expect(field).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-SGN-04 B: a registration flow that asks for full name and phone requires both', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { flow, clientId } = await stubFlowContext(page, operator, ['fullname', 'email', 'phone'])
    const form = new RegisterForm(page)
    await form.open(tenant.origin, `?client_id=${tenant.clientId}&registration_flow=${flow}`)
    await expect(form.fullName).toBeVisible()
    await expect(form.phone).toBeVisible()
    await form.fill({ email: 'someone@e2e.test', password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Full name')).toBeVisible())
    await expect(form.error('Full name')).toHaveText('Full name is required')
    await expect(form.error('Phone')).toHaveText('Phone number is required')
    // The server answers a link to a flow that does not exist with a 404 (documented in the handler; stubbed here
    // because the endpoint itself fails, AUN-024), and the page says so instead of offering the form.
    await page.unroute('**/api/v1/registration_context?*')
    await page.route('**/api/v1/registration_context?*', (route) => route.fulfill({ status: 404, contentType: 'application/json', body: '{"success":false,"error":"registration flow not found for this client"}' }))
    await page.goto(`${tenant.origin}/register?client_id=${tenant.clientId}&registration_flow=no-such-flow-${clientId}`)
    await expect(page.getByRole('heading', { name: 'This sign-up link is no longer valid' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Sign in instead' })).toBeVisible()
    await expectNoRawTranslationKeys(page, '/register invalid link')
    await expectAccessible(page, '/register invalid link')
  })

  test('I-SGN-22 A: a registration flow\'s link loads its requirements from the server', async ({ operator }) => {
    const page = { route: async () => undefined } as never
    const { flow, clientId } = await stubFlowContext(page, operator, ['fullname', 'email'])
    const res = await (await apiFromRandomIp(IDENTITY_API)).get(`/api/v1/registration_context?client_id=${clientId}&registration_flow=${flow}`)
    expect(res.status()).toBe(200)
    expect((await res.json()).data.required_fields).toEqual(['fullname', 'email'])
  })

  test('I-SGN-05 C: a malformed email, a short or mismatched password and an unticked box are each refused', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await form.fill({ email: 'x@e2e.test', password: 'Zq9!vLm2#xK', confirm: 'different-one-1234', terms: false })
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Password')).toBeVisible())
    await expect(form.error('Password')).toHaveText(/at least 12 characters/)
    await expect(form.error('Confirm password')).toHaveText('Passwords must match')
    await expect(page.getByText('You must accept the Terms of Service and Privacy Policy')).toBeVisible()
    // An address without an "@" is stopped by the browser's own email check: nothing is sent and the field is flagged.
    for (const bad of ['not-an-email', 'a@@e2e.test', 'spaces in@e2e.test', 'a@b.']) {
      await form.email.fill(bad)
      await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.submit).toBeEnabled())
      expect(await form.email.evaluate((e: HTMLInputElement) => e.validity.valid), bad).toBe(false)
    }
  })

  test('I-SGN-06 C: a phone number needs a country code and 7 to 15 digits', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { flow } = await stubFlowContext(page, operator, ['email', 'phone'])
    const form = new RegisterForm(page)
    await form.open(tenant.origin, `?client_id=${tenant.clientId}&registration_flow=${flow}`)
    await form.fill({ email: 'someone@e2e.test', password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    for (const bad of ['12', '0123456789', '+1 (212) 55', 'abcdefgh', '+1234567890123456']) {
      await form.phone.fill(bad)
      await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Phone'), `phone ${bad}`).toBeVisible())
      await expect(form.error('Phone')).toHaveText('Enter a phone number with country code, e.g. +1 212 555 1234')
    }
  })

  test('I-SGN-07 D: the email stops at 254 characters on the client, as the server has it', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    const email = (length: number) => `${'a'.repeat(length - 9)}@e2e.test`
    await form.fill({ email: email(256), password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Email')).toBeVisible())
    await expect(form.error('Email')).toHaveText('Email must not exceed 254 characters')
    // 255 is over what the server takes: the client says no as well.
    await form.email.fill(email(255))
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Email')).toHaveText('Email must not exceed 254 characters'))
  })

  test('I-SGN-08 D: the server takes an email of 254 characters and refuses 255', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const email = (length: number) => `${'a'.repeat(length - 9)}@e2e.test`
    const post = async (username: string, address: string) =>
      (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, { data: { username, email: address, password: SIGNUP_PASSWORD } })
    expect((await post(uniqueName('qa-254'), email(254))).status()).toBe(201)
    expect((await post(uniqueName('qa-255'), email(255))).status()).toBe(400)
  })

  test('I-SGN-09 D: the password limits come from the tenant policy: min-1 and max+1 refused on the form, min and max accepted', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { password_config: policy } = await operator.api<{ password_config: { min_length: number; max_length: number } }>('GET', `/api/v1/tenant?domain=${tenant.name}.identity.e2e.localhost`).catch(async () => ({
      password_config: (await (await tenant.api.get(`/api/v1/tenant?domain=${tenant.name}.identity.e2e.localhost`)).json()).data.password_config as { min_length: number; max_length: number },
    }))
    const strong = (length: number) => `${'Zq9!vLm2#xKp'.repeat(12)}`.slice(0, length)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    for (const length of [policy.min_length - 1, policy.max_length + 1]) {
      await form.fill({ email: 'limit@e2e.test', password: strong(length), confirm: strong(length), terms: true })
      await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Password')).toBeVisible())
      await expect(form.error('Password')).toHaveText(/at least|not exceed/)
    }
    for (const length of [policy.min_length, policy.max_length]) {
      // Accepted by the form and the server: the account is created and the page
      // moves on to verification, so each accepted length gets a fresh form and email.
      await form.open(tenant.origin)
      await form.fill({ email: `${uniqueName('qa-limit')}@e2e.test`, password: strong(length), confirm: strong(length), terms: true })
      const res = await expectExactlyOneWrite(page, REGISTER, () => form.submit.click(), () => expect(form.heading).toBeHidden())
      expect(res.ok(), `status ${res.status()}`).toBe(true)
    }
  })

  test('I-SGN-10 D: full name stops at 255, whitespace-only counts as empty, unicode passes the form', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { flow } = await stubFlowContext(page, operator, ['fullname', 'email'])
    const form = new RegisterForm(page)
    await form.open(tenant.origin, `?client_id=${tenant.clientId}&registration_flow=${flow}`)
    await form.fill({ email: 'name@e2e.test', password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    await form.fullName.fill('   ')
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Full name')).toHaveText('Full name is required'))
    await form.fullName.fill('n'.repeat(256))
    await expectNoWrite(page, REGISTER, () => form.submit.click(), () => expect(form.error('Full name')).toHaveText('Full name must not exceed 255 characters'))
    for (const ok of ['n'.repeat(255), 'Józef Üñíçødé 名前 😀']) {
      await form.fullName.fill(ok)
      await expectExactlyOneWrite(page, REGISTER, () => form.submit.click(), () => expect(form.submit).toBeEnabled())
    }
  })

  test('I-SGN-11 E: a username that is taken is refused with a 409, in any letter case; an email that is taken answers like a new one and creates nothing (AUN-027)', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const username = uniqueName('qa-dup')
    const { email } = await signUpByApi(tenant, username)
    const post = async (data: Record<string, string>) =>
      (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, { data: { password: SIGNUP_PASSWORD, ...data } })
    expect((await post({ username, email: `other-${email}` })).status()).toBe(409)
    expect((await post({ username: username.toUpperCase(), email: `other2-${email}` })).status()).toBe(409)
    // A known address is answered as a new one (201) and its owner is mailed; no second account exists.
    expect((await post({ username: `${username}-b`, email })).status()).toBe(201)
    expect((await post({ username: `${username}-c`, email: email.toUpperCase() })).status()).toBe(201)
    expect((await operator.api<{ rows: unknown[] }>('GET', `/api/v1/admin/tenants/${tenant.id}/users?page=1&limit=20&search=${username}`)).rows).toHaveLength(1)
  })

  test('I-SGN-12 E: uniqueness is per tenant: the same email signs up in two tenants', async ({ operator }) => {
    const [a, b] = [await liveTenant(operator), await liveTenant(operator)]
    const username = uniqueName('qa-both')
    await signUpByApi(a, username)
    const second = await (await b.newApi()).post(`/api/v1/register?client_id=${b.clientId}`, {
      data: { username, email: `${username}@e2e.test`, password: SIGNUP_PASSWORD },
    })
    expect(second.status()).toBe(201)
  })

  test('I-SGN-13 E: sign-up answers an address that exists like one that does not', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const { email } = await signUpByApi(tenant, uniqueName('qa-known'))
    const known = await (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, { data: { username: uniqueName('qa-x'), email, password: SIGNUP_PASSWORD } })
    const fresh = await (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, {
      data: { username: uniqueName('qa-y'), email: `${uniqueName('qa-fresh')}@e2e.test`, password: SIGNUP_PASSWORD },
    })
    expect(known.status()).toBe(fresh.status())
  })

  test('I-SGN-14 F: a double click on Create account sends one request', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await form.fill({ email: `${uniqueName('qa-dbl')}@e2e.test`, password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    await expectExactlyOneWrite(page, REGISTER, () => rapidClick(form.submit), () => expect.poll(() => signUpDone(form), { message: 'the form is enabled or the page moved on' }).toBe(true))
  })

  test('I-SGN-15 G: a 500 shows an error, keeps the values, claims no success', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await page.route('**/api/v1/register?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    const email = `${uniqueName('qa-500')}@e2e.test`
    await form.fill({ email, password: SIGNUP_PASSWORD, confirm: SIGNUP_PASSWORD, terms: true })
    await form.submit.click()
    await expect(form.alert.filter({ hasText: /\S/ }).first()).toBeVisible()
    await expect(form.email).toHaveValue(email)
    await expect(form.password).toHaveValue(SIGNUP_PASSWORD)
    await expect(form.terms).toBeChecked()
    await expect(form.submit).toBeEnabled()
    await expect(page).toHaveURL(`${tenant.origin}/register`)
    await expect(page.getByText('Account created successfully')).toBeHidden()
    await expectNoRawTranslationKeys(page, '/register after a 500')
  })

  test('I-SGN-16 G: the server\'s own refusals (a common password) are shown on the Password field', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await form.fill({ email: `${uniqueName('qa-weak')}@e2e.test`, password: 'password1234', confirm: 'password1234', terms: true })
    await form.submit.click()
    await expect(form.error('Password')).toHaveText(/common/i)
    await expect(page).toHaveURL(`${tenant.origin}/register`)
  })

  test('I-SGN-17 H: a tenant with self sign-up closed refuses the sign-up, and its sign-in page offers no link to it', async ({ page, seed }) => {
    const refused = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/register?client_id=${seed.identityClientId}`, {
      data: { username: uniqueName('qa-closed'), email: `${uniqueName('qa-closed')}@e2e.test`, password: SIGNUP_PASSWORD },
    })
    expect(refused.status()).toBe(403)
    await page.goto('/login')
    await expect(page.getByRole('link', { name: 'Sign up' })).toBeHidden()
  })

  test('I-SGN-18 I: an account of one tenant does not exist in another: sign-in and the emailed code are refused there', async ({ operator, seed }) => {
    const tenant = await liveTenant(operator)
    const username = uniqueName('qa-iso')
    const { email, code } = await signUpByApi(tenant, username)
    const wrong = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/email-verification/verify?client_id=${seed.identityClientId}`, { data: { email, otp: code } })
    expect(wrong.status()).toBe(401)
    const right = await (await tenant.newApi()).post(`/api/v1/email-verification/verify?client_id=${tenant.clientId}`, { data: { email, otp: code } })
    expect(right.status()).toBe(200)
    const there = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${seed.identityClientId}`, { data: { username, password: SIGNUP_PASSWORD } })
    expect(there.status()).toBe(401)
  })

  test('I-SGN-19 J: reload clears a half-filled form and sends nothing; the sign-in link keeps the flow', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin, '?client_id=abc')
    await form.fill({ email: 'half@e2e.test', password: SIGNUP_PASSWORD })
    await expectNoWrite(page, REGISTER, () => page.reload(), () => expect(form.heading).toBeVisible())
    await expect(form.email).toHaveValue('')
    await expect(page.getByRole('link', { name: 'Sign in' })).toHaveAttribute('href', '/login?client_id=abc')
  })

  test('I-SGN-20 K: the form is keyboard-only and passes axe, with and without its errors', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await expectAccessible(page, '/register')
    await form.submit.click()
    await expect(form.error('Email')).toBeVisible()
    await expectAccessible(page, '/register with errors')
    await form.email.focus()
    await page.keyboard.type(`${uniqueName('qa-kb')}@e2e.test`)
    await page.keyboard.press('Tab')
    await expect(form.password).toBeFocused()
    await page.keyboard.type(SIGNUP_PASSWORD)
    await page.keyboard.press('Tab') // the show-password button
    await page.keyboard.press('Tab')
    await expect(form.confirm).toBeFocused()
    await page.keyboard.type(SIGNUP_PASSWORD)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(form.terms).toBeFocused()
    await page.keyboard.press('Space')
    await expect(form.terms).toBeChecked()
    await page.keyboard.press('Tab')
    await expect(form.submit).toBeFocused()
    // The email is valid and the username is derived from it (AUN-023), so Enter
    // creates the account and the page moves on to verification: the form is gone.
    const res = await expectExactlyOneWrite(page, REGISTER, () => page.keyboard.press('Enter'), () => expect(form.heading).toBeHidden())
    expect(res.ok(), `status ${res.status()}`).toBe(true)
  })

  test('I-SGN-21 L: no raw translation key on the form, its errors or the invalid-link page', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const form = new RegisterForm(page)
    await form.open(tenant.origin)
    await expectNoRawTranslationKeys(page, '/register')
    await form.submit.click()
    await expect(form.error('Email')).toBeVisible()
    await expectNoRawTranslationKeys(page, '/register with errors')
    await useMailSink(operator)
  })
})
