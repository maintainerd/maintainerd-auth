import type { Page } from '@playwright/test'
import { expectIdentityAccessible as expectAccessible, liveTenant } from '../../../lib/qa/hosted'
import { expect, knownBug, pageFetch, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { hasLink, linkIn, mailbox, useMailSink } from '../../../lib/qa/mail'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API, NEXT_PASSWORD } from '../../../lib/stack'
import { LoginForm } from '../sign-in/sign-in'
import { SIGNUP_PASSWORD } from './register'

// Identity › Registration › invitation acceptance (/register/invite) and the
// profile step after a first sign-in (/register/profile): I-SGN-50…79.

const INVITE = { method: 'POST', path: '/api/v1/register/invite' } as const
const PROFILE = { method: 'POST', path: '/api/v1/profile' } as const

async function invitationLink(operator: Parameters<typeof useMailSink>[0], email: string): Promise<string> {
  await useMailSink(operator)
  const box = mailbox(email)
  await operator.api('POST', '/api/v1/invite', { email })
  return linkIn(await box.next(hasLink('/register/invite')), '/register/invite')
}

const invite = (page: Page) => ({
  password: page.getByRole('textbox', { name: /^Password/ }),
  confirm: page.getByRole('textbox', { name: /^Confirm password/ }),
  terms: page.getByRole('checkbox', { name: /Terms of Service/ }),
  submit: page.getByRole('button', { name: /Create account|Creating account/ }),
  heading: page.getByRole('heading', { name: 'Accept your invitation' }),
  error: (label: RegExp) => page.getByRole('group').filter({ has: page.getByRole('textbox', { name: label }) }).getByRole('alert'),
})

