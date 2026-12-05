import { RelyingParty } from '../../lib/rp'
import { RP } from '../../lib/seed'
import { IDENTITY, NEXT_PASSWORD } from '../../lib/stack'
import { authenticatorFor, expect, submitPassword, test } from '../../lib/test'

// UIX-118: the hosted login's protocol paths, end to end through the real
// authorization endpoint, against a relying party registered in global setup.
//
// Not covered: SMS login. The SMS providers (Twilio, Vonage, SNS) call fixed
// vendor endpoints, so there is no sink the suite could read a code from
// without a backend change.

test.describe('sign-in', () => {
  test('password', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
    await submitPassword(page, seed.users.password)

    const { claims } = await rp.signedIn()
    expect(claims.acr).toBe('1')
    expect(claims.amr).toContain('pwd')
  })

  test('password + TOTP, the code computed from the enrolled secret', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, seed.users.totp)

    await expect(page.getByRole('heading', { name: 'Two-step verification' })).toBeVisible()
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorFor(seed.users.totp).code())
    await page.getByRole('button', { name: 'Verify' }).click()

    const { claims } = await rp.signedIn()
    expect(claims.acr).toBe('2')
    expect(claims.amr).toEqual(expect.arrayContaining(['pwd', 'otp']))
  })

  test('a wrong TOTP code is refused and nothing reaches the relying party', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, seed.users.totp)
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill('000000')
    await page.getByRole('button', { name: 'Verify' }).click()

    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/`))
  })

  test('forced password change before the first sign-in completes', async ({ page, seed }) => {
    const user = seed.users.forced
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, user)

    await expect(page.getByRole('heading', { name: 'Set a new password' })).toBeVisible()
    await page.getByRole('textbox', { name: 'New password' }).fill(NEXT_PASSWORD)
    await page.getByRole('textbox', { name: 'Confirm password' }).fill(NEXT_PASSWORD)
    await page.getByRole('button', { name: 'Set new password' }).click()

    // A first sign-in also completes the profile before going back.
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
    await page.getByRole('textbox', { name: 'First Name' }).fill('Forced')
    await page.getByRole('textbox', { name: 'Last Name' }).fill('Change')
    await page.getByRole('combobox', { name: 'Gender' }).click()
    await page.getByRole('option').first().click()
    await page.getByRole('button', { name: 'Create Profile' }).click()

    const { claims } = await rp.signedIn()
    expect(claims.sub).toBeTruthy()
  })
})

test.describe('re-authentication', () => {
  test('prompt=login shows the form over a live session', async ({ page, seed }) => {
    const user = seed.users.promptLogin
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, user)
    const first = await rp.signedIn()

    // Without prompt=login the live session answers at once (SSO).
    await rp.authorize()
    await rp.signedIn()

    await rp.authorize({ prompt: 'login' })
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
    await submitPassword(page, user)
    const again = await rp.signedIn()
    expect(again.claims.sub).toBe(first.claims.sub)
    expect(again.claims.auth_time!).toBeGreaterThanOrEqual(first.claims.auth_time!)
  })

  test('max_age=0 forces a fresh sign-in', async ({ page, seed }) => {
    const user = seed.users.maxAge
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, user)
    await rp.signedIn()

    await rp.authorize({ max_age: '0' })
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
    await submitPassword(page, user)
    const { claims } = await rp.signedIn()
    expect(claims.auth_time).toBeDefined()
  })

  test('acr_values=2 asks an acr=1 session for its second factor', async ({ page, seed }) => {
    const user = seed.users.acr
    const authenticator = authenticatorFor(user)
    const rp = new RelyingParty(page, seed.rpClientId)

    // Trust this browser, so the next plain sign-in is acr=1.
    await rp.authorize()
    await submitPassword(page, user)
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticator.code())
    await page.getByRole('checkbox', { name: /Trust this device/ }).check()
    await page.getByRole('button', { name: 'Verify' }).click()
    await rp.signedIn()
    await rp.authorize({ prompt: 'login' })
    await submitPassword(page, user)
    expect((await rp.signedIn()).claims.acr).toBe('1')

    await rp.authorize({ acr_values: '2' })
    const stepUp = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(stepUp).toBeVisible()
    await stepUp.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticator.code())
    await stepUp.getByRole('button', { name: 'Verify' }).click()
    expect((await rp.signedIn()).claims.acr).toBe('2')
  })
})

test.describe('consent', () => {
  test('a client that requires consent asks first: Deny refuses, Allow signs in', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.consentClientId)
    await rp.authorize()
    await submitPassword(page, seed.users.consent)

    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/oauth/consent/`))
    await expect(page.getByRole('heading', { name: 'Playwright e2e-rp-consent' })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Requested access' }).getByRole('listitem')).toHaveCount(3)
    await page.getByRole('button', { name: 'Deny' }).click()
    const denied = await rp.callback()
    expect(denied.get('error')).toBe('access_denied')
    expect(denied.get('code')).toBeNull()

    await rp.authorize()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/oauth/consent/`))
    await page.getByRole('button', { name: 'Allow' }).click()
    await rp.signedIn()

    // The grant is remembered: the next request goes straight through.
    await rp.authorize()
    await rp.signedIn()
  })
})

test.describe('logout', () => {
  test('with post_logout_redirect_uri: back to the relying party, session ended', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, seed.users.logoutRedirect)
    const { idToken } = await rp.signedIn()

    const query = new URLSearchParams({
      id_token_hint: idToken,
      post_logout_redirect_uri: `${RP}/logged-out`,
      state: 'bye',
    })
    await page.goto(`${IDENTITY}/oauth/end_session?${query}`)
    await expect(page).toHaveURL(`${RP}/logged-out?state=bye`)

    // The SSO session is gone: the next authorize asks for credentials.
    await rp.authorize()
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
  })

  test('without post_logout_redirect_uri: confirm, then signed out on the hosted login', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.rpClientId)
    await rp.authorize()
    await submitPassword(page, seed.users.logout)
    await rp.signedIn()

    await page.goto(`${IDENTITY}/oauth/end_session?client_id=${seed.rpClientId}`)
    await expect(page.getByRole('heading', { name: 'Sign out?' })).toBeVisible()
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/`))
    await expect(page.getByRole('heading', { name: 'Sign out?' })).toBeHidden()

    await rp.authorize()
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
  })
})

test('recovery: a backup code stands in for the lost authenticator', async ({ page, seed }) => {
  const user = seed.users.recovery
  const rp = new RelyingParty(page, seed.rpClientId)
  await rp.authorize()
  await submitPassword(page, user)

  await page.getByRole('radio', { name: 'Backup code' }).check()
  await page.getByRole('textbox', { name: 'Backup code' }).fill(user.backupCodes![0])
  await page.getByRole('button', { name: 'Verify' }).click()

  const { claims } = await rp.signedIn()
  expect(claims.amr).toEqual(expect.arrayContaining(['pwd']))
})
