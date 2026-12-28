import { RelyingParty } from '../../lib/rp'
import { OTHER_RP } from '../../lib/seed'
import { IDENTITY, NEXT_PASSWORD } from '../../lib/stack'
import { authenticatorFor, expect, submitPassword, test } from '../../lib/test'

// OAU-047: an app on another registrable domain than the hosted login, which is
// what most connected apps are. Every way through the login page must end back
// at the app, not at the login page again. SMS is in sms.spec.ts.

test.describe('sign-in to an app on another domain', () => {
  test('password, then the live session answers the next request (SSO)', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.otherRpClientId, OTHER_RP)
    await rp.authorize()
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
    await submitPassword(page, seed.users.otherSite)
    const { claims } = await rp.signedIn()
    expect(claims.amr).toContain('pwd')

    await rp.authorize()
    expect((await rp.signedIn()).claims.sub).toBe(claims.sub)

    // The session is the hosted login's own: it opens the account pages too.
    await page.goto(`${IDENTITY}/account/profile`)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
    await expect(page.getByRole('heading', { name: 'Profile', level: 1 })).toBeVisible()
  })

  test('password + TOTP', async ({ page, seed }) => {
    const user = seed.users.otherSiteTotp
    const rp = new RelyingParty(page, seed.otherRpClientId, OTHER_RP)
    await rp.authorize()
    await submitPassword(page, user)
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorFor(user).code())
    await page.getByRole('button', { name: 'Verify' }).click()
    expect((await rp.signedIn()).claims.acr).toBe('2')
  })

  test('a first sign-in: forced password change, then the profile', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.otherRpClientId, OTHER_RP)
    await rp.authorize()
    await submitPassword(page, seed.users.otherSiteForced)
    await page.getByRole('textbox', { name: 'New password' }).fill(NEXT_PASSWORD)
    await page.getByRole('textbox', { name: 'Confirm password' }).fill(NEXT_PASSWORD)
    await page.getByRole('button', { name: 'Set new password' }).click()
    await expect(page.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
    await page.getByRole('textbox', { name: 'First Name' }).fill('Other')
    await page.getByRole('textbox', { name: 'Last Name' }).fill('Site')
    await page.getByRole('combobox', { name: /^Gender/ }).click()
    await page.getByRole('option').first().click()
    await page.getByRole('button', { name: 'Create Profile' }).click()
    expect((await rp.signedIn()).claims.sub).toBeTruthy()
  })

  test('consent, which a new client asks for by default', async ({ page, seed }) => {
    const rp = new RelyingParty(page, seed.otherConsentClientId, OTHER_RP)
    await rp.authorize()
    await submitPassword(page, seed.users.otherSiteConsent)
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/oauth/consent/`))
    await page.getByRole('button', { name: 'Allow' }).click()
    expect((await rp.signedIn()).claims.sub).toBeTruthy()
  })
})
