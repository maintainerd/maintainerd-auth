import { expectIdentityAccessible as expectAccessible, liveTenant, tenantUser } from '../../../lib/qa/hosted'
import { expect, knownBug, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { hasLink, mailbox, useMailSink } from '../../../lib/qa/mail'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY_API } from '../../../lib/stack'
import { FORGOT, ForgotForm } from './reset'

// Identity › Password reset › asking for a link at /forgot-password
// (docs/qa/README.md, identity/password-reset I-PWR-01…29). Mail is read from
// the stack's test mailbox (lib/qa/mail.ts).

test.describe('forgot password', () => {
  test.describe.configure({ timeout: 60_000 })
  test.beforeEach(async ({ operator }) => {
    await useMailSink(operator)
  })

  test('I-PWR-01 A: the address gets an email with a reset link, and the page says to check it', async ({ page, readyUser }) => {
    const user = await readyUser()
    const box = mailbox(user.email)
    const form = new ForgotForm(page)
    await form.open()
    await form.email.fill(user.email)
    await expectExactlyOneWrite(page, FORGOT, () => form.submit.click(), () => expect(form.sent).toBeVisible())
    await expect(page.getByText('If an account exists with this email, password reset instructions will arrive shortly.')).toBeVisible()
    const mail = await box.next(hasLink('/reset-password'))
    expect(mail.subject).toMatch(/password/i)
    expect(mail.body).toMatch(/expire in 1 hour/)
    await page.getByRole('link', { name: 'Back to login' }).click()
    await expect(page).toHaveURL(/\/login/)
  })

  test('I-PWR-02 B: no address: an error and no request', async ({ page }) => {
    const form = new ForgotForm(page)
    await form.open()
    await expectNoWrite(page, FORGOT, () => form.submit.click(), () => expect(form.fieldError()).toBeVisible())
    await expect(form.fieldError()).toHaveText('Email is required')
    await expect(form.email).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-PWR-03 C: an address that is not one is refused, no request', async ({ page }) => {
    const form = new ForgotForm(page)
    await form.open()
    for (const bad of ['not-an-email', 'a@@e2e.test', 'spaces in@e2e.test']) {
      await form.email.fill(bad)
      await expectNoWrite(page, FORGOT, () => form.submit.click(), () => expect(form.submit).toBeEnabled())
      // The browser's own email check stops these before the form's; either way nothing is sent and the field is flagged.
      expect(await form.email.evaluate((e: HTMLInputElement) => e.validity.valid || e.getAttribute('aria-invalid') === 'true'), bad).toBe(false)
    }
  })

  test('I-PWR-04 D: 254 and 255 characters pass the form, 256 does not; the server takes up to 254', async ({ page, readyUser, seed }) => {
    const form = new ForgotForm(page)
    await form.open()
    const email = (length: number) => `${'a'.repeat(length - 9)}@e2e.test`
    await form.email.fill(email(256))
    await expectNoWrite(page, FORGOT, () => form.submit.click(), () => expect(form.fieldError()).toBeVisible())
    await expect(form.fieldError()).toHaveText('Email must not exceed 255 characters')
    await form.email.fill(email(254))
    await expectExactlyOneWrite(page, FORGOT, () => form.submit.click(), () => expect(form.sent).toBeVisible())
    // 255 is under the form's limit and over the server's: the answer is a 400 the page must show, not swallow.
    const res = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/forgot-password?client_id=${seed.identityClientId}`, { data: { email: email(255) } })
    expect(res.status()).toBe(400)
    void readyUser
  })

  test('I-PWR-05 F: a double click on Send reset instructions sends one request and one mail', async ({ page, readyUser }) => {
    const user = await readyUser()
    const box = mailbox(user.email)
    const form = new ForgotForm(page)
    await form.open()
    await form.email.fill(user.email)
    await expectExactlyOneWrite(page, FORGOT, () => rapidClick(form.submit), () => expect(form.sent).toBeVisible())
    await box.next(hasLink('/reset-password'))
    expect(box.fresh().filter(hasLink('/reset-password')).length, 'mails received').toBe(1)
  })

  test('I-PWR-06 G: a 500 shows an error and keeps the address; a 429 is explained', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new ForgotForm(page)
    await form.open()
    await page.route('**/api/v1/forgot-password?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    await form.email.fill(user.email)
    await form.submit.click()
    await expect(form.alert.filter({ hasText: /\S/ }).first()).toBeVisible()
    await expect(form.email).toHaveValue(user.email)
    await expect(form.submit).toBeEnabled()
    await expect(form.sent).toBeHidden()
    await page.unroute('**/api/v1/forgot-password?*')
    await page.route('**/api/v1/forgot-password?*', (route) => route.fulfill({ status: 429, headers: { 'Retry-After': '30' }, contentType: 'application/json', body: '{"success":false,"error":"rate limit exceeded — try again later"}' }))
    await form.submit.click()
    await expect(form.alert.filter({ hasText: /\S/ }).first()).toBeVisible()
    await expect(form.sent).toBeHidden()
  })

  test('I-PWR-07 A: an unknown address gets the same answer as a real one, in the same time class, and no mail', async ({ readyUser, seed }) => {
    const known = await readyUser()
    const url = `/api/v1/forgot-password?client_id=${seed.identityClientId}`
    const ask = async (email: string) => {
      const started = Date.now()
      const res = await (await apiFromRandomIp(IDENTITY_API)).post(url, { data: { email } })
      return { ms: Date.now() - started, answer: `${res.status()} ${await res.text()}` }
    }
    const stranger = `nobody-${uniqueName('x')}@e2e.test`
    const strangerBox = mailbox(stranger)
    const knownBox = mailbox(known.email)
    const answers = await Promise.all([ask(known.email), ask(stranger)])
    expect(new Set(answers.map((a) => a.answer)).size, 'one answer for both').toBe(1)
    // The known address's mail has arrived, so a mail to the stranger would have too.
    await knownBox.next(hasLink('/reset-password'))
    expect(strangerBox.fresh().filter(hasLink('/reset-password')).length, 'mails received').toBe(0)
    // Time class: four more of each, medians within 120 ms of each other.
    const timesKnown: number[] = []
    const timesStranger: number[] = []
    for (let i = 0; i < 4; i++) {
      timesKnown.push((await ask(known.email)).ms)
      timesStranger.push((await ask(`nobody-${i}-${uniqueName('x')}@e2e.test`)).ms)
    }
    const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)]
    expect(Math.abs(median(timesKnown) - median(timesStranger)), `known ${timesKnown} stranger ${timesStranger}`).toBeLessThan(120)
  })

  test('I-PWR-08 H: only an active account is mailed a link; inactive, suspended and pending ones are answered alike and mailed nothing', async ({ operator, readyUser, seed }) => {
    knownBug('AUN-028', 'forgot-password mails a reset link to inactive, suspended and pending accounts although the service means to skip them')
    const answers = new Set<string>()
    const skipped: ReturnType<typeof mailbox>[] = []
    for (const status of ['inactive', 'suspended', 'pending'] as const) {
      const user = await readyUser()
      await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status })
      skipped.push(mailbox(user.email))
      const res = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/forgot-password?client_id=${seed.identityClientId}`, { data: { email: user.email } })
      answers.add(`${res.status()} ${await res.text()}`)
    }
    // A real active account, asked after the others: its mail has arrived, so theirs would have.
    const active = await readyUser()
    const activeBox = mailbox(active.email)
    answers.add(await (async () => {
      const res = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/forgot-password?client_id=${seed.identityClientId}`, { data: { email: active.email } })
      return `${res.status()} ${await res.text()}`
    })())
    expect(answers.size, 'one answer for every state').toBe(1)
    await activeBox.next(hasLink('/reset-password'))
    for (const box of skipped) expect(box.fresh().filter(hasLink('/reset-password')).length, 'mails received').toBe(0)
  })

  test('I-PWR-09 I: a user of one tenant asking through another tenant gets the same answer and no mail', async ({ operator, readyUser, seed }) => {
    const tenant = await liveTenant(operator)
    const mine = await readyUser() // the system tenant's user
    const theirs = await tenantUser(operator, tenant)
    const mineBox = mailbox(mine.email)
    const theirsBox = mailbox(theirs.email)
    const viaTenant = await (await tenant.newApi()).post(`/api/v1/forgot-password?client_id=${tenant.clientId}`, { data: { email: mine.email } })
    const viaSystem = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/forgot-password?client_id=${seed.identityClientId}`, { data: { email: theirs.email } })
    const own = await (await tenant.newApi()).post(`/api/v1/forgot-password?client_id=${tenant.clientId}`, { data: { email: theirs.email } })
    expect(viaTenant.status()).toBe(200)
    expect(await viaTenant.text()).toBe(await viaSystem.text())
    await theirsBox.next(hasLink('/reset-password'))
    expect(own.status()).toBe(200)
    // Exactly one mail for each: theirs from their own tenant, none for mine from the other tenant.
    expect(theirsBox.fresh().filter(hasLink('/reset-password')).length, 'mails received').toBe(1)
    expect(mineBox.fresh().filter(hasLink('/reset-password')).length, 'mails received').toBe(0)
  })

  test('I-PWR-10 J: reload empties the form; Back to login keeps the sign-in query', async ({ page }) => {
    const form = new ForgotForm(page)
    await form.open('', '?client_id=abc')
    await form.email.fill('half@e2e.test')
    await expectNoWrite(page, FORGOT, () => page.reload(), () => expect(form.heading).toBeVisible())
    await expect(form.email).toHaveValue('')
    await expect(page.getByRole('link', { name: 'Back to login' })).toHaveAttribute('href', /client_id=abc/)
  })

  test('I-PWR-11 K: keyboard-only request; axe on the form, its error and the sent state', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new ForgotForm(page)
    await form.open()
    await expectAccessible(page, '/forgot-password')
    await form.submit.focus()
    await page.keyboard.press('Enter')
    await expect(form.fieldError()).toBeVisible()
    await expectAccessible(page, '/forgot-password with an error')
    await form.email.focus()
    await page.keyboard.type(user.email)
    await expectExactlyOneWrite(page, FORGOT, () => page.keyboard.press('Enter'), () => expect(form.sent).toBeVisible())
    await expectAccessible(page, '/forgot-password sent')
  })

  test('I-PWR-12 L: no raw translation key on the form, its errors or the sent state', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new ForgotForm(page)
    await form.open()
    await expectNoRawTranslationKeys(page, '/forgot-password')
    await form.submit.click()
    await expect(form.fieldError()).toBeVisible()
    await expectNoRawTranslationKeys(page, '/forgot-password with an error')
    await form.email.fill(user.email)
    await form.submit.click()
    await expect(form.sent).toBeVisible()
    await expectNoRawTranslationKeys(page, '/forgot-password sent')
  })
})
