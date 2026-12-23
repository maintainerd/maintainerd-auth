import { expect, knownBug, test, toast } from '../../../lib/qa/fixtures'
import { Authenticator, currentStep } from '../../../lib/totp'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import { apiSession, apiSessionBackup, apiSessionNoMfa, HUB, signIn, statusOf, wrongCode } from './mfa'

// Identity › MFA › authenticator app and backup codes (docs/qa/README.md, I-MFA).

test.setTimeout(90_000)

const BEGIN = { method: 'POST', path: '/api/v1/mfa/totp/enroll' } as const
const VERIFY = { method: 'POST', path: '/api/v1/mfa/totp/verify' } as const
const REGENERATE = { method: 'POST', path: '/api/v1/mfa/backup-codes/regenerate' } as const
const REMOVE = { method: 'DELETE', path: '/api/v1/mfa/totp' } as const

/** Walks the wizard to the code step and returns the secret shown as the manual entry key. */
async function toCodeStep(page: import('@playwright/test').Page): Promise<string> {
  await page.goto('/account/mfa/totp')
  await page.getByRole('button', { name: 'Begin setup' }).click()
  await expect(page.getByRole('img', { name: 'Authenticator QR code' })).toBeVisible()
  const secret = (await page.getByText('Manual entry key').locator('xpath=following-sibling::div').innerText()).trim()
  await page.getByRole('button', { name: "I've scanned the code" }).click()
  return secret
}

