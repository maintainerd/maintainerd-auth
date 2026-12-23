import { expect, test, toast } from '../../../lib/qa/fixtures'
import { IDENTITY } from '../../../lib/stack'
import { submitPassword } from '../../../lib/test'
import { apiSession, apiSessionBackup, authenticatorOf, loginRaw, mfaVerifyRaw, statusOf } from './mfa'
import { api, IDENTITY_API } from '../../../lib/stack'

// Identity › MFA › the sign-in challenge: backup (recovery) codes and trusted devices.

test.setTimeout(90_000)

test.describe('sign-in challenge', () => {
  test('I-MFA-20 a backup code stands in once: it signs in, then is spent; the count drops by one', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-rec', totp: true })
    const [first, second] = user.backupCodes!
    await page.goto(`${IDENTITY}/login`)
    await submitPassword(page, user)
    await page.getByRole('radio', { name: 'Backup code' }).check()
    await page.getByRole('textbox', { name: 'Backup code' }).fill(first)
    await page.getByRole('button', { name: 'Verify' }).click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`, { timeout: 20_000 })

    // The same code is refused the second time, on the API and on the page.
    expect(await apiSessionBackup(user, first)).toBeNull()
    const again = await apiSession({ ...user, totpSecret: user.totpSecret })
    try {
      expect((await statusOf(again)).backup_codes_count).toBe(9)
    } finally {
      await again.dispose()
    }
    const ctx = await api(IDENTITY_API)
    try {
      const { data } = await loginRaw(ctx, user)
      const refused = await mfaVerifyRaw(ctx, data.mfa_challenge_token!, 'backup_code', first)
      expect(refused.status).toBeGreaterThanOrEqual(400)
      expect(refused.data.access_token).toBeUndefined()
      // An unused code still works on the same challenge: one refusal does not burn the others.
      const ok = await mfaVerifyRaw(ctx, data.mfa_challenge_token!, 'backup_code', second)
      expect(ok.data.access_token).toBeTruthy()
    } finally {
      await ctx.dispose()
    }
  })

  test('I-MFA-37 a wrong backup code is refused on the page, with a message and no sign-in', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-rec2', totp: true })
    await page.goto(`${IDENTITY}/login`)
    await submitPassword(page, user)
    await page.getByRole('radio', { name: 'Backup code' }).check()
    await page.getByRole('textbox', { name: 'Backup code' }).fill('wrong-code-0000')
    await page.getByRole('button', { name: 'Verify' }).click()
    await expect(page.getByRole('alert').filter({ hasText: /\w/ }).first()).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
  })

  test('I-MFA-21 trust this device: the next sign-in skips the second factor, and Trusted Devices lists the browser', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-trust', totp: true })
    await page.goto(`${IDENTITY}/login`)
    await submitPassword(page, user)
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorOf(user).code())
    await page.getByRole('checkbox', { name: /Trust this device/ }).check()
    await page.getByRole('button', { name: 'Verify' }).click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`, { timeout: 20_000 })

    await page.goto('/account/devices')
    await expect(page.getByText('This device')).toBeVisible()
    await expect(page.getByText(/^Trusted \d/)).toBeVisible()

    // Sign out: the sidebar button. The session goes, the device trust stays.
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/(login|$)`))
    await page.goto(`${IDENTITY}/login`)
    await submitPassword(page, user)
    // No second factor was asked for.
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`, { timeout: 20_000 })
    await expect(page.getByRole('textbox', { name: 'Authenticator app code' })).toHaveCount(0)

    // Revoking the device brings the challenge back.
    await page.goto('/account/devices')
    await page.getByRole('button', { name: 'Revoke' }).first().click()
    await page.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, 'Device trust revoked')).toBeVisible()
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/(login|$)`))
    await page.goto(`${IDENTITY}/login`)
    await submitPassword(page, user)
    await expect(page.getByRole('textbox', { name: 'Authenticator app code' })).toBeVisible()
  })

  test('I-MFA-38 a different browser does not inherit the trust', async ({ page, browser, readyUser }) => {
    const user = await readyUser({ label: 'qa-trust2', totp: true })
    await page.goto(`${IDENTITY}/login`)
    await submitPassword(page, user)
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorOf(user).code())
    await page.getByRole('checkbox', { name: /Trust this device/ }).check()
    await page.getByRole('button', { name: 'Verify' }).click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`, { timeout: 20_000 })

    const other = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    try {
      const second = await other.newPage()
      await second.goto(`${IDENTITY}/login`)
      await submitPassword(second, user)
      await expect(second.getByRole('textbox', { name: 'Authenticator app code' })).toBeVisible()
    } finally {
      await other.close()
    }
  })
})
