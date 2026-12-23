import { expect, pageFetch, knownBug, test, toast, uniquePhone, type CreatedUser } from '../../../lib/qa/fixtures'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import { allowSmsAndEmail, apiSession, apiSessionNoMfa, loggedOtp, logMark, signIn, statusOf } from './mfa'
import { MailSink } from './mail'

// Identity › MFA › text message (SMS) and email one-time codes.
//
// The tenant's policy does not allow either method by default, and the stack has
// no SMS or mail provider. So this file (serial: the tenant policy and the mail
// sink are shared state) enables both methods for its duration, points the
// tenant's email delivery at a local SMTP sink and reads the SMS codes the
// development build logs (MAINTAINERD_DEV_LOG_OTP), exactly as a person would
// read their phone and inbox.

test.describe.configure({ mode: 'serial' })
test.setTimeout(120_000)

const sink = new MailSink()
let restorePolicy: () => Promise<void>

test.beforeAll(async ({ operator }) => {
  restorePolicy = await allowSmsAndEmail(operator)
  await sink.start()
  await sink.configure(operator)
})

test.afterAll(async () => {
  await restorePolicy?.()
  await sink.stop()
})

const SMS_ENROLL = { method: 'POST', path: '/api/v1/mfa/sms/enroll' } as const
const SMS_VERIFY = { method: 'POST', path: '/api/v1/mfa/sms/verify' } as const
const SMS_REMOVE = { method: 'DELETE', path: '/api/v1/mfa/sms' } as const
const EMAIL_ENROLL = { method: 'POST', path: '/api/v1/mfa/email-otp/enroll' } as const
const EMAIL_VERIFY = { method: 'POST', path: '/api/v1/mfa/email-otp/verify' } as const
const EMAIL_REMOVE = { method: 'DELETE', path: '/api/v1/mfa/email-otp' } as const
const serverError = { status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'internal_error', message: 'Internal server error' }) }

type Page = import('@playwright/test').Page

const fieldError = (page: Page, textbox: import('@playwright/test').Locator) => page.getByRole('group').filter({ has: textbox }).getByRole('alert')

/** Runs the SMS wizard up to the code step and returns the phone and the code the server logged. */
async function smsToCodeStep(page: Page, phone = uniquePhone().e164): Promise<{ phone: string; code: string }> {
  await page.goto('/account/mfa/sms')
  const mark = logMark()
  await page.getByRole('textbox', { name: 'Phone number' }).fill(phone)
  await page.getByRole('button', { name: 'Send verification code' }).click()
  await expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible()
  return { phone, code: await loggedOtp('MFA enrollment OTP not delivered', mark) }
}

async function emailToCodeStep(page: Page, address: string): Promise<{ code: string }> {
  await page.goto('/account/mfa/email-otp')
  const before = sink.mails.length
  await page.getByRole('textbox', { name: 'Email address' }).fill(address)
  await page.getByRole('button', { name: 'Send verification code' }).click()
  await expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible()
  return { code: await sink.codeFor(address, before) }
}

/** Signs a user in and returns it; their session is acr=1 (the password alone). */
async function signedIn(page: Page, readyUser: (o: { label: string }) => Promise<CreatedUser>, label: string): Promise<CreatedUser> {
  const user = await readyUser({ label })
  await signIn(page, user)
  return user
}

