import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { expect, knownBug, pageFetch, test } from '../../../lib/qa/fixtures'
import { expectIdentityAccessible as expectAccessible, liveTenant, loginUrlFor, rpClient, tenantUser } from '../../../lib/qa/hosted'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { LOGIN, LoginForm } from './sign-in'

// Identity › Sign-in flows › the password form at /login (docs/qa/README.md,
// identity/sign-in I-LGN-01…19). MFA, forced password change, SMS, recovery and
// magic link are in steps.spec.ts; lockout, throttling, enumeration and open
// redirects are in protection.spec.ts.

test.describe('password sign-in', () => {
  test('I-LGN-01 A: a username signs in, lands on the account, and the session is live', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await form.signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    const account = await pageFetch(page, 'GET', '/api/v1/account')
    expect(account.status).toBe(200)
    expect(JSON.stringify(account.body)).toContain(user.email)
  })

  test('I-LGN-02 A: the email address signs in as well as the username', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await form.signIn({ username: user.email, password: user.password })
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-03 A: login_hint pre-fills the identifier; the links keep the query', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open(`?login_hint=${encodeURIComponent(user.email)}&client_id=${seed.identityClientId}`)
    await expect(form.identifier).toHaveValue(user.email)
    await expect(page.getByRole('link', { name: 'Forgot password?' })).toHaveAttribute('href', new RegExp(`^/forgot-password\\?.*client_id=${seed.identityClientId}`))
    // The system tenant has self sign-up closed (MTN-010): no sign-up link is offered.
    await expect(page.getByRole('link', { name: 'Sign up' })).toBeHidden()
  })

  test('I-LGN-04 A: the page and the browser tab say what they are', async ({ page }) => {
    const form = new LoginForm(page)
    await form.open()
    await expect(page).toHaveTitle(/\S/)
    await expect(page.getByRole('link', { name: 'Forgot password?' })).toBeVisible()
    await expect(form.password).toHaveAttribute('autocomplete', 'current-password')
    await expect(form.identifier).toHaveAttribute('autocomplete', 'username')
  })

  test('I-LGN-05 B: both fields empty: an error under each, both invalid, no request', async ({ page }) => {
    const form = new LoginForm(page)
    await form.open()
    await expectNoWrite(page, LOGIN, () => form.submit.click(), () => expect(form.fieldError('Password')).toBeVisible())
    await expect(form.fieldError('Email or username')).toHaveText('Email or username is required')
    await expect(form.fieldError('Password')).toHaveText('Password is required')
    await expect(form.identifier).toHaveAttribute('aria-invalid', 'true')
    await expect(form.password).toHaveAttribute('aria-invalid', 'true')
    await expect(page).toHaveURL(/\/login/)
  })

  test('I-LGN-06 B: one field empty: only that field is flagged, no request', async ({ page }) => {
    const form = new LoginForm(page)
    await form.open()
    await form.identifier.fill('someone')
    await expectNoWrite(page, LOGIN, () => form.submit.click(), () => expect(form.fieldError('Password')).toBeVisible())
    await expect(form.fieldError('Email or username')).toHaveCount(0)
    await form.identifier.clear()
    await form.password.fill('something')
    await expectNoWrite(page, LOGIN, () => form.submit.click(), () => expect(form.fieldError('Email or username')).toBeVisible())
    await expect(form.fieldError('Password')).toHaveCount(0)
  })

  test('I-LGN-07 C: the identifier takes a username or an email, so no format rule applies', async ({ page }) => {
    // The sign-in field is deliberately not an email field (authSchema.ts): a username must reach the server.
    const form = new LoginForm(page)
    await form.open()
    await expect(form.identifier).not.toHaveAttribute('type', 'email')
    await form.fill('not an email, not a username either', 'whatever-it-is-12')
    const response = await expectExactlyOneWrite(page, LOGIN, () => form.submit.click(), () => expect(form.alert).toBeVisible())
    expect(response.status()).toBe(401)
  })

  test('I-LGN-08 D: the identifier stops at 255 characters on the client; 255 reaches the server', async ({ page }) => {
    const form = new LoginForm(page)
    await form.open()
    await form.fill('a'.repeat(256), 'whatever-it-is-12')
    await expectNoWrite(page, LOGIN, () => form.submit.click(), () => expect(form.fieldError('Email or username')).toBeVisible())
    await expect(form.fieldError('Email or username')).toHaveText('Must not exceed 255 characters')

    await form.identifier.fill('a'.repeat(255))
    const response = await expectExactlyOneWrite(page, LOGIN, () => form.submit.click(), () => expect(form.alert).toBeVisible())
    expect(response.status()).toBe(401)
    await expect(form.fieldError('Email or username')).toHaveCount(0)
  })

  test('I-LGN-09 D: whitespace, unicode and padded identifiers get the same refusal as a stranger', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    for (const identifier of ['     ', 'józef-ünïcode-名前', `  ${user.username}  `]) {
      await form.fill(identifier, 'a-wrong-password-1')
      const response = await expectExactlyOneWrite(page, LOGIN, () => form.submit.click(), () => expect(form.alert).toBeVisible())
      // Whitespace only is refused as empty (400) and the others as bad credentials (401); never a session.
      expect([400, 401]).toContain(response.status())
      await expect(page).toHaveURL(/\/login/)
    }
    // The padded username with the right password: the server trims it, as a sign-in form should.
    await form.fill(`  ${user.username}  `, user.password)
    await form.submit.click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-10 D: the password stops at 128 characters on the server, and says why', async ({ page, readyUser }) => {
    knownBug('UIX-247', 'the sign-in form shows "Validation failed" and drops the server\'s reason')
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    // 128 characters (counted by code point) reach the credential check and fail it like any wrong password.
    await form.fill(user.username, 'p'.repeat(128))
    let response = await expectExactlyOneWrite(page, LOGIN, () => form.submit.click(), () => expect(form.alert).toBeVisible())
    expect(response.status()).toBe(401)
    // 129: the server refuses the request itself; the user is told which rule, not just "Validation failed".
    await form.password.fill('p'.repeat(129))
    response = await expectExactlyOneWrite(page, LOGIN, () => form.submit.click(), () => expect(form.alert).toBeVisible())
    expect(response.status()).toBe(400)
    await expect(form.alert).toContainText(/128/)
  })

  test('I-LGN-11 F: a double click on Sign in sends one request', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await form.fill(user.username, user.password)
    await expectExactlyOneWrite(page, LOGIN, () => rapidClick(form.submit), () => expect(page).toHaveURL(`${IDENTITY}/account/profile`))
  })

  test('I-LGN-12 G: a 500 shows an error, keeps the values and re-enables the button', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await page.route('**/api/v1/login?*', (route) =>
      route.request().method() === 'POST' ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"Internal server error"}' }) : route.fallback(),
    )
    await form.fill(user.username, user.password)
    await form.submit.click()
    await expect(form.alert).toBeVisible()
    await expect(form.identifier).toHaveValue(user.username)
    await expect(form.password).toHaveValue(user.password)
    await expect(form.submit).toBeEnabled()
    await expect(page).toHaveURL(/\/login/)
    await expect(page.getByText('Login successful')).toBeHidden()
    await expectNoRawTranslationKeys(page, '/login after a 500')
    // The failure was only stubbed: the same form signs in once the server answers.
    await page.unroute('**/api/v1/login?*')
    await form.submit.click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-13 G: wrong credentials: one message, the form stays', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await form.fill(user.username, 'definitely-the-wrong-one-1')
    const response = await expectExactlyOneWrite(page, LOGIN, () => form.submit.click(), () => expect(form.alert).toBeVisible())
    expect(response.status()).toBe(401)
    await expect(form.alert).toHaveText(/invalid (credentials|email or password)/i)
    await expect(form.password).toHaveValue('definitely-the-wrong-one-1')
    await expect(form.submit).toBeEnabled()
    await expectNoRawTranslationKeys(page, '/login after bad credentials')
  })

  test('I-LGN-14 H: suspended, inactive and pending accounts cannot sign in, with the right password', async ({ page, seedUser, operator }) => {
    const form = new LoginForm(page)
    for (const status of ['suspended', 'inactive', 'pending'] as const) {
      const user = await seedUser({ label: `qa-${status}`, status })
      await form.open()
      await form.signIn(user)
      await expect(form.alert).toBeVisible()
      await expect(page).toHaveURL(/\/login/)
      expect((await operator.getUser(user.id)).status).toBe(status)
    }
  })

  test('I-LGN-15 H: an account that is activated again can sign in', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    const form = new LoginForm(page)
    await form.open()
    await form.signIn(user)
    await expect(form.alert).toBeVisible()
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'active' })
    await form.submit.click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-16 H: an unverified email is sent to the verification step, not signed in', async ({ page, operator }) => {
    knownBug('UIX-246', 'a sign-in with an unverified email stays on /login with "email is not verified" and no way forward')
    const tenant = await liveTenant(operator)
    const email = `qa-unverified-${tenant.name.slice(-8)}@e2e.test`
    const username = `qa-unverified-${tenant.name.slice(-8)}`
    await tenant.api.post(`/api/v1/register?client_id=${tenant.clientId}`, { data: { username, email, password: 'Zq9!vLm2#xKp4wRt' } })
    await page.goto(`${tenant.origin}/login`)
    await page.getByLabel('Email or username').fill(username)
    await page.getByRole('textbox', { name: 'Password' }).fill('Zq9!vLm2#xKp4wRt')
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(`${tenant.origin}/email-verification`)
    await expect(page.getByRole('heading', { name: /verify/i })).toBeVisible()
    await expect(page.getByText(email)).toBeVisible()
  })

  test('I-LGN-17 H: a client that has been disabled signs nobody in', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-off' })
    const found = await operator.api<{ rows: { client_id: string; identifier: string }[] }>('GET', `/api/v1/clients?page=1&limit=5&identifier=${client}`)
    const id = found.rows.find((c) => c.identifier === client)!.client_id
    await operator.api('PUT', `/api/v1/clients/${id}/status`, { status: 'inactive' })
    await page.goto(loginUrlFor(client))
    await expect(page.getByRole('alert')).toContainText(/inactive client/)
    await expect(page.getByLabel('Email or username')).toBeHidden()
    // The API refuses it as well, with the answer an unknown client gets.
    const direct = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${client}`, { data: { username: user.username, password: user.password } })
    expect(direct.status()).toBe(401)
    expect(new URL(page.url()).origin).toBe(IDENTITY)
  })

  test('I-LGN-18 I: a user of one tenant cannot sign in on another tenant, by host or by client', async ({ page, readyUser, operator }) => {
    const user = await readyUser() // the system tenant's user
    const other = await liveTenant(operator)
    // By the other tenant's hosted login.
    await page.goto(`${other.origin}/login`)
    await page.getByLabel('Email or username').fill(user.username)
    await page.getByRole('textbox', { name: 'Password' }).fill(user.password)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page).toHaveURL(`${other.origin}/login`)
    // By the API with the other tenant's client: the same refusal a stranger gets.
    const stranger = await other.api.post(`/api/v1/login?client_id=${other.clientId}`, { data: { username: 'nobody-here', password: user.password } })
    const crossed = await other.api.post(`/api/v1/login?client_id=${other.clientId}`, { data: { username: user.username, password: user.password } })
    expect(crossed.status()).toBe(stranger.status())
    expect(await crossed.json()).toEqual(await stranger.json())
    // And the other direction: a user of the other tenant on the system host.
    const theirs = await tenantUser(operator, other)
    const form = new LoginForm(page)
    await page.context().clearCookies()
    await form.open()
    await form.signIn(theirs)
    await expect(form.alert).toBeVisible()
    await expect(page).toHaveURL(`${IDENTITY}/login`)
  })

  test('I-LGN-19 J: reload clears the form; a signed-in browser is not shown the form again', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await form.fill(user.username, 'half-typed-password')
    await page.reload()
    await expect(form.heading).toBeVisible()
    await expect(form.identifier).toHaveValue('')
    await expect(form.password).toHaveValue('')

    await form.signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    // A signed-in browser that opens /login again is sent on to the account, with no second sign-in.
    await expectNoWrite(page, LOGIN, () => page.goto('/login'), () => expect(page).toHaveURL(`${IDENTITY}/account/profile`))
    await expect(form.heading).toBeHidden()
  })

  test('I-LGN-20 K: Tab order and Enter sign in without a pointer; axe on the form and its error', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await form.open()
    await expectAccessible(page, '/login')
    await form.identifier.focus()
    await page.keyboard.type(user.username)
    await page.keyboard.press('Tab')
    await expect(page.getByRole('link', { name: 'Forgot password?' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.password).toBeFocused()
    await page.keyboard.type('a-wrong-password-1')
    await page.keyboard.press('Enter')
    await expect(form.alert).toBeVisible()
    await expect(form.password).toHaveValue('a-wrong-password-1')
    await expectAccessible(page, '/login with an error')
    await form.password.fill(user.password)
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-21 K: the empty-submit errors are announced and the page passes axe', async ({ page }) => {
    const form = new LoginForm(page)
    await form.open()
    await form.submit.click()
    await expect(form.fieldError('Password')).toBeVisible()
    await expectAccessible(page, '/login with both field errors')
  })

  test('I-LGN-22 L: no raw translation key on /login, with errors, or on the redirect shell', async ({ page, seed }) => {
    const form = new LoginForm(page)
    await form.open()
    await expectNoRawTranslationKeys(page, '/login')
    await form.submit.click()
    await expect(form.fieldError('Password')).toBeVisible()
    await expectNoRawTranslationKeys(page, '/login with field errors')
    await form.open(`?client_id=${seed.identityClientId}&error=access_denied`)
    await expect(page.getByRole('alert').first()).toBeVisible()
    await expectNoRawTranslationKeys(page, '/login with a broker error')
    await form.open(`?error=${encodeURIComponent('<b>spoof</b> call 555')}&error_description=${encodeURIComponent('Your account is locked, call 555-0100')}`)
    await expect(page.getByText('call 555')).toBeHidden()
  })
})
