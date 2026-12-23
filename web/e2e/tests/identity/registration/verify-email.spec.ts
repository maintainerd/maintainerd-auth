import { expectIdentityAccessible as expectAccessible, liveTenant, type LiveTenant } from '../../../lib/qa/hosted'
import { expect, knownBug, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { codeIn, hasCode, mailbox } from '../../../lib/qa/mail'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { REGISTER, SIGNUP_PASSWORD, signUpByApi, VERIFY } from './register'
import type { Page } from '@playwright/test'

// Identity › Registration › email verification at /email-verification
// (I-SGN-30…49). The account is made through the sign-up API (the form cannot,
// AUN-023) and the page is opened the way the form leaves it: the address in
// the tab's session storage.

async function openVerification(page: Page, tenant: LiveTenant, email: string): Promise<void> {
  await page.addInitScript((address) => sessionStorage.setItem('register_email', address), email)
  await page.goto(`${tenant.origin}/email-verification`)
  await expect(page.getByRole('heading', { name: 'Verify your email' })).toBeVisible()
}

const code = (page: Page) => page.getByRole('textbox', { name: /Verification code/ })
const verify = (page: Page) => page.getByRole('button', { name: /Verify email|Verifying/ })

test.describe('email verification', () => {
  test.describe.configure({ timeout: 60_000 })

  test('I-SGN-30 A: the emailed code verifies the address; the account then signs in', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const username = uniqueName('qa-verify')
    const { email, code: emailed } = await signUpByApi(tenant, username)
    await openVerification(page, tenant, email)
    await expect(page.getByText(email)).toBeVisible()
    await code(page).fill(emailed)
    await verify(page).click()
    await expect(page.getByRole('heading', { name: 'Email verified' })).toBeVisible()
    const [user] = (await operator.api<{ rows: { email: string; is_email_verified: boolean }[] }>('GET', `/api/v1/admin/tenants/${tenant.id}/users?page=1&limit=5&search=${username}`)).rows
    expect(user.is_email_verified).toBe(true)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(`${tenant.origin}/login`)
    await page.getByLabel('Email or username').fill(username)
    await page.getByRole('textbox', { name: 'Password' }).fill(SIGNUP_PASSWORD)
    await page.getByRole('button', { name: 'Sign in' }).click()
    // Past the password: the first sign-in goes on to the profile step.
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
  })

  test('I-SGN-31 B: no code: an error and no request', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await expectNoWrite(page, VERIFY, () => verify(page).click(), () => expect(page.getByText('Code is required')).toBeVisible())
    await expect(code(page)).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-SGN-32 C: the code field takes digits only, six at most, and five digits are refused in a sentence', async ({ page, operator }) => {
    knownBug('UIX-249', 'the verification code field does not filter or cap its input and shows the validator\'s default English ("code must be at least 6 characters")')
    const tenant = await liveTenant(operator)
    const { email } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await code(page).pressSequentially('12ab3456789')
    await expect(code(page)).toHaveValue('123456')
    await code(page).fill('12345')
    await expectNoWrite(page, VERIFY, () => verify(page).click(), () => expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible())
    // A sentence a person can act on, not the validator's default.
    await expect(page.getByRole('alert').first()).toHaveText(/^[A-Z]/)
  })

  test('I-SGN-33 D: a six-digit code is the only length the page sends', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await code(page).fill('000000')
    const response = await expectExactlyOneWrite(page, VERIFY, () => verify(page).click(), () => expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible())
    expect(response.status()).toBe(401)
  })

  test('I-SGN-34 G: a wrong code is refused, the page stays, the right code then works', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email, code: emailed } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await code(page).fill(emailed === '000000' ? '111111' : '000000')
    await verify(page).click()
    await expect(page.getByRole('alert').filter({ hasText: /invalid or expired/ })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Verify your email' })).toBeVisible()
    await code(page).fill(emailed)
    await verify(page).click()
    await expect(page.getByRole('heading', { name: 'Email verified' })).toBeVisible()
  })

  test('I-SGN-35 G: a 500 on Verify shows an error, keeps the code, claims no success', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email, code: emailed } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await page.route('**/api/v1/email-verification/verify?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    await code(page).fill(emailed)
    await verify(page).click()
    await expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible()
    await expect(code(page)).toHaveValue(emailed)
    await expect(verify(page)).toBeEnabled()
    await expect(page.getByRole('heading', { name: 'Email verified' })).toBeHidden()
  })

  test('I-SGN-36 F: a double click on Verify email sends one request', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email, code: emailed } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await code(page).fill(emailed)
    await expectExactlyOneWrite(page, VERIFY, () => rapidClick(verify(page)), () => expect(page.getByRole('heading', { name: 'Email verified' })).toBeVisible())
  })

  test('I-SGN-37 A: Resend sends a new code by email; the new one verifies', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    const box = mailbox(email)
    await page.getByRole('button', { name: /Resend/ }).click()
    await expect(page.getByText('A new verification code has been sent to your email.')).toBeVisible()
    const fresh = codeIn(await box.next(hasCode))
    await code(page).fill(fresh)
    await verify(page).click()
    await expect(page.getByRole('heading', { name: 'Email verified' })).toBeVisible()
  })

  test('I-SGN-38 A: a code works once; the same code a second time is refused', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const { email, code: emailed } = await signUpByApi(tenant, uniqueName('qa-verify'))
    const body = { data: { email, otp: emailed } }
    expect((await (await tenant.newApi()).post(`/api/v1/email-verification/verify?client_id=${tenant.clientId}`, body)).status()).toBe(200)
    expect((await (await tenant.newApi()).post(`/api/v1/email-verification/verify?client_id=${tenant.clientId}`, body)).status()).toBe(401)
  })

  test('I-SGN-39 A: asking for a code is answered alike for a stranger, an unverified and a verified address', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const unverified = (await signUpByApi(tenant, uniqueName('qa-unv'))).email
    const verified = (await signUpByApi(tenant, uniqueName('qa-ver'))).email
    await (await tenant.newApi()).post(`/api/v1/email-verification/verify?client_id=${tenant.clientId}`, { data: { email: verified, otp: '000000' } })
    const answers = new Set<string>()
    for (const email of [unverified, verified, `nobody-${uniqueName('x')}@e2e.test`]) {
      const res = await (await tenant.newApi()).post(`/api/v1/email-verification/send?client_id=${tenant.clientId}`, { data: { email } })
      answers.add(`${res.status()} ${await res.text()}`)
    }
    expect([...answers]).toHaveLength(1)
  })

  test('I-SGN-40 H: guessing is throttled: past the credential limit the answer is 429, not another 401', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const { email } = await signUpByApi(tenant, uniqueName('qa-brute'))
    const guesser = await tenant.newApi()
    const statuses: number[] = []
    for (let i = 0; i < 14 && !statuses.includes(429); i++) {
      statuses.push((await guesser.post(`/api/v1/email-verification/verify?client_id=${tenant.clientId}`, { data: { email, otp: String(100000 + i) } })).status())
    }
    expect(statuses.at(-1), `statuses ${statuses}`).toBe(429)
    expect(statuses.filter((s) => s === 401).length).toBeLessThanOrEqual(10)
  })

  test('I-SGN-41 I: another tenant cannot verify the address with the code', async ({ operator }) => {
    const [a, b] = [await liveTenant(operator), await liveTenant(operator)]
    const username = uniqueName('qa-xt')
    const { email, code: emailed } = await signUpByApi(a, username)
    // The same address signs up in the other tenant too; the first tenant's code does not verify it.
    await signUpByApi(b, username)
    const crossed = await (await b.newApi()).post(`/api/v1/email-verification/verify?client_id=${b.clientId}`, { data: { email, otp: emailed } })
    expect(crossed.status()).toBe(401)
    const own = await (await a.newApi()).post(`/api/v1/email-verification/verify?client_id=${a.clientId}`, { data: { email, otp: emailed } })
    expect(own.status()).toBe(200)
  })

  test('I-SGN-42 J: reload keeps the address and empties the code; Back to login leaves without a request', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email, code: emailed } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await code(page).fill(emailed)
    await expectNoWrite(page, VERIFY, () => page.reload(), () => expect(page.getByRole('heading', { name: 'Verify your email' })).toBeVisible())
    await expect(page.getByText(email)).toBeVisible()
    await expect(code(page)).toHaveValue('')
    await page.getByRole('button', { name: 'Back to login' }).click()
    await expect(page).toHaveURL(`${tenant.origin}/login`)
  })

  test('I-SGN-43 K: keyboard-only verification; axe and raw keys on the page and its success state', async ({ page, operator }) => {
    const tenant = await liveTenant(operator)
    const { email, code: emailed } = await signUpByApi(tenant, uniqueName('qa-verify'))
    await openVerification(page, tenant, email)
    await expectAccessible(page, '/email-verification')
    await expectNoRawTranslationKeys(page, '/email-verification')
    await verify(page).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByText('Code is required')).toBeVisible()
    await expectAccessible(page, '/email-verification with an error')
    await code(page).focus()
    await page.keyboard.type(emailed)
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Email verified' })).toBeVisible()
    await expectAccessible(page, '/email-verification verified')
    await expectNoRawTranslationKeys(page, '/email-verification verified')
  })
})

test.describe('sign-up API contract the form relies on', () => {
  test('I-SGN-44 B: the API refuses a sign-up with nothing in it, field by field', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const res = await (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, { data: {} })
    expect(res.status()).toBe(400)
    expect((await res.json()).details).toMatchObject({ username: expect.any(String), password: expect.any(String) })
    void REGISTER
  })

  test('I-SGN-45 D: the API takes a 255-character username and refuses 256', async ({ operator }) => {
    const tenant = await liveTenant(operator)
    const post = async (username: string) =>
      (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, { data: { username, email: `${uniqueName('qa-len')}@e2e.test`, password: SIGNUP_PASSWORD } })
    expect((await post('u'.repeat(255))).status()).toBe(201)
    expect((await post('u'.repeat(256))).status()).toBe(400)
    expect((await post('józef')).status()).toBe(400)
    // AUN-023: a blank username is "not given": the server derives one from the email.
    expect((await post('   ')).status()).toBe(201)
    // With neither a username nor an email there is nothing to derive it from.
    const noEmail = await (await tenant.newApi()).post(`/api/v1/register?client_id=${tenant.clientId}`, { data: { username: '   ', password: SIGNUP_PASSWORD } })
    expect(noEmail.status()).toBe(400)
  })
})
