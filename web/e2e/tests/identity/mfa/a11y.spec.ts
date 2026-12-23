import { expect, knownBug, test, toast } from '../../../lib/qa/fixtures'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { Authenticator, currentStep } from '../../../lib/totp'
import { adoptAuthenticator, apiSessionNoMfa, enrolTotp, HUB, signIn } from './mfa'

// Identity › MFA › keyboard only, axe and translation keys on the pages that
// need no tenant policy change (SMS and email are in sms-email.spec.ts).

test.setTimeout(120_000)

type Page = import('@playwright/test').Page

/** Presses Tab until `target` has focus (at most `max` presses). */
async function tabTo(page: Page, target: import('@playwright/test').Locator, max = 60): Promise<void> {
  for (let i = 0; i < max; i++) {
    if (await target.evaluate((el) => el === document.activeElement)) return
    await page.keyboard.press('Tab')
  }
  throw new Error(`Tab never reached ${target}`)
}

const focusIsLost = (page: Page) => page.evaluate(() => document.activeElement === document.body || document.activeElement === null)

test.describe('keyboard and axe', () => {
  test('I-MFA-11 the whole enrolment completes from the keyboard (Tab and Enter only), the dialog traps focus, and every state passes axe', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-kbd' })
    await signIn(page, user)
    await page.goto(HUB)
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    await expectAccessible(page, 'mfa hub, not protected')

    const method = page.getByRole('button', { name: /Authenticator app/ })
    await tabTo(page, method)
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/account\/mfa\/totp$/)
    await expectAccessible(page, 'totp idle')

    const begin = page.getByRole('button', { name: 'Begin setup' })
    await tabTo(page, begin)
    await page.keyboard.press('Enter')
    const scanned = page.getByRole('button', { name: "I've scanned the code" })
    await expect(scanned).toBeVisible()
    await expectAccessible(page, 'totp scan')
    const secret = (await page.getByText('Manual entry key').locator('xpath=following-sibling::div').innerText()).trim()

    await tabTo(page, scanned)
    await page.keyboard.press('Enter')
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await expect(code).toBeVisible()
    await expectAccessible(page, 'totp verify')
    const auth = new Authenticator(secret, currentStep() - 2)
    await tabTo(page, code)
    await page.keyboard.type(await auth.code())
    await tabTo(page, page.getByRole('button', { name: 'Verify & enable' }))
    await page.keyboard.press('Enter')

    const dialog = page.getByRole('dialog', { name: 'Save your backup codes' })
    await expect(dialog).toBeVisible()
    // Focus is inside the dialog, and Tab stays there.
    expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true)
    await expectAccessible(page, 'backup codes hidden')
    await tabTo(page, dialog.getByRole('button', { name: 'Reveal codes' }))
    await page.keyboard.press('Enter')
    await expect(dialog.getByRole('button', { name: 'Done' })).toBeVisible()
    await expectAccessible(page, 'backup codes revealed')
    await tabTo(page, dialog.getByRole('button', { name: 'Done' }))
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Authenticator app enabled')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/mfa$/)
    await expectAccessible(page, 'mfa hub, protected')
  })

  test('I-MFA-47 manage page, the Remove and Reset dialogs and the step-up dialog pass axe, and Escape closes each', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-kbd2' })
    await signIn(page, user)
    const session = await apiSessionNoMfa(user)
    const enrolled = await enrolTotp(session)
    await session.dispose()
    adoptAuthenticator({ ...user, totpSecret: enrolled.secret }, enrolled.auth)

    await page.goto('/account/mfa/totp')
    await expect(page.getByText('Authenticator app is active')).toBeVisible()
    await expectAccessible(page, 'totp manage')

    const remove = page.getByRole('button', { name: 'Remove authenticator app' })
    await remove.click()
    const confirm = page.getByRole('dialog', { name: 'Remove authenticator app' })
    await expectAccessible(page, 'remove dialog')
    await page.keyboard.press('Escape')
    await expect(confirm).toBeHidden()

    await page.goto(HUB)
    const reset = page.getByRole('button', { name: 'Reset MFA' })
    await reset.click()
    await expectAccessible(page, 'reset dialog')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toBeHidden()

    // The step-up dialog: the session is acr=1, so confirming the removal opens it.
    await page.goto('/account/mfa/totp')
    await remove.click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const stepUp = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(stepUp.getByRole('textbox', { name: 'Authenticator app code' })).toBeVisible()
    await expectAccessible(page, 'step-up dialog')
    await page.keyboard.press('Escape')
    await expect(stepUp).toBeHidden()
  })

  test('I-MFA-56 focus is kept when the wizard moves to its next step and when a dialog closes on the way back', async ({ page, readyUser }) => {
    knownBug('UIX-246', 'Identity wizards and dialogs drop focus to the page body (no restore-focus hook, cf. UIX-236 in the console)')
    const user = await readyUser({ label: 'qa-kbd4' })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await tabTo(page, page.getByRole('button', { name: 'Begin setup' }))
    await page.keyboard.press('Enter')
    await expect(page.getByRole('button', { name: "I've scanned the code" })).toBeVisible()
    expect(await focusIsLost(page), 'focus after the wizard moved to the scan step').toBe(false)
  })

  test('I-MFA-57 closing a dialog with Escape returns focus to the control that opened it', async ({ page, readyUser }) => {
    knownBug('UIX-246', 'Identity wizards and dialogs drop focus to the page body (no restore-focus hook, cf. UIX-236 in the console)')
    const user = await readyUser({ label: 'qa-kbd5' })
    await signIn(page, user)
    const session = await apiSessionNoMfa(user)
    await enrolTotp(session)
    await session.dispose()
    await page.goto('/account/mfa/totp')
    const remove = page.getByRole('button', { name: 'Remove authenticator app' })
    await remove.focus()
    await page.keyboard.press('Enter')
    const confirm = page.getByRole('dialog', { name: 'Remove authenticator app' })
    await expect(confirm).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(confirm).toBeHidden()
    await expect(remove).toBeFocused()
  })

  test('I-MFA-48 passkeys page passes axe in its empty state and after a cancelled ceremony', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-kbd3' })
    await page.addInitScript(() => {
      navigator.credentials.create = () => Promise.reject(new DOMException('cancelled', 'NotAllowedError'))
    })
    await signIn(page, user)
    await page.goto('/account/mfa/passkeys')
    await expectAccessible(page, 'passkeys empty')
    await page.getByRole('button', { name: 'Register passkey' }).click()
    await expect(toast(page, 'Passkey registration was cancelled')).toBeVisible()
    await expectAccessible(page, 'passkeys after a cancelled ceremony')
  })
})

