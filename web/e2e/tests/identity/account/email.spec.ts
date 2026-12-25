import { randomInt } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { signInToIdentity } from './account'
import { Mailbox, codeIn } from './mailbox'
import { canSignIn, fieldError, openSecurity } from './security'

// Identity › Account and profile › change email (two steps) and the reset link
// from the change-password page (docs/qa/README.md I-ACC-38, 19, 22, 23).
// The stack has no mail server: the tenant's email delivery is pointed at an
// SMTP sink the spec owns (mailbox.ts). The tenant has one email config, so the
// file runs serially in one worker.

test.describe.configure({ mode: 'serial' })
test.setTimeout(90_000)

const CHANGE = { method: 'POST', path: '/api/v1/account/email/change' } as const
const VERIFY = { method: 'POST', path: '/api/v1/account/email/verify' } as const

let box: Mailbox
test.beforeAll(async ({ operator }) => {
  box = new Mailbox()
  await box.start()
  await box.configure(operator)
})
test.afterAll(async () => {
  await box.stop()
})

const newEmail = (user: { username: string }) => `${uniqueName(user.username.slice(0, 12))}@e2e.test`

/** Fills step 1 and sends the code; returns the code the new address received. */
async function requestCode(page: import('@playwright/test').Page, user: { password: string }, email: string): Promise<string> {
  const since = box.mark()
  await page.getByRole('textbox', { name: 'New email address' }).fill(email)
  await page.getByRole('textbox', { name: 'Current password' }).fill(user.password)
  await page.getByRole('button', { name: 'Send verification code' }).click()
  await expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible()
  return codeIn(await box.waitFor(email, since))
}