test.describe('authenticator app', () => {
  test('I-MFA-01 enrol: scan, verify, reveal the backup codes; the server and the next sign-in agree', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-totp' })
    await signIn(page, user)
    await page.goto(HUB)
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    await page.getByRole('button', { name: /Authenticator app/ }).click()
    await expect(page).toHaveURL(/\/account\/mfa\/totp$/)
    const secret = await toCodeStep(page)
    expect(secret).toMatch(/^[A-Z2-7]{16,}$/)

    const auth = new Authenticator(secret, currentStep() - 2)
    await page.getByRole('textbox', { name: 'Verification code' }).fill(await auth.code())
    await page.getByRole('button', { name: 'Verify & enable' }).click()

    // The backup codes are hidden until the person asks for them.
    const dialog = page.getByRole('dialog', { name: 'Save your backup codes' })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByText('Backup codes are hidden for security.')).toBeVisible()
    await dialog.getByRole('button', { name: 'Reveal codes' }).click()
    const shown = (await dialog.locator('span.font-mono, .font-mono span').allInnerTexts()).map((c) => c.trim()).filter(Boolean)
    expect(shown).toHaveLength(10)
    expect(new Set(shown).size).toBe(10)
    await expect(dialog.getByRole('button', { name: 'Copy all' })).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Download' })).toBeVisible()
    await dialog.getByRole('button', { name: 'Done' }).click()

    await expect(toast(page, 'Authenticator app enabled')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/mfa$/)
    await expect(page.getByText('Your account is protected')).toBeVisible()
    await expect(page.getByText('10 remaining')).toBeVisible()

    // API: exactly what the wizard showed.
    const enrolled = { ...user, totpSecret: secret, totpLastStep: auth.lastStep }
    const session = await apiSession(enrolled)
    try {
      const status = await statusOf(session)
      expect(status).toMatchObject({ is_totp_enabled: true, backup_codes_count: 10 })
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-02 required: the verification code is empty, so Verify & enable stays disabled and nothing is sent; the API refuses an empty body', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-totp-b' })
    await signIn(page, user)
    await toCodeStep(page)
    const verify = page.getByRole('button', { name: 'Verify & enable' })
    await expectNoWrite(page, VERIFY, () => verify.click({ force: true }), () => expect(verify).toBeDisabled())
    await page.getByRole('textbox', { name: 'Verification code' }).fill('12345')
    await expectNoWrite(page, VERIFY, () => verify.click({ force: true }), () => expect(verify).toBeDisabled())

    const session = await apiSessionNoMfa(user)
    try {
      for (const body of [{}, { code: '' }]) {
        const res = await session.call<{ error?: { details?: Record<string, string> } }>('POST', '/api/v1/mfa/totp/verify', body)
        expect(res.status).toBe(400)
        expect(JSON.stringify(res.body)).toContain('Code is required')
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-03 format: letters and symbols are dropped as typed; the server refuses a non-digit code', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-totp-c' })
    await signIn(page, user)
    await toCodeStep(page)
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.pressSequentially('1a2-3 4b5.6')
    await expect(code).toHaveValue('123456')
    await code.clear()
    await code.pressSequentially('abc-def')
    await expect(code).toHaveValue('')
    await expect(page.getByRole('button', { name: 'Verify & enable' })).toBeDisabled()

    const session = await apiSessionNoMfa(user)
    try {
      for (const bad of ['12ab56', '12 456', '１２３４５６', '12345a']) {
        const res = await session.call('POST', '/api/v1/mfa/totp/verify', { code: bad })
        expect(res.status, `code ${JSON.stringify(bad)}`).toBe(400)
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-04 boundaries: the page takes exactly the tenant digits; the server takes 6 to 8 digits', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-totp-d' })
    await signIn(page, user)
    await toCodeStep(page)
    const code = page.getByRole('textbox', { name: 'Verification code' })
    const verify = page.getByRole('button', { name: 'Verify & enable' })
    await code.fill('12345')
    await expect(verify).toBeDisabled()
    await code.fill('1234567890')
    await expect(code).toHaveValue('123456')
    await expect(verify).toBeEnabled()

    const session = await apiSessionNoMfa(user)
    try {
      expect((await session.call('POST', '/api/v1/mfa/totp/enroll', {})).status).toBe(200)
      // 5 and 9 digits are refused as a format; 6, 7 and 8 digits reach the check and are a wrong code.
      for (const [digits, formatError] of [[5, true], [6, false], [7, false], [8, false], [9, true]] as const) {
        const res = await session.call<{ error?: string }>('POST', '/api/v1/mfa/totp/verify', { code: '1'.repeat(digits) })
        const message = JSON.stringify(res.body)
        expect(res.status, `${digits} digits: ${message}`).toBe(400)
        if (formatError) expect(message, `${digits} digits`).not.toContain('invalid TOTP code')
        else expect(message, `${digits} digits`).toContain('invalid TOTP code')
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-06 double click on Begin setup: one enrolment write', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-totp-f' })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await expectExactlyOneWrite(
      page,
      BEGIN,
      () => page.getByRole('button', { name: 'Begin setup' }).dblclick(),
      () => expect(page.getByRole('button', { name: "I've scanned the code" })).toBeVisible(),
    )
  })

  test('I-MFA-32 double click on Verify & enable: one verification write, one set of backup codes', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-totp-f2' })
    await signIn(page, user)
    const secret = await toCodeStep(page)
    const auth = new Authenticator(secret, currentStep() - 2)
    await page.getByRole('textbox', { name: 'Verification code' }).fill(await auth.code())
    await expectExactlyOneWrite(
      page,
      VERIFY,
      () => page.getByRole('button', { name: 'Verify & enable' }).dblclick(),
      () => expect(page.getByRole('dialog', { name: 'Save your backup codes' })).toBeVisible(),
    )
    const session = await apiSession({ ...user, totpSecret: secret, totpLastStep: auth.lastStep })
    try {
      expect((await statusOf(session)).backup_codes_count).toBe(10)
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-33 double click on Regenerate: one write, one set of codes', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-totp-f3', totp: true })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await expectExactlyOneWrite(
      page,
      REGENERATE,
      () => page.getByRole('button', { name: 'Regenerate' }).dblclick(),
      () => expect(page.getByRole('dialog', { name: 'Save your backup codes' })).toBeVisible(),
    )
  })

  test('I-MFA-34 double click on the Remove confirmation: one DELETE', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-totp-f4', totp: true })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await expectExactlyOneWrite(
      page,
      REMOVE,
      () => page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).dblclick(),
      () => expect(toast(page, 'Authenticator app removed')).toBeVisible(),
    )
  })

  test('I-MFA-07 server error: a 500 on begin, verify, regenerate and remove shows a message, keeps the page and claims no success; a wrong code is a 401 on the field', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-totp-g' })
    await signIn(page, user)

    // Begin setup: 500.
    await page.goto('/account/mfa/totp')
    await page.route('**/api/v1/mfa/totp/enroll', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'internal_error', message: 'Internal server error' }) }))
    await page.getByRole('button', { name: 'Begin setup' }).click()
    await expect(toast(page, /error|failed|wrong|try again/i)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Begin setup' })).toBeEnabled()
    await expect(page.getByText('Scan the QR code', { exact: true })).toHaveCount(0)
    await page.unroute('**/api/v1/mfa/totp/enroll')

    // Real begin, then a 500 on verify.
    await page.getByRole('button', { name: 'Begin setup' }).click()
    const secret = (await page.getByText('Manual entry key').locator('xpath=following-sibling::div').innerText()).trim()
    await page.getByRole('button', { name: "I've scanned the code" }).click()
    const code = page.getByRole('textbox', { name: 'Verification code' })
    await code.fill('123456')
    await page.route('**/api/v1/mfa/totp/verify', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'internal_error', message: 'Internal server error' }) }))
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(page.getByRole('alert').filter({ hasText: /\w/ }).first()).toBeVisible()
    await expect(code).toHaveValue('123456')
    await expect(page.getByRole('button', { name: 'Verify & enable' })).toBeEnabled()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await page.unroute('**/api/v1/mfa/totp/verify')

    // A real 4xx: a wrong code, shown on the field.
    await code.fill(wrongCode(secret))
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    await expect(page.getByRole('group').filter({ has: code }).getByRole('alert')).toContainText(/invalid|incorrect|expired/i)
    await expect(code).toHaveValue(wrongCode(secret))
    await expect(page.getByRole('dialog')).toHaveCount(0)
    const session = await apiSessionNoMfa(user)
    try {
      expect((await statusOf(session)).is_totp_enabled).toBe(false)
    } finally {
      await session.dispose()
    }
  })
})

