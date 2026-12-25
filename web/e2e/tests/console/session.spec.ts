import { CONSOLE, IDENTITY } from '../../lib/stack'
import { expect, submitPassword, test } from '../../lib/test'

// UIX-019 / UIX-001: signing out of the console ends the session for good: a
// reload after logout must not bring the user back in.
test('sign in, log out, then reload: the user stays signed out', async ({ page, seed }) => {
  const user = seed.users.consoleSession

  await page.goto('/')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`))
  await submitPassword(page, user)

  await expect(page).toHaveURL(`${CONSOLE}/dashboard`)
  const account = page.getByRole('button', { name: /console-session E2E/ })
  await expect(account).toBeVisible()

  await account.click()
  await page.getByRole('menuitem', { name: 'Log out' }).click()
  // RP-initiated logout ends on the console's own landing page, after the API
  // call and three page loads on two hosts: more than the default 5 s on a busy runner.
  await expect(page.getByRole('heading', { name: 'Maintainerd Console' })).toBeVisible({ timeout: 20_000 })
  await expect(page).toHaveURL(new RegExp(`^${CONSOLE}/`))

  await page.reload()
  await expect(page.getByRole('heading', { name: 'Maintainerd Console' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await expect(account).toHaveCount(0)
  // The session is gone server-side too, not only from the page.
  expect(await page.evaluate(() => fetch('/api/v1/account').then((r) => r.status))).toBe(401)
})

// UIX-325: a request still running when the session ends answers 401. That must
// not reload the page: the reload cancelled the redirect that ends the SSO
// session, which then signed the user straight back in.
test('a request that answers 401 during sign-out does not sign the user back in', async ({ page, seed }) => {
  let release = () => {}
  const signedOut = new Promise<void>((resolve) => { release = resolve })
  await page.route('**/api/v1/dashboard**', async (route) => {
    await signedOut
    await route.continue().catch(() => undefined)
  })
  // Hold the redirect to the identity app until the late 401 has been handled.
  await page.route(`${IDENTITY}/oauth/end_session**`, async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 1_000))
    await route.continue().catch(() => undefined)
  })

  await page.goto('/')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await submitPassword(page, seed.users.consoleSession)
  await expect(page).toHaveURL(`${CONSOLE}/dashboard`)
  await page.getByRole('button', { name: /console-session E2E/ }).click()
  const loggedOut = page.waitForResponse((res) => new URL(res.url()).pathname.endsWith('/api/v1/logout'))
  await page.getByRole('menuitem', { name: 'Log out' }).click()
  await loggedOut
  release()

  await expect(page.getByRole('heading', { name: 'Maintainerd Console' })).toBeVisible({ timeout: 20_000 })
  await page.reload()
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
})
