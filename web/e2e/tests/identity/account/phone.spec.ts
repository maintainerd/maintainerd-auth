import { randomInt } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast, uniquePhone } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { signInToIdentity } from './account'
import { logMark, phoneCodeAfter } from './phoneOtp'
import { fieldError, openSecurity } from './security'

// Identity › Account and profile › verify phone (/account/phone, docs/qa/README.md I-ACC-24,
// inventory §28). The code is read from the stack's log (phoneOtp.ts), so the file runs serially.

test.describe.configure({ mode: 'serial' })
test.setTimeout(120_000)

const SEND = { method: 'POST', path: '/api/v1/account/phone/send-verification' } as const
const VERIFY = { method: 'POST', path: '/api/v1/account/phone/verify' } as const

test('I-ACC-24 verify a phone: send, wrong code, resend throttle, confirm, taken by another account, 500, keyboard, axe, no raw keys', async ({ page, readyUser, operator, browser }) => {
  const user = await readyUser({ label: 'qa-ph' })
  const other = await readyUser({ label: 'qa-pho' })
  await signInToIdentity(page, user)
  await page.goto('/account/phone')
  const phone = page.getByRole('textbox', { name: 'Phone number' })
  const send = page.getByRole('button', { name: 'Send code' })
  await expect(phone).toBeVisible()
  await expectAccessible(page, 'verify phone')
  await expectNoRawTranslationKeys(page, 'verify phone')

  // B: no number, no request: the button stays disabled.
  await expect(send).toBeDisabled()

  // C: a value that is not a phone number is refused and shown on the field.
  await phone.fill('12')
  await expectExactlyOneWrite(page, SEND, () => send.click(), () => expect(fieldError(page, 'Phone number')).toBeVisible())
  await expect(page.getByRole('textbox', { name: 'Verification code' })).toHaveCount(0)
  await expectNoRawTranslationKeys(page, 'phone error')
  await expectAccessible(page, 'verify phone with an error')

  // G: a 500 is shown and claims nothing.
  const number = uniquePhone().e164
  await phone.fill(number)
  await page.route(/\/api\/v1\/account\/phone\/send-verification/, (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }))
  await send.click()
  await expect(fieldError(page, 'Phone number')).toHaveText('Boom from the server')
  await expect(toast(page, 'Verification code sent to your phone')).toHaveCount(0)
  await expect(send).toBeEnabled()
  await page.unroute(/\/api\/v1\/account\/phone\/send-verification/)

  // One click sends the code.
  const mark = logMark()
  await expectExactlyOneWrite(page, SEND, () => send.click(), () => expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible())
  const code = await phoneCodeAfter(mark)
  await expect(toast(page, 'Verification code sent to your phone')).toBeVisible()
  await expectAccessible(page, 'verify phone code step')

  // Isolation: another signed-in account cannot confirm this number with this code.
  const intruder = await (await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': `10.55.${randomInt(1, 255)}.${randomInt(1, 255)}` } })).newPage()
  await signInToIdentity(intruder, other)
  expect((await pageFetch(intruder, 'POST', '/api/v1/account/phone/verify', { phone: number, code })).status).toBe(401)
  expect((await operator.getUser(other.id)).is_phone_verified).toBe(false)

  // A wrong code is refused on its field; the real one is still good afterwards.
  const field = page.getByRole('textbox', { name: 'Verification code' })
  await field.fill(code === '000000' ? '111111' : '000000')
  await page.getByRole('button', { name: 'Verify' }).click()
  await expect(fieldError(page, 'Verification code')).toBeVisible()
  expect((await operator.getUser(user.id)).is_phone_verified).toBe(false)

  // A resend inside the minute is throttled and says so.
  await page.getByRole('button', { name: 'Resend' }).click()
  await expect(fieldError(page, 'Phone number')).toBeVisible()

  // Confirm by keyboard: the number is saved verified, as entered.
  await field.fill(code)
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: 'Verify' })).toBeFocused()
  await expectExactlyOneWrite(page, VERIFY, () => page.keyboard.press('Enter'), () => expect(toast(page, 'Phone number verified')).toBeVisible())
  await expect(page.getByText('Your phone is verified')).toBeVisible()
  await expectNoRawTranslationKeys(page, 'phone verified')
  await expectAccessible(page, 'phone verified')
  const saved = await operator.getUser(user.id)
  expect(saved.is_phone_verified).toBe(true)
  expect(saved.phone).toBe(number)

  // E: the number is taken now: another account cannot verify it, and the field says so.
  await intruder.goto('/account/phone')
  await intruder.getByRole('textbox', { name: 'Phone number' }).fill(number)
  const mark3 = logMark()
  await intruder.getByRole('button', { name: 'Send code' }).click()
  const code3 = await phoneCodeAfter(mark3)
  await intruder.getByRole('textbox', { name: 'Verification code' }).fill(code3)
  await intruder.getByRole('button', { name: 'Verify' }).click()
  await expect(fieldError(intruder, 'Verification code')).toBeVisible()
  expect((await operator.getUser(other.id)).is_phone_verified).toBe(false)

  // J: a reload mid-flow starts over and writes nothing.
  await expectNoWrite(intruder, VERIFY, () => intruder.reload(), () => expect(intruder.getByRole('textbox', { name: 'Phone number' })).toHaveValue(''))
  expect((await operator.getUser(other.id)).is_phone_verified).toBe(false)
  await intruder.context().close()
})

test('I-ACC-25 a double click on a button that is not a form submit sends one request: send code, send reset link', async ({ page, readyUser }) => {
  knownBug('UIX-306', 'identity buttons accept a second click while the request is in flight (send code, reset link, delete profile)')
  const user = await readyUser({ label: 'qa-dbl' })
  await signInToIdentity(page, user)
  await page.goto('/account/phone')
  await page.getByRole('textbox', { name: 'Phone number' }).fill(uniquePhone().e164)
  await expectExactlyOneWrite(page, SEND, () => rapidClick(page.getByRole('button', { name: 'Send code' })), () => expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible())

  await openSecurity(page, 'password')
  await page.getByRole('button', { name: 'Forgot your current password?' }).click()
  await expectExactlyOneWrite(
    page,
    { method: 'POST', path: '/api/v1/forgot-password' },
    () => rapidClick(page.getByRole('button', { name: 'Send password reset link' })),
    () => expect(page.getByText('Check your email for a password reset link.')).toBeVisible(),
  )
})
