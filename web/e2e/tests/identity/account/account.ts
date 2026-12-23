import { expect, type Page } from '@playwright/test'
import type { CreatedUser } from '../../../lib/qa/fixtures'
import { IDENTITY } from '../../../lib/stack'
import { authenticatorFor, submitPassword } from '../../../lib/test'

// Page helpers shared by the identity QA lanes (sessions, mfa, account,
// consent, account-deletion): the person signs in at the hosted login with no
// relying party, so the sign-in lands on /account/profile.

/** Signs `user` in at the hosted login (TOTP when enrolled); lands on the account area. */
export async function signInToIdentity(page: Page, user: CreatedUser, returnTo?: string): Promise<void> {
  await page.goto(`${IDENTITY}/login${returnTo ? `?return_to=${encodeURIComponent(returnTo)}` : ''}`)
  await submitPassword(page, user)
  if (user.totpSecret) {
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorFor(user).code())
    await page.getByRole('button', { name: 'Verify' }).click()
  }
  await expect(page).toHaveURL(`${IDENTITY}${returnTo ?? '/account/profile'}`)
}