test.describe('SMS', () => {
  test('I-MFA-14 enrol by text message, then remove it with a step-up code sent to the phone', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-sms')
    await page.goto('/account/mfa')
    await page.getByRole('button', { name: /Text message/ }).click()
    const phone = uniquePhone().e164
    const mark = logMark()
    await page.getByRole('textbox', { name: 'Phone number' }).fill(phone)
    await page.getByRole('button', { name: 'Send verification code' }).click()
    await expect(toast(page, 'Verification code sent to your phone')).toBeVisible()
    await expect(page.getByText(`Enter the 6-digit code sent to ${phone}.`)).toBeVisible()
    const code = await loggedOtp('MFA enrollment OTP not delivered', mark)
    await page.getByRole('textbox', { name: 'Verification code' }).fill(code)
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(toast(page, 'SMS authentication enabled')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/mfa$/)
    await expect(page.getByRole('button', { name: /Text message/ })).toContainText('Active')

    // The account now holds a factor, so read the status from the signed-in browser.
    const status = await pageFetch(page, 'GET', '/api/v1/mfa/status')
    expect((status.body as { data: { is_sms_available: boolean } }).data.is_sms_available).toBe(true)

    // Remove: the account now holds a factor, so the removal asks for a step-up with it.
    await page.goto('/account/mfa/sms')
    await expect(page.getByText('SMS authentication is active')).toBeVisible()
    await page.getByRole('button', { name: 'Remove SMS authentication' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(dialog).toBeVisible()
    const stepMark = logMark()
    await dialog.getByRole('button', { name: 'Send code to my phone' }).click()
    await expect(dialog.getByRole('button', { name: 'Resend code' })).toBeVisible()
    await dialog.getByRole('textbox', { name: 'Text message code' }).fill(await loggedOtp('MFA step-up OTP not delivered', stepMark))
    await dialog.getByRole('button', { name: 'Verify' }).click()
    await expect(toast(page, 'SMS authentication removed')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/mfa$/)

    const after = await apiSessionNoMfa(user)
    try {
      expect(await statusOf(after)).toMatchObject({ is_sms_available: false })
    } finally {
      await after.dispose()
    }
  })

  test('I-MFA-60 required: with no phone, or fewer than 6 code digits, the buttons stay disabled and nothing is sent; the API names the missing fields', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-sms-b')
    await page.goto('/account/mfa/sms')
    const send = page.getByRole('button', { name: 'Send verification code' })
    await expectNoWrite(page, SMS_ENROLL, () => send.click({ force: true }), () => expect(send).toBeDisabled())
    await page.getByRole('textbox', { name: 'Phone number' }).fill('   ')
    await expectNoWrite(page, SMS_ENROLL, () => send.click({ force: true }), () => expect(send).toBeDisabled())

    const { phone } = await smsToCodeStep(page)
    const verify = page.getByRole('button', { name: 'Verify & enable' })
    await expectNoWrite(page, SMS_VERIFY, () => verify.click({ force: true }), () => expect(verify).toBeDisabled())
    await page.getByRole('textbox', { name: 'Verification code' }).fill('12345')
    await expectNoWrite(page, SMS_VERIFY, () => verify.click({ force: true }), () => expect(verify).toBeDisabled())
    void phone

    const session = await apiSessionNoMfa(user)
    try {
      for (const [url, body, message] of [
        ['/api/v1/mfa/sms/enroll', {}, 'Phone is required'],
        ['/api/v1/mfa/sms/verify', {}, 'Phone is required'],
        ['/api/v1/mfa/sms/verify', { phone: '+12025550143' }, 'Code is required'],
      ] as const) {
        const res = await session.call('POST', url, body)
        expect(res.status, `${url} ${JSON.stringify(body)}`).toBe(400)
        expect(JSON.stringify(res.body)).toContain(message)
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-24 format: a phone that is not a number is refused on the field and no code is sent; the code takes digits only', async ({ page, readyUser }) => {
    await signedIn(page, readyUser, 'qa-sms-c')
    await page.goto('/account/mfa/sms')
    const phone = page.getByRole('textbox', { name: 'Phone number' })
    for (const bad of ['not-a-phone', '12', '+1 (555', '++12025550143']) {
      await phone.fill(bad)
      await page.getByRole('button', { name: 'Send verification code' }).click()
      await expect(fieldError(page, phone), `phone ${JSON.stringify(bad)}`).toBeVisible()
      await expect(page.getByRole('textbox', { name: 'Verification code' })).toHaveCount(0)
    }
    // A wrong code on the code step is refused on the code field.
    await phone.fill(uniquePhone().e164)
    await page.getByRole('button', { name: 'Send verification code' }).click()
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.pressSequentially('1a2b3c4d5e6f')
    await expect(code).toHaveValue('123456')
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(fieldError(page, code)).toContainText(/invalid|expired/i)
    await expect(code).toHaveValue('123456')
  })

  test('I-MFA-25 boundaries: the page wants exactly 6 digits, the server takes 4 to 10 (3 and 11 are a format error)', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-sms-d')
    await smsToCodeStep(page)
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.fill('1234567890')
    await expect(code).toHaveValue('123456')

    const session = await apiSessionNoMfa(user)
    try {
      for (const [digits, format] of [[3, true], [4, false], [6, false], [10, false], [11, true]] as const) {
        const res = await session.call('POST', '/api/v1/mfa/sms/verify', { phone: '+12025550143', code: '1'.repeat(digits) })
        const text = JSON.stringify(res.body)
        expect(res.status, `${digits} digits: ${text}`).toBeGreaterThanOrEqual(400)
        if (format) expect(res.status, `${digits} digits: ${text}`).toBe(400)
        // A well-formed code reaches the lookup: refused as wrong or for a phone that has nothing pending, not as a format.
        else expect(text, `${digits} digits`).not.toMatch(/Code must|length/i)
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-26 double click on Send verification code and on Verify & enable: one write each', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    await signedIn(page, readyUser, 'qa-sms-f')
    await page.goto('/account/mfa/sms')
    const mark = logMark()
    await page.getByRole('textbox', { name: 'Phone number' }).fill(uniquePhone().e164)
    await expectExactlyOneWrite(
      page,
      SMS_ENROLL,
      () => page.getByRole('button', { name: 'Send verification code' }).dblclick(),
      () => expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible(),
    )
    const code = await loggedOtp('MFA enrollment OTP not delivered', mark)
    await page.getByRole('textbox', { name: 'Verification code' }).fill(code)
    await expectExactlyOneWrite(
      page,
      SMS_VERIFY,
      () => page.getByRole('button', { name: 'Verify & enable' }).dblclick(),
      () => expect(toast(page, 'SMS authentication enabled')).toBeVisible(),
    )
  })

  test('I-MFA-27 server error: a 500 on send and on verify is shown on the field with the values kept and no success claimed; a wrong code is a 4xx on the field', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-sms-g')
    await page.goto('/account/mfa/sms')
    const phone = page.getByRole('textbox', { name: 'Phone number' })
    const number = uniquePhone().e164
    await phone.fill(number)
    await page.route('**/api/v1/mfa/sms/enroll', (route) => route.fulfill(serverError))
    await page.getByRole('button', { name: 'Send verification code' }).click()
    await expect(fieldError(page, phone)).toBeVisible()
    await expect(phone).toHaveValue(number)
    await expect(page.getByRole('button', { name: 'Send verification code' })).toBeEnabled()
    await expect(toast(page, 'Verification code sent to your phone')).toHaveCount(0)
    await page.unroute('**/api/v1/mfa/sms/enroll')

    await page.getByRole('button', { name: 'Send verification code' }).click()
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.fill('123456')
    await page.route('**/api/v1/mfa/sms/verify', (route) => route.fulfill(serverError))
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(fieldError(page, code)).toBeVisible()
    await expect(code).toHaveValue('123456')
    await expect(toast(page, 'SMS authentication enabled')).toHaveCount(0)
    await page.unroute('**/api/v1/mfa/sms/verify')

    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(fieldError(page, code)).toContainText(/invalid|expired/i)
    const session = await apiSessionNoMfa(user)
    try {
      expect((await statusOf(session)).is_sms_available).toBe(false)
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-51 double click on the Remove confirmation for SMS: one DELETE', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    // A user who signed in with the authenticator holds a fresh step-up, so the removal needs no dialog.
    const user = await readyUser({ label: 'qa-sms-f2', totp: true })
    await signIn(page, user)
    await enrolSmsViaApi(user)
    await page.goto('/account/mfa/sms')
    await page.getByRole('button', { name: 'Remove SMS authentication' }).click()
    await expectExactlyOneWrite(
      page,
      SMS_REMOVE,
      () => page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).dblclick(),
      () => expect(toast(page, 'SMS authentication removed')).toBeVisible(),
    )
  })
})

test.describe('email one-time code', () => {
  test('I-MFA-15 enrol by email (the code arrives by mail), then remove it with a step-up code sent to the address', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-mail')
    await page.goto('/account/mfa')
    await page.getByRole('button', { name: /Email OTP/ }).click()
    // The field starts with the account's own address.
    const field = page.getByRole('textbox', { name: 'Email address' })
    await expect(field).toHaveValue(user.email)
    const before = sink.mails.length
    await page.getByRole('button', { name: 'Send verification code' }).click()
    await expect(toast(page, 'Verification code sent to your email')).toBeVisible()
    await expect(page.getByText(`Enter the 6-digit code sent to ${user.email}.`)).toBeVisible()
    await page.getByRole('textbox', { name: 'Verification code' }).fill(await sink.codeFor(user.email, before))
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(toast(page, 'Email OTP authentication enabled')).toBeVisible()
    await expect(page.getByRole('button', { name: /Email OTP/ })).toContainText('Active')

    await page.goto('/account/mfa/email-otp')
    await page.getByRole('button', { name: 'Remove Email OTP authentication' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    const stepBefore = sink.mails.length
    await dialog.getByRole('button', { name: 'Send code to my email' }).click()
    await expect(dialog.getByRole('button', { name: 'Resend code' })).toBeVisible()
    await dialog.getByRole('textbox', { name: 'Email OTP code' }).fill(await sink.codeFor(user.email, stepBefore))
    await dialog.getByRole('button', { name: 'Verify' }).click()
    await expect(toast(page, 'Email OTP authentication removed')).toBeVisible()
    const after = await apiSessionNoMfa(user)
    try {
      expect(await statusOf(after)).toMatchObject({ is_email_otp_available: false })
    } finally {
      await after.dispose()
    }
  })

  test('I-MFA-31 required: an empty address or fewer than 6 code digits disables the buttons; the API names the missing fields', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-mail-b')
    await page.goto('/account/mfa/email-otp')
    const field = page.getByRole('textbox', { name: 'Email address' })
    await field.fill('')
    const send = page.getByRole('button', { name: 'Send verification code' })
    await expectNoWrite(page, EMAIL_ENROLL, () => send.click({ force: true }), () => expect(send).toBeDisabled())

    await emailToCodeStep(page, user.email)
    const verify = page.getByRole('button', { name: 'Verify & enable' })
    await page.getByRole('textbox', { name: 'Verification code' }).fill('123')
    await expectNoWrite(page, EMAIL_VERIFY, () => verify.click({ force: true }), () => expect(verify).toBeDisabled())

    const session = await apiSessionNoMfa(user)
    try {
      for (const [url, body, message] of [
        ['/api/v1/mfa/email-otp/enroll', {}, 'Email is required'],
        ['/api/v1/mfa/email-otp/verify', {}, 'Email is required'],
        ['/api/v1/mfa/email-otp/verify', { email: user.email }, 'Code is required'],
      ] as const) {
        const res = await session.call('POST', url, body)
        expect(res.status, `${url} ${JSON.stringify(body)}`).toBe(400)
        expect(JSON.stringify(res.body)).toContain(message)
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-61 format: an address that is not an email is refused (page or server) and no mail is sent; a wrong code is refused on the field', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-mail-c')
    await page.goto('/account/mfa/email-otp')
    const field = page.getByRole('textbox', { name: 'Email address' })
    const bads = ['not-an-email', 'a@', '@e2e.test', 'a b@e2e.test']
    for (const bad of bads) {
      await field.fill(bad)
      await page.getByRole('button', { name: 'Send verification code' }).click()
      await expect(fieldError(page, field), `email ${JSON.stringify(bad)}`).toBeVisible()
      await expect(page.getByRole('textbox', { name: 'Verification code' })).toHaveCount(0)
    }
    // The sink is the tenant's mail for every parallel spec (security notices
    // land there too), so only mail to the refused addresses counts.
    expect(sink.mails.filter((m) => bads.includes(m.to))).toEqual([])

    await emailToCodeStep(page, user.email)
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.fill('000000')
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(fieldError(page, code)).toContainText(/invalid|expired|incorrect/i)
  })

  test('I-MFA-62 boundaries: an address of 254 characters is accepted by the server, 255 is refused; the code is 4 to 10 on the server, 6 on the page', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-mail-d')
    const session = await apiSessionNoMfa(user)
    try {
      const long = (total: number) => {
        // 64-character local part, then dot-separated labels of at most 63.
        const domain = total - 65
        const labels = [63, 63, domain - 126 - 2]
        return `${'l'.repeat(64)}@${labels.map((n) => 'd'.repeat(n)).join('.')}`
      }
      const ok = long(254)
      const tooLong = long(255)
      expect(ok).toHaveLength(254)
      expect(tooLong).toHaveLength(255)
      const refused = await session.call('POST', '/api/v1/mfa/email-otp/enroll', { email: tooLong })
      expect(refused.status, JSON.stringify(refused.body)).toBe(400)
      const accepted = await session.call('POST', '/api/v1/mfa/email-otp/enroll', { email: ok })
      expect(accepted.status, JSON.stringify(accepted.body)).toBe(200)
      // The code: 3 and 11 digits are a format error, 4 to 10 reach the check.
      for (const [digits, format] of [[3, true], [4, false], [10, false], [11, true]] as const) {
        const res = await session.call('POST', '/api/v1/mfa/email-otp/verify', { email: ok, code: '1'.repeat(digits) })
        expect(res.status, `${digits} digits`).toBeGreaterThanOrEqual(400)
        const text = JSON.stringify(res.body)
        if (format) expect(text, `${digits} digits`).toMatch(/Code|length/i)
        else expect(text, `${digits} digits`).not.toMatch(/must be|length/i)
      }
    } finally {
      await session.dispose()
    }
    await emailToCodeStep(page, user.email)
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.fill('1234567890')
    await expect(code).toHaveValue('123456')
  })

  test('I-MFA-49 double click on Send verification code and on Verify & enable (email): one write each', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await signedIn(page, readyUser, 'qa-mail-f')
    await page.goto('/account/mfa/email-otp')
    const before = sink.mails.length
    await expectExactlyOneWrite(
      page,
      EMAIL_ENROLL,
      () => page.getByRole('button', { name: 'Send verification code' }).dblclick(),
      () => expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible(),
    )
    await page.getByRole('textbox', { name: 'Verification code' }).fill(await sink.codeFor(user.email, before))
    await expectExactlyOneWrite(
      page,
      EMAIL_VERIFY,
      () => page.getByRole('button', { name: 'Verify & enable' }).dblclick(),
      () => expect(toast(page, 'Email OTP authentication enabled')).toBeVisible(),
    )
  })

  test('I-MFA-50 server error: a 500 on send and on verify (email) is shown on the field, values kept, no success claimed', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-mail-g')
    await page.goto('/account/mfa/email-otp')
    const field = page.getByRole('textbox', { name: 'Email address' })
    await page.route('**/api/v1/mfa/email-otp/enroll', (route) => route.fulfill(serverError))
    await page.getByRole('button', { name: 'Send verification code' }).click()
    await expect(fieldError(page, field)).toBeVisible()
    await expect(field).toHaveValue(user.email)
    await expect(toast(page, 'Verification code sent to your email')).toHaveCount(0)
    await page.unroute('**/api/v1/mfa/email-otp/enroll')

    await page.getByRole('button', { name: 'Send verification code' }).click()
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.fill('123456')
    await page.route('**/api/v1/mfa/email-otp/verify', (route) => route.fulfill(serverError))
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(fieldError(page, code)).toBeVisible()
    await expect(code).toHaveValue('123456')
    await expect(toast(page, 'Email OTP authentication enabled')).toHaveCount(0)
  })

  test('I-MFA-52 double click on the Remove confirmation for email OTP: one DELETE', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-mail-f2', totp: true })
    await signIn(page, user)
    await enrolEmailViaApi(user)
    await page.goto('/account/mfa/email-otp')
    await page.getByRole('button', { name: 'Remove Email OTP authentication' }).click()
    await expectExactlyOneWrite(
      page,
      EMAIL_REMOVE,
      () => page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).dblclick(),
      () => expect(toast(page, 'Email OTP authentication removed')).toBeVisible(),
    )
  })
})

