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
  // RP-initiated logout ends on the console's own landing page.
  await expect(page).toHaveURL(new RegExp(`^${CONSOLE}/`))
  await expect(page.getByRole('heading', { name: 'Maintainerd Console' })).toBeVisible()

  await page.reload()
  await expect(page.getByRole('heading', { name: 'Maintainerd Console' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await expect(account).toHaveCount(0)
  // The session is gone server-side too, not only from the page.
  expect(await page.evaluate(() => fetch('/api/v1/account').then((r) => r.status))).toBe(401)
})