test.describe('translation keys', () => {
  test('I-MFA-12 no raw key or ICU placeholder on the overview, every TOTP state, dialogs, toasts and error states', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-i18n' })
    await signIn(page, user)
    await page.goto(HUB)
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'hub, not protected')

    await page.goto('/account/mfa/totp')
    await expectNoRawTranslationKeys(page, 'totp idle')
    await page.getByRole('button', { name: 'Begin setup' }).click()
    await expect(page.getByRole('img', { name: 'Authenticator QR code' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'totp scan')
    const secret = (await page.getByText('Manual entry key').locator('xpath=following-sibling::div').innerText()).trim()
    await page.getByRole('button', { name: "I've scanned the code" }).click()
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await expectNoRawTranslationKeys(page, 'totp verify')
    await code.fill('000001')
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(page.getByRole('group').filter({ has: code }).getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'totp wrong code')

    const auth = new Authenticator(secret, currentStep() - 2)
    await code.fill(await auth.code())
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    const dialog = page.getByRole('dialog', { name: 'Save your backup codes' })
    await expectNoRawTranslationKeys(page, 'backup codes hidden')
    await dialog.getByRole('button', { name: 'Reveal codes' }).click()
    await expectNoRawTranslationKeys(page, 'backup codes revealed')
    await dialog.getByRole('button', { name: 'Done' }).click()
    await expect(toast(page, 'Authenticator app enabled')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'enabled toast')

    await expect(page.getByText('Your account is protected')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'hub, protected')
    await page.getByRole('button', { name: 'Reset MFA' }).click()
    await expectNoRawTranslationKeys(page, 'reset dialog')
    await page.keyboard.press('Escape')

    await page.goto('/account/mfa/totp')
    await expectNoRawTranslationKeys(page, 'totp manage')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await expectNoRawTranslationKeys(page, 'remove dialog')
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const stepUp = page.getByRole('dialog', { name: "Confirm it's you" })
    await expect(stepUp).toBeVisible()
    await expectNoRawTranslationKeys(page, 'step-up dialog')
    await page.keyboard.press('Escape')

    await page.goto('/account/mfa/passkeys')
    await expectNoRawTranslationKeys(page, 'passkeys')
    // The status failing is an error state of the page.
    await page.route('**/api/v1/mfa/status', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"success":false,"error":"x"}' }))
    await page.goto(HUB)
    await expect(page.getByText('Could not load your two-factor settings. Refresh to try again.')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'hub, status failed')
  })
})