test.describe('invitation', () => {
  test.describe.configure({ timeout: 60_000 })

  test('I-SGN-50 A: an invited person sets a password and has an account', async ({ page, operator }) => {
    const email = `${uniqueName('qa-inv')}@e2e.test`
    await page.goto(await invitationLink(operator, email))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await expect(page.getByText(email)).toBeVisible()
    await form.password.fill(SIGNUP_PASSWORD)
    await form.confirm.fill(SIGNUP_PASSWORD)
    await form.terms.check()
    await form.submit.click()
    await expect(form.heading).toBeHidden()
    expect((await operator.findUsers(email)).map((u) => u.email)).toContain(email)
  })

  test('I-SGN-51 B: nothing filled: an error under each field, no request', async ({ page, operator }) => {
    await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await expectNoWrite(page, INVITE, () => form.submit.click(), () => expect(form.error(/^Password/)).toBeVisible())
    await expect(form.error(/^Password/)).toHaveText('Password is required')
    await expect(form.error(/^Confirm password/)).toHaveText('Please confirm your password')
    await expect(page.getByText('You must accept the Terms of Service and Privacy Policy')).toBeVisible()
    await expect(form.password).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-SGN-52 C: a mismatched confirmation and a short password are refused, no request', async ({ page, operator }) => {
    await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await form.password.fill('Zq9!vLm2#xK')
    await form.confirm.fill('different-one-1234')
    await form.terms.check()
    await expectNoWrite(page, INVITE, () => form.submit.click(), () => expect(form.error(/^Password/)).toBeVisible())
    await expect(form.error(/^Password/)).toHaveText(/at least 12 characters/)
    await expect(form.error(/^Confirm password/)).toHaveText(/must match/i)
  })

  test('I-SGN-53 D: password limits from the tenant policy: min-1 and max+1 refused, min and max sent', async ({ page, operator }) => {
    await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await form.terms.check()
    const policy = (await (await (await apiFromRandomIp(IDENTITY_API)).get('/api/v1/tenant?domain=identity.e2e.localhost')).json()).data.password_config as { min_length: number; max_length: number }
    const strong = (length: number) => 'Zq9!vLm2#xKp'.repeat(12).slice(0, length)
    for (const length of [policy.min_length - 1, policy.max_length + 1]) {
      await form.password.fill(strong(length))
      await form.confirm.fill(strong(length))
      await expectNoWrite(page, INVITE, () => form.submit.click(), () => expect(form.error(/^Password/)).toBeVisible())
    }
    for (const length of [policy.min_length, policy.max_length]) {
      // An accepted password creates the account and leaves the form, and an
      // invitation is single use: each accepted length gets its own invitation.
      // Accepting signs the new account in; a later invitation opened in that
      // session swaps to "Sign out to continue" once the account loads, so start
      // each one signed out.
      await page.context().clearCookies()
      await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
      await expect(form.heading).toBeVisible()
      await form.terms.check()
      await form.password.fill(strong(length))
      await form.confirm.fill(strong(length))
      const res = await expectExactlyOneWrite(page, INVITE, () => form.submit.click(), () => expect(form.heading).toBeHidden())
      expect(res.ok(), `status ${res.status()}`).toBe(true)
    }
  })

  test('I-SGN-54 F: a double click on Create account sends one request', async ({ page, operator }) => {
    await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await form.password.fill(SIGNUP_PASSWORD)
    await form.confirm.fill(SIGNUP_PASSWORD)
    await form.terms.check()
    // The one accepted request creates the account and the page leaves the form.
    await expectExactlyOneWrite(page, INVITE, () => rapidClick(form.submit), () => expect(form.heading).toBeHidden())
  })

  test('I-SGN-55 G: a 500 shows an error and keeps the form', async ({ page, operator }) => {
    await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await page.route('**/api/v1/register/invite?*', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }))
    await form.password.fill(SIGNUP_PASSWORD)
    await form.confirm.fill(SIGNUP_PASSWORD)
    await form.terms.check()
    await form.submit.click()
    await expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible()
    await expect(form.password).toHaveValue(SIGNUP_PASSWORD)
    await expect(form.submit).toBeEnabled()
    await expect(page.getByText('Account created successfully')).toBeHidden()
  })

  test('I-SGN-56 G: a wrong token, a link with parts missing, or a revoked invitation cannot be used', async ({ page, operator }) => {
    const email = `${uniqueName('qa-inv')}@e2e.test`
    const link = new URL(await invitationLink(operator, email))
    const tampered = new URL(link)
    tampered.searchParams.set('invite_token', `x${tampered.searchParams.get('invite_token')}`)
    await page.goto(tampered.toString())
    await expect(page.getByRole('heading', { name: "This invitation can't be used" })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Back to sign in' })).toBeVisible()
    await page.goto(`${IDENTITY}/register/invite`)
    await expect(page.getByRole('heading', { name: 'Invalid invite link' })).toBeVisible()
    await expectNoRawTranslationKeys(page, '/register/invite invalid')
    await expectAccessible(page, '/register/invite invalid')
    // A link that lost its signature still shows the form, but the server refuses the acceptance.
    const unsigned = await (await apiFromRandomIp(IDENTITY_API)).post(
      `/api/v1/register/invite?invite_token=${link.searchParams.get('invite_token')}&expires=${link.searchParams.get('expires')}&client_id=${link.searchParams.get('client_id')}&email=${encodeURIComponent(email)}`,
      { data: { username: uniqueName('qa-nosig'), password: SIGNUP_PASSWORD } },
    )
    expect(unsigned.status()).toBeGreaterThanOrEqual(400)
    expect(unsigned.status()).toBeLessThan(500)
    // Revoked by an admin: the link stops working.
    const invites = await operator.api<{ invite_id: string; invited_email: string }[]>('GET', `/api/v1/invite?page=1&limit=50&invited_email=${encodeURIComponent(email)}`)
    const id = invites.find((r) => r.invited_email === email)!.invite_id
    await operator.api('DELETE', `/api/v1/invite/${id}`)
    await page.goto(link.toString())
    await expect(page.getByRole('heading', { name: "This invitation can't be used" })).toBeVisible()
  })

  test('I-SGN-57 H: signed in as someone else, the invitation asks to sign out first', async ({ page, operator, readyUser }) => {
    const other = await readyUser()
    const link = await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`)
    await page.goto('/login')
    await new LoginForm(page).signIn(other)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    await page.goto(link)
    await expect(page.getByRole('button', { name: 'Sign out to continue' })).toBeVisible()
    await expect(invite(page).password).toBeHidden()
    await expectAccessible(page, '/register/invite session mismatch')
    await expectNoRawTranslationKeys(page, '/register/invite session mismatch')
    await page.getByRole('button', { name: 'Sign out to continue' }).click()
    await expect(invite(page).heading).toBeVisible()
    expect((await operator.getUser(other.id)).status).toBe('active')
  })

  test('I-SGN-58 I: an invitation makes its account in the invited tenant wherever the link is opened, and works once', async ({ operator }) => {
    const other = await liveTenant(operator)
    const email = `${uniqueName('qa-inv')}@e2e.test`
    const link = new URL(await invitationLink(operator, email))
    const username = uniqueName('qa-inv-user')
    const accept = async (host: Awaited<ReturnType<typeof apiFromRandomIp>>) =>
      host.post(`/api/v1/register/invite${link.search}`, { data: { username, password: SIGNUP_PASSWORD } })
    // Opened on another tenant's host: the account still belongs to the tenant that invited it, never to the host's.
    const first = await accept(await other.newApi())
    expect(first.status()).toBeLessThan(300)
    expect((await operator.findUsers(username)).map((u) => u.username)).toContain(username)
    expect((await operator.api<{ rows: unknown[] }>('GET', `/api/v1/admin/tenants/${other.id}/users?page=1&limit=10&search=${username}`)).rows).toHaveLength(0)
    // Single use.
    const again = await accept(await apiFromRandomIp(IDENTITY_API))
    expect(again.status()).toBeGreaterThanOrEqual(400)
  })

  test('I-SGN-59 K: keyboard-only, axe and raw keys on the invitation form and its errors', async ({ page, operator }) => {
    await page.goto(await invitationLink(operator, `${uniqueName('qa-inv')}@e2e.test`))
    const form = invite(page)
    await expect(form.heading).toBeVisible()
    await expectAccessible(page, '/register/invite')
    await expectNoRawTranslationKeys(page, '/register/invite')
    await form.submit.focus()
    await page.keyboard.press('Enter')
    await expect(form.error(/^Password/)).toBeVisible()
    await expectAccessible(page, '/register/invite with errors')
    await form.password.focus()
    await page.keyboard.type(SIGNUP_PASSWORD)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(form.confirm).toBeFocused()
    await page.keyboard.type(SIGNUP_PASSWORD)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(form.terms).toBeFocused()
    await page.keyboard.press('Space')
    await expect(form.terms).toBeChecked()
  })
})

test.describe('profile step', () => {
  test.describe.configure({ timeout: 60_000 })

  /** A first sign-in: the forced password change, then the profile step. */
  async function toProfile(page: Page, user: Awaited<ReturnType<Parameters<Parameters<typeof test>[2]>[0]['seedUser']>>) {
    await page.goto('/login')
    await new LoginForm(page).signIn(user)
    await page.getByRole('textbox', { name: 'New password' }).fill(NEXT_PASSWORD)
    await page.getByRole('textbox', { name: 'Confirm password' }).fill(NEXT_PASSWORD)
    await page.getByRole('button', { name: 'Set new password' }).click()
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
    return {
      first: page.getByRole('textbox', { name: /First Name/ }),
      last: page.getByRole('textbox', { name: /Last Name/ }),
      gender: page.getByRole('combobox', { name: /Gender/ }),
      submit: page.getByRole('button', { name: /Create Profile|Creating/ }),
    }
  }

  test('I-SGN-60 A: first name, last name and gender are saved on the account', async ({ page, seedUser, operator }) => {
    const user = await seedUser({ label: 'qa-prof' })
    const form = await toProfile(page, user)
    await form.first.fill('Ada')
    await form.last.fill('Lovelace')
    await form.gender.click()
    await page.getByRole('option').first().click()
    await expectExactlyOneWrite(page, PROFILE, () => form.submit.click(), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeHidden())
    const profiles = await pageFetch(page, 'GET', '/api/v1/account')
    expect(JSON.stringify(profiles.body)).toContain('Lovelace')
    expect((await operator.getUser(user.id)).username).toBe(user.username)
  })

  test('I-SGN-61 B: nothing filled: an error under each field, no request', async ({ page, seedUser }) => {
    const form = await toProfile(page, await seedUser({ label: 'qa-prof' }))
    await expectNoWrite(page, PROFILE, () => form.submit.click(), () => expect(page.getByText('First name is required')).toBeVisible())
    await expect(page.getByText('Last name is required')).toBeVisible()
    await expect(page.getByText('Please select a gender')).toBeVisible()
    await expect(form.first).toHaveAttribute('aria-invalid', 'true')
  })

  test('I-SGN-62 D: a last name over 100 characters is refused on the form; unicode names are saved', async ({ page, seedUser }) => {
    const form = await toProfile(page, await seedUser({ label: 'qa-prof' }))
    await form.gender.click()
    await page.getByRole('option').first().click()
    await form.first.fill('Ada')
    await form.last.fill('x'.repeat(101))
    await expectNoWrite(page, PROFILE, () => form.submit.click(), () => expect(page.getByRole('alert').filter({ hasText: /100/ }).first()).toBeVisible())
    await form.first.fill('Józef 名前 😀'.padEnd(40, 'x'))
    await form.last.fill('Üñíçødé'.padEnd(40, 'y'))
    const response = await expectExactlyOneWrite(page, PROFILE, () => form.submit.click(), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeHidden())
    expect(response.status()).toBeLessThan(300)
  })

  test('I-SGN-67 D: a first and a last name of 100 characters each, as the fields allow, are saved', async ({ page, seedUser }) => {
    knownBug('UIX-250', 'the display name is first + " " + last and the server caps it at 100, so names the two fields each allow end in "Display name must be at most 100 characters" on a field the page does not show')
    const form = await toProfile(page, await seedUser({ label: 'qa-prof' }))
    await form.gender.click()
    await page.getByRole('option').first().click()
    await form.first.fill('a'.repeat(100))
    await form.last.fill('b'.repeat(100))
    await expectExactlyOneWrite(page, PROFILE, () => form.submit.click(), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeHidden())
  })

  test('I-SGN-63 F + G: a double click sends one request; a 500 shows an error and keeps the values', async ({ page, seedUser }) => {
    const form = await toProfile(page, await seedUser({ label: 'qa-prof' }))
    await form.first.fill('Ada')
    await form.last.fill('Lovelace')
    await form.gender.click()
    await page.getByRole('option').first().click()
    await page.route('**/api/v1/profile', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }) : route.fallback()))
    await expectExactlyOneWrite(page, PROFILE, () => rapidClick(form.submit), () => expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible())
    await expect(form.first).toHaveValue('Ada')
    await expect(form.submit).toBeEnabled()
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
  })

  test('I-SGN-64 K: the step is keyboard-only; axe and raw keys with and without errors', async ({ page, seedUser }) => {
    const form = await toProfile(page, await seedUser({ label: 'qa-prof' }))
    await expectAccessible(page, '/register/profile')
    await expectNoRawTranslationKeys(page, '/register/profile')
    await form.submit.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByText('First name is required')).toBeVisible()
    await expectAccessible(page, '/register/profile with errors')
    await form.first.focus()
    await page.keyboard.type('Ada')
    await page.keyboard.press('Tab')
    await expect(form.last).toBeFocused()
    await page.keyboard.type('Lovelace')
    await page.keyboard.press('Tab')
    await expect(form.gender).toBeFocused()
    await page.keyboard.press('Enter')
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await expect(form.gender).not.toHaveText(/Select gender/)
    await form.submit.focus()
    await expectExactlyOneWrite(page, PROFILE, () => page.keyboard.press('Enter'), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeHidden())
  })

  test('I-SGN-65 J: reload on the profile step stays on it; the half-typed names are gone and nothing is sent', async ({ page, seedUser }) => {
    const form = await toProfile(page, await seedUser({ label: 'qa-prof' }))
    await form.first.fill('Ada')
    await expectNoWrite(page, PROFILE, () => page.reload(), () => expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible())
    await expect(form.first).toHaveValue('')
  })
})
