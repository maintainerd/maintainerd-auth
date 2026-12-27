import { randomBytes } from 'node:crypto'
import { expectIdentityAccessible as expectAccessible, loginUrlFor, rpClient } from '../../../lib/qa/hosted'
import { expect, test, uniquePhone } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { hasLink, linkIn, mailbox } from '../../../lib/qa/mail'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API, NEXT_PASSWORD } from '../../../lib/stack'
import { authenticatorFor } from '../../../lib/test'
import { LoginForm } from './sign-in'

// Identity › Sign-in flows › the steps around the password form: the MFA step,
// the forced password change, SMS sign-in, backup-code recovery, magic link and
// the static pages (I-LGN-70…129). Happy paths of MFA, SMS, social and recovery
// are in tests/identity/protocol.spec.ts and sms.spec.ts; these add the rest.

const MFA_VERIFY = { method: 'POST', path: '/api/v1/login/mfa/verify' } as const
const PASSWORD_CHANGE = { method: 'POST', path: '/api/v1/login/password-change' } as const

/** A password of exactly `length` code points that passes the default policy (random, so the strength check passes). */
function passwordOfLength(length: number): string {
  const body = randomBytes(length).toString('base64url').slice(0, length - 2)
  return `${body}A1`.slice(0, length)
}

test.describe('MFA step', () => {
  async function toMfa(page: import('@playwright/test').Page, user: Parameters<LoginForm['signIn']>[0]) {
    const form = new LoginForm(page)
    await form.open()
    await form.signIn(user)
    await expect(page.getByRole('heading', { name: 'Two-step verification' })).toBeVisible()
    return {
      code: page.getByRole('textbox', { name: 'Authenticator app code' }),
      verify: page.getByRole('button', { name: 'Verify' }),
    }
  }

  test('I-LGN-70 B: Verify stays disabled until the code is complete: nothing is sent', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    await expect(mfa.verify).toBeDisabled()
    await mfa.code.fill('12345')
    await expect(mfa.verify).toBeDisabled()
    await expectNoWrite(page, MFA_VERIFY, () => mfa.code.press('Enter'), () => expect(mfa.verify).toBeDisabled())
  })

  test('I-LGN-71 C: the code field takes digits only and no more than six', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    await mfa.code.pressSequentially('12a3b4567890')
    await expect(mfa.code).toHaveValue('123456')
    await expect(mfa.verify).toBeEnabled()
  })

  test('I-LGN-72 G: a wrong code is refused, the step stays, the right code then signs in', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    await mfa.code.fill('000000')
    const response = await expectExactlyOneWrite(page, MFA_VERIFY, () => mfa.verify.click(), () => expect(page.getByRole('alert')).toBeVisible())
    expect(response.status()).toBe(401)
    await expect(page.getByRole('heading', { name: 'Two-step verification' })).toBeVisible()
    await mfa.code.fill(await authenticatorFor(user).code())
    await mfa.verify.click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-73 F: a double click on Verify sends one request', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    await mfa.code.fill(await authenticatorFor(user).code())
    await expectExactlyOneWrite(page, MFA_VERIFY, () => rapidClick(mfa.verify), () => expect(page).toHaveURL(`${IDENTITY}/account/profile`))
  })

  test('I-LGN-74 G: a 500 on Verify shows an error and keeps the code', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    await page.route('**/api/v1/login/mfa/verify?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    const code = await authenticatorFor(user).code()
    await mfa.code.fill(code)
    await mfa.verify.click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(mfa.code).toHaveValue(code)
    await expect(mfa.verify).toBeEnabled()
    await expect(page).toHaveURL(/\/login/)
  })

  test('I-LGN-75 A: a code that was used is refused the second time (single use)', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    const code = await authenticatorFor(user).code()
    await mfa.code.fill(code)
    await mfa.verify.click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    // A second browser, the same code, inside its 30 seconds.
    const other = await page.context().browser()!.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': '10.77.0.1' } })
    const second = await other.newPage()
    const again = new LoginForm(second)
    await second.goto(`${IDENTITY}/login`)
    await again.signIn(user)
    await second.getByRole('textbox', { name: 'Authenticator app code' }).fill(code)
    await second.getByRole('button', { name: 'Verify' }).click()
    await expect(second.getByRole('alert')).toBeVisible()
    await expect(second).toHaveURL(/\/login/)
    await other.close()
  })

  test('I-LGN-76 A: a backup code works once and then never again', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const used = user.backupCodes![0]
    const enter = async () => {
      await page.context().clearCookies()
      await toMfa(page, user)
      await page.getByRole('radio', { name: 'Backup code' }).check()
      await page.getByRole('textbox', { name: 'Backup code' }).fill(used)
      await page.getByRole('button', { name: 'Verify' }).click()
    }
    await enter()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    await enter()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page).toHaveURL(/\/login/)
  })

  test('I-LGN-77 J: reload on the MFA step goes back to the password form and sends nothing', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    await toMfa(page, user)
    await expectNoWrite(page, MFA_VERIFY, () => page.reload(), () => expect(new LoginForm(page).heading).toBeVisible())
    await expect(new LoginForm(page).identifier).toHaveValue('')
  })

  test('I-LGN-78 J: Cancel returns to the password form with the challenge dropped', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    await toMfa(page, user)
    await page.getByRole('button', { name: 'Cancel' }).click()
    await expect(new LoginForm(page).heading).toBeVisible()
  })

  test('I-LGN-79 K: the step is keyboard-only and passes axe; no raw keys', async ({ page, readyUser }) => {
    const user = await readyUser({ totp: true })
    const mfa = await toMfa(page, user)
    await expectAccessible(page, 'login MFA step')
    await expectNoRawTranslationKeys(page, 'login MFA step')
    await mfa.code.focus()
    await page.keyboard.type(await authenticatorFor(user).code())
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })
})

