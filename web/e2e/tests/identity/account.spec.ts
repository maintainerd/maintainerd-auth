import { IDENTITY } from '../../lib/stack'
import { expect, submitPassword, test } from '../../lib/test'

// UIX-115: an account page that needs a fresh sign-in (DELETE /account answers
// reauthentication_required) sends the user to /login?return_to=<page>, and the
// sign-in lands back on that page.
//
// Not covered: the reauthentication_required answer itself. It needs a
// password-less account or a sign-in older than the step-up window (5 min by
// default), and the suite seeds neither; the page's own test covers the button.
test('a sign-in with an account return_to lands back on that page, nothing else does', async ({ page, seed }) => {
  const user = seed.users.reauthReturn

  // A return path that is not an allowlisted account page is ignored.
  await page.goto(`${IDENTITY}/login?return_to=${encodeURIComponent('//evil.example/account/delete')}`)
  await submitPassword(page, user)
  await expect(page).toHaveURL(`${IDENTITY}/account/profile`)

  // Signed out, as the page's "Sign in again" leaves the browser.
  await page.context().clearCookies()

  await page.goto(`${IDENTITY}/login?return_to=${encodeURIComponent('/account/delete')}`)
  await submitPassword(page, user)
  await expect(page).toHaveURL(`${IDENTITY}/account/delete`)
  await expect(page.getByRole('button', { name: 'Delete my account' })).toBeVisible()
})
