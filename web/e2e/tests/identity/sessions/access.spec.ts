import { expect, pageFetch, test } from '../../../lib/qa/fixtures'
import { signInToIdentity } from '../account/account'
import { apiSignIn, statusOf } from './sessions'

// Identity › Sessions, case H: an account without the session permissions.

const SESSIONS = '/api/v1/account/sessions'

test('I-SES-08 an account whose role lacks the session permissions: no list, no revoke, 403 from its browser', async ({ page, readyUser, operator }) => {
  const user = await readyUser({ label: 'qa-ses-noperm' })
  await signInToIdentity(page, user)
  for (const role of await operator.userRoles(user.id)) {
    expect((await operator.raw('DELETE', `/api/v1/users/${user.id}/roles/${role.role_id}`)).status()).toBe(200)
  }
  // A sign-in made after the role was taken away carries no session permission.
  const signIn = await apiSignIn(user)
  expect(await statusOf(signIn, 'GET', SESSIONS)).toBe(403)
  expect(await statusOf(signIn, 'DELETE', `${SESSIONS}/others`)).toBe(403)
  expect(await statusOf(signIn, 'DELETE', SESSIONS)).toBe(403)
  expect(await statusOf(signIn, 'DELETE', `${SESSIONS}/${signIn.sid}`)).toBe(403)

  // The browser that was already signed in is refused too, on the next request.
  expect([401, 403]).toContain((await pageFetch(page, 'GET', SESSIONS)).status)
  expect([401, 403]).toContain((await pageFetch(page, 'DELETE', `${SESSIONS}/others`)).status)
})