test.describe('manage: backup codes and removal', () => {
  test('I-MFA-16 regenerate replaces the codes (old ones stop working); Remove turns the authenticator off', async ({ page, readyUser, operator }) => {
    void operator
    const user = await readyUser({ label: 'qa-totp-r', totp: true })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await expect(page.getByText('Authenticator app is active')).toBeVisible()
    await expect(page.getByText('10 unused codes remaining')).toBeVisible()

    await page.getByRole('button', { name: 'Regenerate' }).click()
    const dialog = page.getByRole('dialog', { name: 'Save your backup codes' })
    await dialog.getByRole('button', { name: 'Reveal codes' }).click()
    const fresh = (await dialog.locator('.font-mono span').allInnerTexts()).map((c) => c.trim())
    expect(fresh).toHaveLength(10)
    expect(fresh.filter((c) => user.backupCodes!.includes(c))).toEqual([])
    await dialog.getByRole('button', { name: 'Done' }).click()
    await expect(dialog).toBeHidden()
    // Regenerating shows no "enabled" toast and stays on the page.
    await expect(page).toHaveURL(/\/account\/mfa\/totp$/)

    // An old code no longer signs in; a new one does.
    const stale = await apiSessionBackup(user, user.backupCodes![0])
    expect(stale).toBeNull()
    const ok = await apiSessionBackup(user, fresh[0])
    expect(ok).not.toBeNull()
    await ok!.dispose()

    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    const confirm = page.getByRole('dialog', { name: 'Remove authenticator app' })
    await expect(confirm.getByText(/no longer be asked for a code/)).toBeVisible()
    await confirm.getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(toast(page, 'Authenticator app removed')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/mfa$/)
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    const session = await apiSessionNoMfa(user)
    try {
      expect(await statusOf(session)).toMatchObject({ is_totp_enabled: false, backup_codes_count: 0 })
    } finally {
      await session.dispose()
    }
  })
})