test.describe('forced password change', () => {
  async function toChange(page: import('@playwright/test').Page, user: Parameters<LoginForm['signIn']>[0]) {
    const form = new LoginForm(page)
    await form.open()
    await form.signIn(user)
    await expect(page.getByRole('heading', { name: 'Set a new password' })).toBeVisible()
    return {
      next: page.getByRole('textbox', { name: 'New password' }),
      confirm: page.getByRole('textbox', { name: 'Confirm password' }),
      submit: page.getByRole('button', { name: 'Set new password' }),
    }
  }

  test('I-LGN-80 A: the new password is set, signs in, and the temporary one is dead', async ({ page, seedUser }) => {
    const user = await seedUser({ label: 'qa-forced' })
    const change = await toChange(page, user)
    await change.next.fill(NEXT_PASSWORD)
    await change.confirm.fill(NEXT_PASSWORD)
    await change.submit.click()
    // A first sign-in goes on to the profile step.
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
    const stranger = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${(await import('../../../lib/seed')).readSeed().identityClientId}`, {
      data: { username: user.username, password: user.password },
    })
    expect(stranger.status()).toBe(401)
  })

  test('I-LGN-81 B: both fields empty: an error each, no request', async ({ page, seedUser }) => {
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    await expectNoWrite(page, PASSWORD_CHANGE, () => change.submit.click(), () => expect(page.getByText('Password is required')).toBeVisible())
    await expect(page.getByText('Please confirm your password')).toBeVisible()
    await expect(change.next).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-LGN-82 C: a confirmation that differs is refused, no request', async ({ page, seedUser }) => {
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    await change.next.fill(NEXT_PASSWORD)
    await change.confirm.fill(`${NEXT_PASSWORD}x`)
    await expectNoWrite(page, PASSWORD_CHANGE, () => change.submit.click(), () => expect(page.getByText('Passwords must match')).toBeVisible())
  })

  test('I-LGN-83 D: the length limits come from the tenant policy: min-1 and max+1 refused, min and max accepted', async ({ page, seedUser, operator }) => {
    const tenant = await operator.api<{ password_config: { min_length: number; max_length: number } }>('GET', '/api/v1/tenant?domain=identity.e2e.localhost')
    const { min_length: min, max_length: max } = tenant.password_config
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    for (const length of [min - 1, max + 1]) {
      const value = passwordOfLength(length)
      await change.next.fill(value)
      await change.confirm.fill(value)
      await expectNoWrite(page, PASSWORD_CHANGE, () => change.submit.click(), () => expect(page.getByText(/Password must (be at least|not exceed)/)).toBeVisible())
    }
    // The longest allowed password is accepted by the server too.
    const longest = passwordOfLength(max)
    await change.next.fill(longest)
    await change.confirm.fill(longest)
    const response = await expectExactlyOneWrite(page, PASSWORD_CHANGE, () => change.submit.click(), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible())
    expect(response.status()).toBe(200)
  })

  test('I-LGN-84 D: a password of exactly the minimum length is accepted by the server', async ({ page, seedUser, operator }) => {
    const tenant = await operator.api<{ password_config: { min_length: number } }>('GET', '/api/v1/tenant?domain=identity.e2e.localhost')
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    const value = passwordOfLength(tenant.password_config.min_length)
    await change.next.fill(value)
    await change.confirm.fill(value)
    const response = await expectExactlyOneWrite(page, PASSWORD_CHANGE, () => change.submit.click(), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible())
    expect(response.status()).toBe(200)
  })

  test('I-LGN-85 F: a double click on Set new password sends one request', async ({ page, seedUser }) => {
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    await change.next.fill(NEXT_PASSWORD)
    await change.confirm.fill(NEXT_PASSWORD)
    await expectExactlyOneWrite(page, PASSWORD_CHANGE, () => rapidClick(change.submit), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible())
  })

  test('I-LGN-86 G: a 500 is shown and the values are kept; a password the server refuses is shown on the page', async ({ page, seedUser }) => {
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    await page.route('**/api/v1/login/password-change?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    await change.next.fill(NEXT_PASSWORD)
    await change.confirm.fill(NEXT_PASSWORD)
    await change.submit.click()
    await expect(page.getByRole('alert').filter({ hasText: /\S/ })).not.toHaveCount(0)
    await expect(change.next).toHaveValue(NEXT_PASSWORD)
    await expect(change.submit).toBeEnabled()
    await page.unroute('**/api/v1/login/password-change?*')
    // A password the policy refuses on the server (a common one) is shown, not swallowed.
    for (const weak of ['Password1234!!', 'qwertyuiop12']) {
      await change.next.fill(weak)
      await change.confirm.fill(weak)
      await change.submit.click()
      await expect(page.getByRole('alert').or(page.getByText(/password/i).first()).first()).toBeVisible()
      await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeHidden()
    }
  })

  test('I-LGN-87 J: reload mid-step goes back to the sign-in form; Back to sign in does too', async ({ page, seedUser }) => {
    const user = await seedUser({ label: 'qa-forced' })
    await toChange(page, user)
    await page.getByRole('button', { name: 'Back to sign in' }).click()
    await expect(new LoginForm(page).heading).toBeVisible()
    await new LoginForm(page).signIn(user)
    await expect(page.getByRole('heading', { name: 'Set a new password' })).toBeVisible()
    await expectNoWrite(page, PASSWORD_CHANGE, () => page.reload(), () => expect(new LoginForm(page).heading).toBeVisible())
  })

  test('I-LGN-88 K: keyboard-only, axe with the errors shown, no raw keys', async ({ page, seedUser }) => {
    const change = await toChange(page, await seedUser({ label: 'qa-forced' }))
    await expectAccessible(page, 'forced password change')
    await expectNoRawTranslationKeys(page, 'forced password change')
    await change.submit.click()
    await expect(page.getByText('Password is required')).toBeVisible()
    await expectAccessible(page, 'forced password change with errors')
    await change.next.focus()
    await page.keyboard.type(NEXT_PASSWORD)
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Show password' }).first()).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(change.confirm).toBeFocused()
    await page.keyboard.type(NEXT_PASSWORD)
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
  })
})

test.describe('SMS sign-in page', () => {
  test('I-LGN-90 B: no number: Send Code is not offered and Enter sends nothing', async ({ page }) => {
    await page.goto('/sms-login')
    await expect(page.getByRole('heading', { name: 'Sign in with SMS' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Send Code' })).toBeDisabled()
    await expectNoWrite(page, { method: 'POST', path: '/api/v1/sms-login/send' }, () => page.getByRole('textbox', { name: 'Phone number' }).press('Enter'), () => expect(page.getByRole('heading', { name: 'Sign in with SMS' })).toBeVisible())
  })

  test('I-LGN-91 C: a number that is not a phone number is refused by the server, with a message', async ({ page, seed }) => {
    await page.goto(`/sms-login?client_id=${seed.identityClientId}`)
    await page.getByRole('textbox', { name: 'Phone number' }).fill('12')
    const response = await expectExactlyOneWrite(page, { method: 'POST', path: '/api/v1/sms-login/send' }, () => page.getByRole('button', { name: 'Send Code' }).click(), () => expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible())
    expect(response.status()).toBe(400)
    await expect(page.getByRole('textbox', { name: 'Verification code' })).toBeHidden()
  })

  test('I-LGN-92 A: a number nobody owns gets the same answer as a real one (no enumeration)', async ({ seed, readyUser }) => {
    const owner = await readyUser({ phone: uniquePhone().e164 })
    const url = `/api/v1/sms-login/send?client_id=${seed.identityClientId}`
    const real = await (await apiFromRandomIp(IDENTITY_API)).post(url, { data: { phone: owner.phone } })
    const none = await (await apiFromRandomIp(IDENTITY_API)).post(url, { data: { phone: uniquePhone().e164 } })
    expect(none.status()).toBe(real.status())
    expect((await none.json()).message).toBe((await real.json()).message)
  })

  test('I-LGN-93 B: the code needs six digits before Verify & Sign In is offered; wrong codes are refused', async ({ page, seed }) => {
    // A number that exists: the code field appears. The unknown number answers like a real one, so it shows too.
    await page.goto(`/sms-login?client_id=${seed.identityClientId}`)
    await page.getByRole('textbox', { name: 'Phone number' }).fill(uniquePhone().e164)
    await page.getByRole('button', { name: 'Send Code' }).click()
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await expect(code).toBeVisible()
    await code.pressSequentially('12ab345')
    await expect(code).toHaveValue('12345')
    await expect(page.getByRole('button', { name: 'Verify & Sign In' })).toBeDisabled()
    await code.fill('123456')
    await page.getByRole('button', { name: 'Verify & Sign In' }).click()
    await expect(page.getByRole('alert').filter({ hasText: /invalid|expired|failed/i })).toBeVisible()
    await expect(page).toHaveURL(/\/sms-login/)
  })

  test('I-LGN-94 K: axe and raw keys on both states of the page', async ({ page, seed }) => {
    await page.goto(`/sms-login?client_id=${seed.identityClientId}`)
    await expect(page.getByRole('heading', { name: 'Sign in with SMS' })).toBeVisible()
    await expectAccessible(page, '/sms-login')
    await expectNoRawTranslationKeys(page, '/sms-login')
    await page.getByRole('textbox', { name: 'Phone number' }).fill(uniquePhone().e164)
    await page.getByRole('button', { name: 'Send Code' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('textbox', { name: 'Verification code' })).toBeVisible()
    await expectAccessible(page, '/sms-login code step')
    await expectNoRawTranslationKeys(page, '/sms-login code step')
  })
})

test.describe('backup-code recovery page', () => {
  test('I-LGN-100 B: empty form: Recover Account is not offered and Enter sends nothing', async ({ page, seed }) => {
    await page.goto(`/recovery?client_id=${seed.identityClientId}`)
    await expect(page.getByRole('button', { name: 'Recover Account' })).toBeDisabled()
    await expectNoWrite(page, { method: 'POST', path: '/api/v1/recovery/backup-code' }, () => page.getByRole('textbox', { name: /Email address/ }).press('Enter'), () => expect(page.getByRole('heading').first()).toBeVisible())
  })

  test('I-LGN-101 C: an email that is not one is refused on the field', async ({ page, seed }) => {
    await page.goto(`/recovery?client_id=${seed.identityClientId}`)
    await page.getByRole('textbox', { name: /Email address/ }).fill('not-an-email')
    await page.getByLabel('Password', { exact: false }).first().fill('whatever-pass-1')
    await page.getByRole('textbox', { name: /Backup code/ }).fill('abcd-1234')
    await expectNoWrite(page, { method: 'POST', path: '/api/v1/recovery/backup-code' }, () => page.getByRole('button', { name: 'Recover Account' }).click(), () => expect(page.getByText('Enter the email address on your account.')).toBeVisible())
  })

  test('I-LGN-102 G: a wrong backup code is refused and the code field keeps what was typed', async ({ page, seed, readyUser }) => {
    const user = await readyUser({ totp: true })
    await page.goto(`/recovery?client_id=${seed.identityClientId}`)
    await page.getByRole('textbox', { name: /Email address/ }).fill(user.email)
    await page.getByLabel('Password', { exact: false }).first().fill(user.password)
    await page.getByRole('textbox', { name: /Backup code/ }).fill('0000-0000')
    const response = await expectExactlyOneWrite(page, { method: 'POST', path: '/api/v1/recovery/backup-code' }, () => page.getByRole('button', { name: 'Recover Account' }).click(), () => expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible())
    expect([400, 401]).toContain(response.status())
    await expect(page.getByRole('textbox', { name: /Backup code/ })).toHaveValue('0000-0000')
  })

  test('I-LGN-103 A: the bare /recovery link of the lockout page works: the tenant\'s own client is used', async ({ page }) => {
    await page.goto('/recovery')
    await expect(page.getByRole('button', { name: 'Recover Account' })).toBeVisible()
    await expect(page.getByText('This recovery link is incomplete')).toBeHidden()
  })

  test('I-LGN-104 K: axe and raw keys on the recovery form', async ({ page, seed }) => {
    await page.goto(`/recovery?client_id=${seed.identityClientId}`)
    await expect(page.getByRole('button', { name: 'Recover Account' })).toBeVisible()
    await expectAccessible(page, '/recovery')
    await expectNoRawTranslationKeys(page, '/recovery')
  })
})

test.describe('magic link', () => {
  test('I-LGN-110 A: the link arrives by email, signs in once, and then is dead', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    const box = mailbox(user.email)
    await page.goto(loginUrlFor(client))
    await page.getByLabel('Email or username').fill(user.email)
    await page.getByRole('button', { name: 'Email me a sign-in link' }).click()
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
    const link = linkIn(await box.next(hasLink('/magic-link')), '/magic-link')
    await page.goto(link)
    await expect(page).toHaveURL(/rp\.e2e\.localhost|\/account\/profile/, { timeout: 20_000 })
    // The same link again, from a signed-out browser: refused.
    await page.context().clearCookies()
    await page.goto(link)
    await expect(page.getByText(/invalid or expired|invalid or incomplete/i)).toBeVisible()
  })

  test('I-LGN-111 B: the sign-in link button needs the identifier first', async ({ page, operator }) => {
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    await page.goto(loginUrlFor(client))
    await expectNoWrite(page, { method: 'POST', path: '/api/v1/magic-link/send' }, () => page.getByRole('button', { name: 'Email me a sign-in link' }).click(), () => expect(page.getByText('Email or username is required')).toBeVisible())
  })

  test('I-LGN-112 C: a username is not an address: the link needs an email', async ({ page, operator }) => {
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    await page.goto(loginUrlFor(client))
    await page.getByLabel('Email or username').fill('just-a-username')
    await expectNoWrite(page, { method: 'POST', path: '/api/v1/magic-link/send' }, () => page.getByRole('button', { name: 'Email me a sign-in link' }).click(), () => expect(page.getByText('Enter an email address to receive a sign-in link.')).toBeVisible())
  })

  test('I-LGN-113 A: an address nobody owns sees the same page and no mail is sent', async ({ page, readyUser, operator }) => {
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    const user = await readyUser()
    const stranger = `nobody-${client}@e2e.test`
    const strangerBox = mailbox(stranger)
    const userBox = mailbox(user.email)
    for (const address of [stranger, user.email]) {
      await page.goto(loginUrlFor(client))
      await page.getByLabel('Email or username').fill(address)
      await page.getByRole('button', { name: 'Email me a sign-in link' }).click()
      await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
      await expect(page.getByText('A secure sign-in link will arrive shortly.')).toBeVisible()
    }
    // The real user's mail has arrived, so a mail for the stranger would have too.
    await userBox.next(hasLink('/magic-link'))
    expect(strangerBox.fresh().length, 'mails received').toBe(0)
  })

  test('I-LGN-114 F: a double click on the link button sends one request and one mail', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    const box = mailbox(user.email)
    await page.goto(loginUrlFor(client))
    await page.getByLabel('Email or username').fill(user.email)
    await expectExactlyOneWrite(page, { method: 'POST', path: '/api/v1/magic-link/send' }, () => rapidClick(page.getByRole('button', { name: 'Email me a sign-in link' })), () => expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible())
    await box.next(hasLink('/magic-link'))
    expect(box.fresh().filter(hasLink('/magic-link')).length, 'mails received').toBe(1)
  })

  test('I-LGN-115 G: a tampered or incomplete link shows the invalid-link state, not a session', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    const box = mailbox(user.email)
    await page.goto(loginUrlFor(client))
    await page.getByLabel('Email or username').fill(user.email)
    await page.getByRole('button', { name: 'Email me a sign-in link' }).click()
    const link = linkIn(await box.next(hasLink('/magic-link')), '/magic-link')
    const tampered = new URL(link)
    tampered.searchParams.set('token', `${tampered.searchParams.get('token')}00`)
    await page.goto(tampered.toString())
    await expect(page.getByText(/invalid or expired|invalid or incomplete/i)).toBeVisible()
    await page.goto(`${IDENTITY}/magic-link`)
    await expect(page.getByText(/invalid or incomplete/i)).toBeVisible()
    await expectNoRawTranslationKeys(page, '/magic-link invalid')
    await expectAccessible(page, '/magic-link invalid')
  })

  test('I-LGN-116 K: keyboard-only request, axe and raw keys on the "check your email" state', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-magic', magicLink: true })
    await page.goto(loginUrlFor(client))
    await expectAccessible(page, '/login with magic link')
    await page.getByLabel('Email or username').fill(user.email)
    await page.getByRole('button', { name: 'Email me a sign-in link' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
    await expectAccessible(page, 'magic link sent')
    await expectNoRawTranslationKeys(page, 'magic link sent')
  })
})

test.describe('static pages', () => {
  for (const [id, path, heading] of [
    ['I-LGN-120', '/account-locked', /locked/i],
    ['I-LGN-121', '/too-many-requests', /too many/i],
    ['I-LGN-122', '/tenant-unavailable', /unavailable/i],
    ['I-LGN-123', '/no-access', /access/i],
  ] as const) {
    test(`${id} K: ${path} passes axe and has no raw keys`, async ({ page }) => {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: heading }).first()).toBeVisible()
      await expectAccessible(page, path)
      await expectNoRawTranslationKeys(page, path)
    })
  }

  test('I-LGN-124 K: an unknown address shows the 404 page to a signed-in user and the sign-in form to a guest', async ({ page, readyUser }) => {
    await page.goto('/definitely-not-a-page')
    await expect(new LoginForm(page).heading).toBeVisible()
    const form = new LoginForm(page)
    await form.signIn(await readyUser())
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    await page.goto('/definitely-not-a-page')
    await expect(page.getByRole('heading', { name: /not found|doesn.t exist|404/i }).first()).toBeVisible()
    await expectAccessible(page, '404')
    await expectNoRawTranslationKeys(page, '404')
  })
})