test.describe('isolation', () => {
  test('I-MFA-58 a pending SMS or email enrolment belongs to its user: another user cannot confirm it with the right code', async ({ readyUser }) => {
    const a = await readyUser({ label: 'qa-iso-s1' })
    const c = await readyUser({ label: 'qa-iso-s3' })
    const b = await readyUser({ label: 'qa-iso-s2' })
    const sa = await apiSessionNoMfa(a)
    const sc = await apiSessionNoMfa(c)
    const sb = await apiSessionNoMfa(b)
    try {
      const phone = uniquePhone().e164
      const mark = logMark()
      expect((await sa.call('POST', '/api/v1/mfa/sms/enroll', { phone })).status).toBe(200)
      const smsCode = await loggedOtp('MFA enrollment OTP not delivered', mark)
      const stolenSms = await sb.call('POST', '/api/v1/mfa/sms/verify', { phone, code: smsCode })
      expect(stolenSms.status).toBeGreaterThanOrEqual(400)

      const before = sink.mails.length
      expect((await sc.call('POST', '/api/v1/mfa/email-otp/enroll', { email: c.email })).status).toBe(200)
      const mailCode = await sink.codeFor(c.email, before)
      const stolenMail = await sb.call('POST', '/api/v1/mfa/email-otp/verify', { email: c.email, code: mailCode })
      expect(stolenMail.status).toBeGreaterThanOrEqual(400)

      // Nothing was enabled for B, and the owners can still finish their own enrolments.
      expect(await statusOf(sb)).toMatchObject({ is_sms_available: false, is_email_otp_available: false })
      expect((await sa.call('POST', '/api/v1/mfa/sms/verify', { phone, code: smsCode })).status).toBe(200)
      expect((await sc.call('POST', '/api/v1/mfa/email-otp/verify', { email: c.email, code: mailCode })).status).toBe(200)
    } finally {
      await sa.dispose()
      await sb.dispose()
      await sc.dispose()
    }
  })
})

