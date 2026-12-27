import { RelyingParty } from '../../lib/rp'
import { OTHER_RP, RP } from '../../lib/seed'
import { smsCodeAfter, smsMark } from '../../lib/sms'
import { IDENTITY } from '../../lib/stack'
import { expect, test } from '../../lib/test'

// UIX-118: SMS sign-in against the real stack. The code is the one the server
// generated, read from its development log (lib/sms.ts). Serial: the log does
// not say which phone a code was for.
test.describe.configure({ mode: 'serial' })

test.describe('SMS sign-in', () => {
  for (const [where, client, origin] of [
    ['on this domain', 'rpClientId', RP],
    ['on another domain (OAU-047)', 'otherRpClientId', OTHER_RP],
  ] as const) test(`a wrong code is refused, the right one signs in to the relying party ${where}`, async ({ page, seed }) => {
    const user = seed.users.sms
    const rp = new RelyingParty(page, seed[client], origin)
    await rp.authorize()
    await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()

    // The way the login page sends a sign-in to SMS: the flow's query kept.
    await page.goto(`${IDENTITY}/sms-login${new URL(page.url()).search}`)
    await expect(page.getByRole('heading', { name: 'Sign in with SMS' })).toBeVisible()
    await page.getByRole('textbox', { name: 'Phone number' }).fill(user.phone!)
    const mark = smsMark()
    await page.getByRole('button', { name: 'Send code' }).click()
    const code = await smsCodeAfter(mark)

    const wrong = code === '000000' ? '111111' : '000000'
    await page.getByRole('textbox', { name: 'Verification code' }).fill(wrong)
    await page.getByRole('button', { name: 'Verify & sign in' }).click()
    // The "Verification code sent" toast is also role=alert and may still be on screen.
    await expect(page.getByRole('alert').filter({ hasText: 'invalid or expired' })).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/sms-login`))

    await page.getByRole('textbox', { name: 'Verification code' }).fill(code)
    await page.getByRole('button', { name: 'Verify & sign in' }).click()

    const { claims } = await rp.signedIn()
    expect(claims.acr).toBe('1')
  })
})
