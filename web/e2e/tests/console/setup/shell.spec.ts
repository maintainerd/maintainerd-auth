import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { IDENTITY } from '../../../lib/stack'

// Console › Setup › the sign-in shell: the pages around sign-in that need no
// session (docs/qa/README.md, console/setup C-SET-60…). Sign-in, sign-out and a
// tampered callback state are covered by session.spec.ts and
// state-tamper.spec.ts; these cases add the landing, error and dead-end pages.

test.describe.configure({ timeout: 60_000 })

test.describe('signed out', () => {
  test('C-SET-60 the sign-in page names the console and its one action; Sign in starts an authorization-code request with PKCE and a state', async ({ page }) => {
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: /Console$/ })).toBeVisible()
    await expect(page.getByText('Sign in to administer tenants, users, clients, and security settings.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeEnabled()
    await expectAccessible(page, 'sign-in page')
    await expectNoRawTranslationKeys(page, 'sign-in page')
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`))
    const authorize = new URL(decodeURIComponent(new URL(page.url()).searchParams.get('return_to') ?? ''), IDENTITY)
    expect(authorize.searchParams.get('response_type')).toBe('code')
    expect(authorize.searchParams.get('code_challenge_method')).toBe('S256')
    expect(authorize.searchParams.get('code_challenge')).toMatch(/^[A-Za-z0-9_-]{43}$/)
    expect(authorize.searchParams.get('state')).toMatch(/^[A-Za-z0-9_-]{20,}$/)
  })

  test('C-SET-61 "/" and "/login" are the same page and never redirect on their own', async ({ page }) => {
    for (const path of ['/', '/login']) {
      await page.goto(path)
      await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
      await expect(page).toHaveURL(new RegExp(`${path === '/' ? '/$' : '/login$'}`))
    }
  })

  test('C-SET-62 the callback shows a short message for each authorization error; the server\'s description is plain text, never HTML', async ({ page }) => {
    const errors: [string, string][] = [
      ['access_denied', 'Sign-in was cancelled.'],
      ['login_required', 'You need to sign in again.'],
      ['interaction_required', 'Sign-in needs your input. Try again to continue.'],
      ['consent_required', 'Sign-in needs your consent. Try again to continue.'],
      ['invalid_request', 'The sign-in request was not valid.'],
      ['unauthorized_client', 'This console is not allowed to sign in this way. Contact your administrator.'],
      ['server_error', 'The sign-in service ran into a problem.'],
      ['temporarily_unavailable', 'The sign-in service is busy. Try again in a moment.'],
      ['something_new', 'Sign-in did not complete.'],
    ]
    for (const [error, message] of errors) {
      await page.goto(`/auth/callback?error=${error}&state=abc`)
      await expect(page.getByText(message), error).toBeVisible()
      await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    }
    await page.goto(`/auth/callback?error=server_error&error_description=${encodeURIComponent('<img src=x onerror="window.__xss=1"><b>bold</b>')}&state=abc`)
    await expect(page.getByText('<b>bold</b>', { exact: false })).toBeVisible()
    expect(await page.evaluate(() => (window as unknown as { __xss?: number }).__xss)).toBeUndefined()
    await expectNoRawTranslationKeys(page, 'callback error')
    await expectAccessible(page, 'callback error')
  })

  test('C-SET-63 a callback with a code but an unknown state, and one with nothing, say the link expired or sign-in did not complete; Try again restarts sign-in', async ({ page }) => {
    await page.goto('/auth/callback?code=abc&state=never-issued')
    await expect(page.getByText('This sign-in link has expired or was already used.')).toBeVisible()
    await page.goto('/auth/callback')
    await expect(page.getByText('Sign-in did not complete.')).toBeVisible()
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?|/login$`))
  })

  test('C-SET-64 /logout with no sign-out failure recorded goes to the sign-in page; with one recorded it says so and offers Try again and Continue to sign in', async ({ page }) => {
    await page.goto('/logout')
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
    await page.evaluate(() => sessionStorage.setItem('maintainerd.console.logout-incomplete', '1'))
    await page.goto('/logout')
    await expect(page.getByText('Sign-out did not complete')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Continue to sign in' })).toBeVisible()
    await expectAccessible(page, 'logout incomplete')
    await expectNoRawTranslationKeys(page, 'logout incomplete')
    await page.getByRole('button', { name: 'Continue to sign in' }).click()
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  })

  test('C-SET-65 /no-access and /service-unavailable are static dead ends with an action: Sign in, and Try again', async ({ page }) => {
    await page.goto('/no-access')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await expectAccessible(page, '/no-access')
    await expectNoRawTranslationKeys(page, '/no-access')
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(/console\.e2e\.localhost:4000\/(login)?$/)
    await page.goto('/service-unavailable')
    await expect(page.getByRole('heading', { name: 'Service unavailable' })).toBeVisible()
    await expectAccessible(page, '/service-unavailable')
    await expectNoRawTranslationKeys(page, '/service-unavailable')
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
  })

  test('C-SET-66 an address behind the sign-in with no session sends the visitor to the hosted sign-in, never to a blank page', async ({ page }) => {
    await page.goto('/users')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`), { timeout: 15_000 })
    await expect(page.getByLabel('Email or username')).toBeVisible()
  })

  test('C-SET-67 the bootstrap failing (GET /tenant answers 500, stubbed) shows "Service unavailable", not a blank page; Try again recovers', async ({ page }) => {
    let failing = true
    await page.route('**/api/v1/tenant?*', (route) => (failing ? route.fulfill({ status: 500, json: { success: false, error: 'Internal server error' } }) : route.continue()))
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: 'Service unavailable' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'bootstrap failed')
    failing = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  })

  test('C-SET-68 keyboard only: Tab reaches Sign in and Enter starts the sign-in', async ({ page }) => {
    await page.goto('/login')
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeEnabled()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`))
  })
})

test.describe('signed in', () => {
  test('C-SET-70 an unknown address shows "Page not found" inside the console shell; Back to dashboard returns', async ({ page, admin }) => {
    await signInToConsole(page, admin)
    await page.goto('/this-page-does-not-exist')
    await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible()
    await expectAccessible(page, 'page not found')
    await expectNoRawTranslationKeys(page, 'page not found')
    await page.getByRole('button', { name: 'Back to dashboard' }).or(page.getByRole('link', { name: 'Back to dashboard' })).click()
    await expect(page).toHaveURL(/\/dashboard$/)
  })

  test('C-SET-71 /no-access for a signed-in user offers Back to your dashboard', async ({ page, admin }) => {
    await signInToConsole(page, admin)
    await page.goto('/no-access')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    await page.getByRole('button', { name: 'Back to your dashboard' }).or(page.getByRole('link', { name: 'Back to your dashboard' })).click()
    await expect(page).toHaveURL(/\/dashboard$/)
  })

  test('C-SET-72 the wizard\'s pages for a signed-in admin do not show a form either', async ({ page, admin }) => {
    await signInToConsole(page, admin)
    for (const path of ['/setup/tenant', '/setup/admin']) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: /Create your tenant|Create admin account/ })).toHaveCount(0)
    }
  })
})
