import { expect, knownBug, test, toast } from '../../../lib/qa/fixtures'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import { adoptAuthenticator, apiSession, apiSessionNoMfa, enrolTotp, signIn, statusOf, wrongCode } from './mfa'

// Identity › MFA › the step-up dialog (docs/qa/README.md, I-MFA).
//
// A user who signs in with the password alone holds an acr=1 session. Once the
// account has a second factor, removing it needs a fresh step-up: the API
// answers 403 step_up_required, the dialog opens, and the original request is
// retried once the factor is proven.

test.setTimeout(90_000)

const VERIFY = { method: 'POST', path: '/api/v1/mfa/step-up/verify' } as const

/** A signed-in acr=1 browser whose account then gets TOTP through the API. */
async function acr1WithTotp(page: import('@playwright/test').Page, readyUser: (o: { label: string }) => Promise<import('../../../lib/qa/fixtures').CreatedUser>, label: string) {
  const user = await readyUser({ label })
  await signIn(page, user)
  const session = await apiSessionNoMfa(user)
  const enrolled = await enrolTotp(session)
  await session.dispose()
  const enrolledUser = { ...user, totpSecret: enrolled.secret, totpLastStep: enrolled.auth.lastStep }
  adoptAuthenticator(enrolledUser, enrolled.auth)
  return { user: enrolledUser, enrolled }
}

test.describe('step-up dialog', () => {
  test('I-MFA-18 a sensitive action opens the dialog; the right code elevates the session and the original request is retried', async ({ page, readyUser }) => {
    const { user, enrolled } = await acr1WithTotp(page, readyUser, 'qa-step')
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()

    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByText('This is a sensitive action.')).toBeVisible()
    await dialog.getByRole('textbox', { name: 'Authenticator app code' }).fill(await enrolled.auth.code())
    await expectExactlyOneWrite(
      page,
      VERIFY,
      () => dialog.getByRole('button', { name: 'Verify' }).click(),
      () => expect(toast(page, 'Authenticator app removed')).toBeVisible(),
    )
    await expect(dialog).toBeHidden()
    const session = await apiSessionNoMfa(user)
    try {
      expect((await statusOf(session)).is_totp_enabled).toBe(false)
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-19 the dialog offers each factor the account holds; a backup code is chosen, works once, and a wrong code is shown in the dialog', async ({ page, readyUser }) => {
    const { user, enrolled } = await acr1WithTotp(page, readyUser, 'qa-step2')
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(dialog.getByRole('radiogroup', { name: 'Verification method' })).toBeVisible()
    const methods = dialog.getByRole('radio')
    await expect(methods.filter({ hasText: /Authenticator/ })).toBeChecked()
    await methods.filter({ hasText: /Backup code/i }).click()

    // A wrong code: an inline alert, the dialog stays open, nothing is removed.
    const code = dialog.getByRole('textbox', { name: /Backup code/i })
    await code.fill('not-a-real-code')
    await dialog.getByRole('button', { name: 'Verify' }).click()
    await expect(dialog.getByRole('alert').filter({ hasText: /\w/ })).toBeVisible()
    await expect(dialog).toBeVisible()

    await code.fill(enrolled.codes[0])
    await dialog.getByRole('button', { name: 'Verify' }).click()
    await expect(toast(page, 'Authenticator app removed')).toBeVisible()
    const session = await apiSessionNoMfa(user)
    try {
      expect(await statusOf(session)).toMatchObject({ is_totp_enabled: false, backup_codes_count: 0 })
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-39 Cancel closes the dialog: nothing is removed and no verification is sent', async ({ page, readyUser }) => {
    const { user } = await acr1WithTotp(page, readyUser, 'qa-step3')
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(dialog).toBeVisible()
    await expectNoWrite(page, VERIFY, () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await expect(page.getByText('Authenticator app is active')).toBeVisible()
    const session = await apiSession(user)
    try {
      expect((await statusOf(session)).is_totp_enabled).toBe(true)
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-40 the verification code field wants the full length; a wrong full-length code is refused with a message', async ({ page, readyUser }) => {
    const { user } = await acr1WithTotp(page, readyUser, 'qa-step4')
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    const code = dialog.getByRole('textbox', { name: 'Authenticator app code' })
    const verify = dialog.getByRole('button', { name: 'Verify' })
    await expect(verify).toBeDisabled()
    await code.fill('12345')
    await expect(verify).toBeDisabled()
    await code.fill(wrongCode(user.totpSecret!))
    await verify.click()
    await expect(dialog.getByRole('alert').filter({ hasText: /\w/ })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Verify' })).toBeEnabled()
  })

  test('I-MFA-53 double click on Verify in the dialog: one verification write', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const { enrolled } = await acr1WithTotp(page, readyUser, 'qa-step6')
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
    await dialog.getByRole('textbox', { name: 'Authenticator app code' }).fill(await enrolled.auth.code())
    await expectExactlyOneWrite(
      page,
      VERIFY,
      () => dialog.getByRole('button', { name: 'Verify' }).dblclick(),
      () => expect(toast(page, 'Authenticator app removed')).toBeVisible(),
    )
  })

  test('I-MFA-41 the first factor needs no step-up; a second one asks for it (403 step_up_required)', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-step5' })
    await signIn(page, user)
    const session = await apiSessionNoMfa(user)
    try {
      // Nothing enrolled yet: the challenge has nothing to offer.
      const none = await session.call('POST', '/api/v1/mfa/step-up/challenge', {})
      expect(none.status, JSON.stringify(none.body)).toBeGreaterThanOrEqual(400)
      // The first factor is accepted at acr=1.
      await enrolTotp(session)
      // A further factor, and a removal, at acr=1 are refused until a step-up.
      for (const [method, url] of [
        ['POST', '/api/v1/mfa/webauthn/register/begin'],
        ['POST', '/api/v1/mfa/backup-codes/regenerate'],
        ['DELETE', '/api/v1/mfa/totp'],
        ['POST', '/api/v1/mfa/reset'],
      ] as const) {
        const res = await session.call(method, url, {})
        expect(res.status, `${method} ${url}: ${JSON.stringify(res.body)}`).toBe(403)
        expect(JSON.stringify(res.body)).toContain('step_up_required')
      }
    } finally {
      await session.dispose()
    }
  })
})