test.describe('a11y and copy', () => {
  test('I-MFA-28 axe: SMS and email pages in every state, and the step-up dialog', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-a11y2' })
    await signIn(page, user)
    await page.goto('/account/mfa/sms')
    await expectAccessible(page, 'sms setup')
    await smsToCodeStep(page)
    await expectAccessible(page, 'sms code step')
    await emailToCodeStep(page, user.email)
    await expectAccessible(page, 'email code step')
    await page.goto('/account/mfa/email-otp')
    await expectAccessible(page, 'email setup')

    // The step-up dialog with a text-message factor on the account (the session is acr=1).
    await enrolSmsViaApi(user)
    await page.goto('/account/mfa/sms')
    await page.getByRole('button', { name: 'Remove SMS authentication' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(dialog.getByRole('button', { name: 'Send code to my phone' })).toBeVisible()
    await expectAccessible(page, 'step-up dialog (sms)')
  })

  test('I-MFA-29 no raw translation keys on the SMS and email pages, their errors and the step-up dialog', async ({ page, readyUser }) => {
    const user = await signedIn(page, readyUser, 'qa-i18n2')
    await page.goto('/account/mfa/sms')
    await expectNoRawTranslationKeys(page, 'sms setup')
    await page.getByRole('textbox', { name: 'Phone number' }).fill('nope')
    await page.getByRole('button', { name: 'Send verification code' }).click()
    await expect(page.getByRole('alert').filter({ hasText: /\w/ }).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'sms error')
    await smsToCodeStep(page)
    await expectNoRawTranslationKeys(page, 'sms code step')
    await page.goto('/account/mfa/email-otp')
    await expectNoRawTranslationKeys(page, 'email setup')
    await emailToCodeStep(page, user.email)
    await expectNoRawTranslationKeys(page, 'email code step')
    await enrolSmsViaApi(user)
    await page.goto('/account/mfa/sms')
    await page.getByRole('button', { name: 'Remove SMS authentication' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(page.getByRole('dialog', { name: "Confirm it's you" }).getByRole('button', { name: 'Send code to my phone' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'step-up dialog (sms)')
  })
})

async function enrolSmsViaApi(user: CreatedUser): Promise<void> {
  const session = await apiSession(user)
  try {
    const phone = uniquePhone().e164
    const mark = logMark()
    expect((await session.call('POST', '/api/v1/mfa/sms/enroll', { phone })).status).toBe(200)
    const code = await loggedOtp('MFA enrollment OTP not delivered', mark)
    expect((await session.call('POST', '/api/v1/mfa/sms/verify', { phone, code })).status).toBe(200)
  } finally {
    await session.dispose()
  }
}

async function enrolEmailViaApi(user: CreatedUser): Promise<void> {
  const session = await apiSession(user)
  try {
    const before = sink.mails.length
    expect((await session.call('POST', '/api/v1/mfa/email-otp/enroll', { email: user.email })).status).toBe(200)
    const code = await sink.codeFor(user.email, before)
    expect((await session.call('POST', '/api/v1/mfa/email-otp/verify', { email: user.email, code })).status).toBe(200)
  } finally {
    await session.dispose()
  }
}