test.describe('change email', () => {
  test('I-ACC-38 happy path: the code goes to the new address, confirming moves the account and tells the old address', async ({ page, readyUser, operator }) => {
    const user = await readyUser({ label: 'qa-em' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'email')
    const email = newEmail(user)
    const since = box.mark()
    const code = await requestCode(page, user, email)
    await expect(page.getByText(`Enter the 6-digit code we sent to ${email}`)).toBeVisible()
    // The address does not change until the code is entered.
    expect((await operator.getUser(user.id)).email).toBe(user.email)

    await page.getByRole('textbox', { name: 'Verification code' }).fill(code)
    await page.getByRole('button', { name: 'Confirm email' }).click()
    await expect(toast(page, 'Email address updated')).toBeVisible({ timeout: 20_000 })
    await expect(page).toHaveURL(/\/account\/security$/)
    expect((await operator.getUser(user.id)).email).toBe(email)
    // The previous address is told (the only signal its owner gets).
    await box.waitFor(user.email, since)
    // The code is single-use.
    expect((await pageFetch(page, 'POST', '/api/v1/account/email/verify', { otp: code })).status).toBeGreaterThanOrEqual(400)
    expect(await canSignIn(user.username, user.password)).toBe(true)
  })

  test('I-ACC-19 email rules: required, format, in use (any case), wrong password, code rules and a wrong code', async ({ page, readyUser, seedUser }) => {
    const user = await readyUser({ label: 'qa-emv' })
    const taken = await seedUser({ label: 'qa-emt' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'email')
    const email = page.getByRole('textbox', { name: 'New email address' })
    const password = page.getByRole('textbox', { name: 'Current password' })
    const send = page.getByRole('button', { name: 'Send verification code' })

    // B
    await expectNoWrite(page, CHANGE, () => send.click(), () => expect(fieldError(page, 'Current password')).toBeVisible())
    await expect(fieldError(page, 'New email address')).toHaveText('Email is required.')
    await expect(fieldError(page, 'Current password')).toHaveText('Current password is required.')
    await expect(email).toHaveAttribute('aria-invalid', 'true')

    // C: a host without a dot and text that is no address at all get the form's message on the field, never the browser's bubble.
    await password.fill(user.password)
    await email.fill('a@b')
    await expectNoWrite(page, CHANGE, () => send.click(), () => expect(fieldError(page, 'New email address')).toHaveText('Enter a valid email address.'))
    for (const bad of ['not-an-email', 'two words@e2e.test', '@e2e.test']) {
      await email.fill(bad)
      await expectNoWrite(page, CHANGE, () => send.click(), () => expect(fieldError(page, 'New email address')).toHaveText('Enter a valid email address.'))
      await expect(email).toHaveValue(bad)
      await expect(email).toHaveAttribute('aria-invalid', 'true')
    }

    // D: an address over the 254-character limit is refused by the server, on the field.
    await email.fill(`${'e'.repeat(64)}.${'f'.repeat(63)}.${'g'.repeat(63)}.${'h'.repeat(60)}@e2e.test`)
    await send.click()
    await expect(fieldError(page, 'New email address')).toBeVisible()
    await expect(send).toBeEnabled()

    // Wrong current password lands on its own field.
    await email.fill(newEmail(user))
    await password.fill('Not-The-Password-1!')
    await send.click()
    await expect(fieldError(page, 'Current password')).toHaveText('Current password is incorrect.')

    // E: in use, exactly and with other capitals.
    await password.fill(user.password)
    for (const used of [taken.email, taken.email.toUpperCase()]) {
      await email.fill(used)
      await send.click()
      await expect(fieldError(page, 'New email address'), used).toHaveText('That email address is already in use.')
    }

    // Step 2: code rules.
    const code = await requestCode(page, user, newEmail(user))
    const field = page.getByRole('textbox', { name: 'Verification code' })
    const confirm = page.getByRole('button', { name: 'Confirm email' })
    await expectNoWrite(page, VERIFY, () => confirm.click(), () => expect(fieldError(page, 'Verification code')).toHaveText('Enter the code from your email.'))
    await field.fill('12345')
    await expectNoWrite(page, VERIFY, () => confirm.click(), () => expect(fieldError(page, 'Verification code')).toHaveText('The code is 6 digits.'))
    const wrong = String(randomInt(100000, 999999)).replace(code, '000000')
    await field.fill(wrong === code ? '000000' : wrong)
    await confirm.click()
    await expect(fieldError(page, 'Verification code')).toHaveText('That code is incorrect or has expired.')
  })

  test('I-ACC-22 double click sends one request and one mail; a 500 is shown; another user cannot use the code; keyboard, axe, no raw keys, reload', async ({ page, readyUser, operator, browser }) => {
    const user = await readyUser({ label: 'qa-emd' })
    const intruder = await readyUser({ label: 'qa-emi' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'email')
    const email = page.getByRole('textbox', { name: 'New email address' })
    const password = page.getByRole('textbox', { name: 'Current password' })
    const send = page.getByRole('button', { name: 'Send verification code' })
    await expectAccessible(page, 'change email')
    await expectNoRawTranslationKeys(page, 'change email')

    // G: a 500 on send keeps the values and says so.
    const target = newEmail(user)
    await email.fill(target)
    await password.fill(user.password)
    await page.route('**/api/v1/account/email/change', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }))
    await send.click()
    await expect(page.getByRole('alert').filter({ hasText: 'Boom from the server' })).toBeVisible()
    await expect(email).toHaveValue(target)
    await expect(send).toBeEnabled()
    await expectAccessible(page, 'change email with a server error')
    await page.unroute('**/api/v1/account/email/change')

    // F: a double click sends one request and one mail.
    const since = box.mark()
    await expectExactlyOneWrite(page, CHANGE, () => rapidClick(send), () => expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible())
    const code = codeIn(await box.waitFor(target, since))
    expect(box.countFor(target, since)).toBe(1)
    await expectAccessible(page, 'confirm email code')
    await expectNoRawTranslationKeys(page, 'confirm email code')

    // I: another signed-in user cannot confirm this user's change with its code.
    const other = await (await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': `10.66.${randomInt(1, 255)}.${randomInt(1, 255)}` } })).newPage()
    await signInToIdentity(other, intruder)
    expect((await pageFetch(other, 'POST', '/api/v1/account/email/verify', { otp: code })).status).toBeGreaterThanOrEqual(400)
    expect((await operator.getUser(intruder.id)).email).toBe(intruder.email)
    expect((await operator.getUser(user.id)).email).toBe(user.email)
    await other.context().close()

    // J: reload on step 2 starts over; nothing is written.
    await page.reload()
    await expect(email).toBeVisible()
    expect((await operator.getUser(user.id)).email).toBe(user.email)

    // G (verify): a 500 on confirm is shown; K: the rest of the flow by keyboard.
    const code2 = await requestCode(page, user, target)
    expect(code2).not.toBe(code)
    const field = page.getByRole('textbox', { name: 'Verification code' })
    await page.route('**/api/v1/account/email/verify', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }))
    await field.fill(code2)
    await page.getByRole('button', { name: 'Confirm email' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Boom from the server' })).toBeVisible()
    await expect(field).toHaveValue(code2)
    expect((await operator.getUser(user.id)).email).toBe(user.email)
    await page.unroute('**/api/v1/account/email/verify')
    await field.focus()
    await expectExactlyOneWrite(page, VERIFY, async () => {
      await page.keyboard.press('Enter')
      await page.keyboard.press('Enter')
    }, () => expect(toast(page, 'Email address updated')).toBeVisible({ timeout: 20_000 }))
    expect((await operator.getUser(user.id)).email).toBe(target)
  })
})

test.describe('reset link from the change-password page', () => {
  test('I-ACC-23 the reset link goes to the account address; a 500 is shown; axe and no raw keys', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-rl' })
    await signInToIdentity(page, user)
    await openSecurity(page, 'password')
    await page.getByRole('button', { name: 'Forgot your current password?' }).click()
    const send = page.getByRole('button', { name: 'Send password reset link' })
    await expectAccessible(page, 'change password with the reset link')

    await page.route(/\/api\/v1\/forgot-password/, (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }))
    await send.click()
    await expect(page.getByRole('alert').filter({ hasText: /Boom from the server|Could not send password reset/ })).toBeVisible()
    await expect(page.getByText('Check your email for a password reset link.')).toHaveCount(0)
    await page.unroute(/\/api\/v1\/forgot-password/)

    const since = box.mark()
    await send.click()
    await expect(page.getByText('Check your email for a password reset link.')).toBeVisible()
    const mail = await box.waitFor(user.email, since)
    expect(mail.body).toMatch(/reset/i)
    await expectNoRawTranslationKeys(page, 'reset link sent')
  })
})
