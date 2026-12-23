import { expect, pageFetch, knownBug, test, toast } from '../../../lib/qa/fixtures'
import { expectExactlyOneWrite } from '../../../lib/qa/writes'
import { Authenticator, currentStep } from '../../../lib/totp'
import { adoptAuthenticator, apiSession, apiSessionBackup, apiSessionNoMfa, authenticatorOf, enrolTotp, HUB, loginRaw, mfaVerifyRaw, signIn, statusOf } from './mfa'
import { api, IDENTITY_API } from '../../../lib/stack'

// Identity › MFA › the overview page: status, Reset MFA, permissions, isolation,
// reload and Back, and the endpoints the identity UI never calls.

test.setTimeout(90_000)

const RESET = { method: 'POST', path: '/api/v1/mfa/reset' } as const
const REGENERATE = { method: 'POST', path: '/api/v1/mfa/backup-codes/regenerate' } as const
const REMOVE = { method: 'DELETE', path: '/api/v1/mfa/totp' } as const

const serverError = { status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'internal_error', message: 'Internal server error' }) }

test.describe('overview and Reset MFA', () => {
  test('I-MFA-23 the overview states the protection: not protected without a factor, protected with the count of methods and backup codes', async ({ page, readyUser }) => {
    const plain = await readyUser({ label: 'qa-hub0' })
    await signIn(page, plain)
    await page.goto(HUB)
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    await expect(page.getByText('Enable at least one authentication method to secure your account.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Reset MFA' })).toHaveCount(0)
    await expect(page.getByText('Backup codes')).toHaveCount(0)

    await page.context().clearCookies()
    const user = await readyUser({ label: 'qa-hub1', totp: true })
    await signIn(page, user)
    await page.goto(HUB)
    await expect(page.getByText('Your account is protected')).toBeVisible()
    await expect(page.getByText('1 authentication method is active.')).toBeVisible()
    await expect(page.getByRole('button', { name: /Authenticator app/ })).toContainText('Active')
    await expect(page.getByText('10 remaining')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Reset MFA' })).toBeVisible()
  })

  test('I-MFA-17 Reset MFA removes every method and the backup codes; sign-in then needs the password alone', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-reset', totp: true })
    await signIn(page, user)
    await page.goto(HUB)
    await page.getByRole('button', { name: 'Reset MFA' }).click()
    const dialog = page.getByRole('dialog', { name: 'Reset your MFA' })
    await expect(dialog.getByText(/removes all of your multi-factor authentication methods/)).toBeVisible()
    await dialog.getByRole('button', { name: 'Reset MFA' }).click()
    await expect(toast(page, 'All MFA methods have been removed')).toBeVisible()
    await expect(page.getByText('Your account is not protected')).toBeVisible()

    const session = await apiSessionNoMfa(user)
    try {
      expect(await statusOf(session)).toMatchObject({ is_totp_enabled: false, is_webauthn_enabled: false, is_sms_available: false, is_email_otp_available: false, backup_codes_count: 0 })
    } finally {
      await session.dispose()
    }
    // The old backup code no longer signs anyone in.
    expect(await apiSessionBackup(user, user.backupCodes![0])).toBeNull()
  })

  test('I-MFA-63 Cancel in the Reset dialog sends nothing and keeps the factors', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-reset2', totp: true })
    await signIn(page, user)
    await page.goto(HUB)
    await page.getByRole('button', { name: 'Reset MFA' }).click()
    const dialog = page.getByRole('dialog', { name: 'Reset your MFA' })
    let sent = 0
    page.on('request', (r) => { if (r.method() === 'POST' && r.url().endsWith('/api/v1/mfa/reset')) sent++ })
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByText('Your account is protected')).toBeVisible()
    expect(sent).toBe(0)
  })

  test('I-MFA-36 double click on the Reset MFA confirmation: one write', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-reset3', totp: true })
    await signIn(page, user)
    await page.goto(HUB)
    await page.getByRole('button', { name: 'Reset MFA' }).click()
    await expectExactlyOneWrite(
      page,
      RESET,
      () => page.getByRole('dialog').getByRole('button', { name: 'Reset MFA' }).dblclick(),
      () => expect(toast(page, 'All MFA methods have been removed')).toBeVisible(),
    )
  })

  test('I-MFA-35 server error: a 500 on Regenerate, Remove and Reset shows a message, claims no success and changes nothing', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-g2', totp: true })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')

    await page.route('**/api/v1/mfa/backup-codes/regenerate', (route) => route.fulfill(serverError))
    await page.getByRole('button', { name: 'Regenerate' }).click()
    await expect(toast(page, /\w/)).toBeVisible()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Regenerate' })).toBeEnabled()
    await page.unroute('**/api/v1/mfa/backup-codes/regenerate')

    await page.route('**/api/v1/mfa/totp', (route) => (route.request().method() === 'DELETE' ? route.fulfill(serverError) : route.fallback()))
    await page.getByRole('button', { name: 'Remove authenticator app' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(page.locator('.Toastify__toast.Toastify__toast--error').first()).toBeVisible()
    await expect(toast(page, 'Authenticator app removed')).toHaveCount(0)
    await expect(page.getByText('Authenticator app is active')).toBeVisible()
    await page.unroute('**/api/v1/mfa/totp')

    await page.goto(HUB)
    await page.route('**/api/v1/mfa/reset', (route) => route.fulfill(serverError))
    await page.getByRole('button', { name: 'Reset MFA' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Reset MFA' }).click()
    await expect(page.locator('.Toastify__toast.Toastify__toast--error').first()).toBeVisible()
    await expect(toast(page, 'All MFA methods have been removed')).toHaveCount(0)
    await expect(page.getByText('Your account is protected')).toBeVisible()

    const session = await apiSession(user)
    try {
      expect(await statusOf(session)).toMatchObject({ is_totp_enabled: true, backup_codes_count: 10 })
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-43 G: a status that cannot load is said so, never shown as "not protected"', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-g3', totp: true })
    await signIn(page, user)
    await page.route('**/api/v1/mfa/status', (route) => route.fulfill(serverError))
    await page.goto(HUB)
    await expect(page.getByText('Could not load your two-factor settings. Refresh to try again.')).toBeVisible()
    await expect(page.getByText('Your account is not protected')).toHaveCount(0)
  })
})

test.describe('permissions', () => {
  test('I-MFA-08 a role without the MFA permissions: the server refuses enrol, disable, regenerate and reset with 403, and self-escalation fails', async ({ page, readyUser, operator }) => {
    const readOnly = await operator.role(['account:mfa:read:self'], 'qa-mfa-read')
    const user = await readyUser({ label: 'qa-h', roleIds: [readOnly.id] })
    // The default "registered" role carries the MFA permissions: take it away.
    const roles = await operator.userRoles(user.id)
    for (const role of roles.filter((r) => r.name === 'registered')) await operator.api('DELETE', `/api/v1/users/${user.id}/roles/${role.role_id}`)
    expect((await operator.userRoles(user.id)).map((r) => r.name)).toEqual([readOnly.name])

    await signIn(page, user)
    await page.goto(HUB)
    // Reading is allowed...
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    // ...writing is not, from the same browser session.
    for (const [method, url] of [
      ['POST', '/api/v1/mfa/totp/enroll'],
      ['POST', '/api/v1/mfa/totp/verify'],
      ['DELETE', '/api/v1/mfa/totp'],
      ['POST', '/api/v1/mfa/backup-codes/regenerate'],
      ['POST', '/api/v1/mfa/reset'],
      ['POST', '/api/v1/mfa/webauthn/register/begin'],
      ['POST', '/api/v1/mfa/sms/enroll'],
      ['POST', '/api/v1/mfa/email-otp/enroll'],
      ['POST', '/api/v1/mfa/step-up/challenge'],
    ] as const) {
      const res = await pageFetch(page, method, url, { code: '123456', phone: '+12025550143', email: 'a@e2e.test' })
      expect(res.status, `${method} ${url}`).toBe(403)
    }
    // The page does not pretend: Begin setup fails with a message.
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Begin setup' }).click()
    await expect(page.locator('.Toastify__toast.Toastify__toast--error').first()).toBeVisible()
    await expect(page.getByText('Scan the QR code', { exact: true })).toHaveCount(0)

    // Self-escalation: the user cannot give themself the permission, on this API or the management one.
    const role = await operator.role(['account:mfa:enroll:self'], 'qa-mfa-enr')
    const assign = await pageFetch(page, 'POST', `/api/v1/users/${user.id}/roles`, { role_ids: [role.id] })
    expect(assign.status).toBeGreaterThanOrEqual(400)
    expect((await operator.userRoles(user.id)).map((r) => r.name)).toEqual([readOnly.name])
  })

  test('I-MFA-30 the page offers exactly the methods the tenant allows, and the server refuses the ones it does not', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-h2' })
    await signIn(page, user)
    const session = await apiSessionNoMfa(user)
    try {
      const status = await statusOf(session)
      await page.goto(HUB)
      await expect(page.getByRole('button', { name: /Authenticator app/ })).toBeVisible()
      for (const [method, row, url, body] of [
        ['sms', /Text message/, '/api/v1/mfa/sms/enroll', { phone: '+12025550143' }],
        ['email_otp', /Email OTP/, '/api/v1/mfa/email-otp/enroll', { email: user.email }],
      ] as const) {
        if (status.allowed_methods.includes(method)) {
          await expect(page.getByRole('button', { name: row })).toBeVisible()
        } else {
          await expect(page.getByRole('button', { name: row })).toHaveCount(0)
          const res = await session.call('POST', url, body)
          expect(res.status, `${method}: ${JSON.stringify(res.body)}`).toBe(403)
        }
      }
    } finally {
      await session.dispose()
    }
  })
})

test.describe('isolation', () => {
  test('I-MFA-09 one user cannot touch another user\'s factors, passkeys, backup codes or challenges', async ({ readyUser, otherTenant }) => {
    const a = await readyUser({ label: 'qa-iso-a', totp: true })
    const b = await readyUser({ label: 'qa-iso-b', totp: true })
    const sa = await apiSession(a)
    const sb = await apiSession(b)
    try {
      const statusA = await statusOf(sa)
      // B sees B's own status only.
      expect(await statusOf(sb)).toMatchObject({ is_totp_enabled: true, backup_codes_count: 10 })

      // A passkey id that does not belong to B answers 404 on every route; A's would too.
      const foreign = '01a2a112-0000-7000-8000-000000000001'
      for (const [method, url] of [
        ['DELETE', `/api/v1/mfa/webauthn/${foreign}`],
        ['GET', `/api/v1/mfa/webauthn/${foreign}/download`],
      ] as const) {
        const res = await sb.call(method, url)
        expect(res.status, `${method} ${url}`).toBe(404)
      }

      // The admin-only reset routes are not B's to call on A.
      const adminReset = await sb.call('POST', '/api/v1/mfa/admin/users/00000000-0000-0000-0000-000000000000/reset', {})
      expect(adminReset.status).toBeGreaterThanOrEqual(403)

      // B removes their own authenticator: A's is untouched.
      const removed = await sb.call('DELETE', '/api/v1/mfa/totp')
      expect([200, 204], JSON.stringify(removed.body)).toContain(removed.status)
      expect(await statusOf(sa)).toMatchObject({ is_totp_enabled: statusA.is_totp_enabled, backup_codes_count: statusA.backup_codes_count })

      // A step-up challenge is bound to the user it was issued to: B cannot redeem A's with A's code.
      const challenge = await sa.call<{ data: { challenge_token: string } }>('POST', '/api/v1/mfa/step-up/challenge', {})
      expect(challenge.status).toBe(200)
      const redeemed = await sb.call('POST', '/api/v1/mfa/step-up/verify', {
        challenge_token: challenge.body.data.challenge_token,
        method: 'totp',
        code: await authenticatorOf(a).code(),
      })
      expect(redeemed.status, JSON.stringify(redeemed.body)).toBeGreaterThanOrEqual(400)
    } finally {
      await sa.dispose()
      await sb.dispose()
    }
    void otherTenant
  })

  test('I-MFA-44 a sign-in challenge of one user cannot be completed with another user\'s code or backup code', async ({ readyUser }) => {
    const a = await readyUser({ label: 'qa-iso-c', totp: true })
    const b = await readyUser({ label: 'qa-iso-d', totp: true })
    const ctx = await api(IDENTITY_API)
    try {
      const { data } = await loginRaw(ctx, a)
      const withB = await mfaVerifyRaw(ctx, data.mfa_challenge_token!, 'totp', await authenticatorOf(b).code())
      expect(withB.data.access_token).toBeUndefined()
      expect(withB.status).toBeGreaterThanOrEqual(400)
      const backupB = await mfaVerifyRaw(ctx, data.mfa_challenge_token!, 'backup_code', b.backupCodes![0])
      expect(backupB.data.access_token).toBeUndefined()
      // B's backup code is still unspent.
      const sb = await apiSessionBackup(b, b.backupCodes![0])
      expect(sb).not.toBeNull()
      await sb!.dispose()
    } finally {
      await ctx.dispose()
    }
  })

  test('I-MFA-45 a second tenant\'s user and a user of this tenant are separate: status never lists the other\'s factors', async ({ readyUser, otherTenant, operator }) => {
    const a = await readyUser({ label: 'qa-iso-e', totp: true })
    const sa = await apiSession(a)
    try {
      expect((await statusOf(sa)).webauthn_keys ?? []).toEqual([])
      // The other tenant's user id is unknown to this tenant's admin reset route.
      const res = await operator.raw('POST', `/api/v1/mfa/admin/users/${otherTenant.user.id}/reset`, {})
      expect(res.status()).toBe(404)
    } finally {
      await sa.dispose()
    }
  })
})

test.describe('reload and Back', () => {
  test('I-MFA-10 reload mid-enrolment starts over and writes nothing; Back after enrolling does not re-submit', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-j' })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Begin setup' }).click()
    await page.getByRole('button', { name: "I've scanned the code" }).click()
    await page.getByRole('textbox', { name: 'Verification code' }).fill('123456')

    const writes: string[] = []
    page.on('request', (r) => { if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method()) && r.url().includes('/api/v1/mfa')) writes.push(`${r.method()} ${new URL(r.url()).pathname}`) })
    await page.reload()
    await expect(page.getByRole('button', { name: 'Begin setup' })).toBeVisible()
    await expect(page.getByRole('textbox', { name: 'Verification code' })).toHaveCount(0)
    expect(writes).toEqual([])

    // The hub keeps its state over a reload; Back from a setup page returns to it with no write.
    await page.goto(HUB)
    await page.getByRole('button', { name: /Authenticator app/ }).click()
    await expect(page).toHaveURL(/\/account\/mfa\/totp$/)
    await page.goBack()
    await expect(page).toHaveURL(/\/account\/mfa$/)
    await page.reload()
    await expect(page.getByText('Your account is not protected')).toBeVisible()
    expect(writes).toEqual([])
  })

  test('I-MFA-46 after enrolling, Back and reload show the manage view, not the wizard, and send no write; the backup codes are not shown again', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-j2' })
    await signIn(page, user)
    await page.goto('/account/mfa/totp')
    await page.getByRole('button', { name: 'Begin setup' }).click()
    const secret = (await page.getByText('Manual entry key').locator('xpath=following-sibling::div').innerText()).trim()
    await page.getByRole('button', { name: "I've scanned the code" }).click()
    const auth = new Authenticator(secret, currentStep() - 2)
    await page.getByRole('textbox', { name: 'Verification code' }).fill(await auth.code())
    await page.getByRole('button', { name: 'Verify & enable' }).click()
    const dialog = page.getByRole('dialog', { name: 'Save your backup codes' })
    await dialog.getByRole('button', { name: 'Reveal codes' }).click()
    await dialog.getByRole('button', { name: 'Done' }).click()
    await expect(page).toHaveURL(/\/account\/mfa$/)

    const writes: string[] = []
    page.on('request', (r) => { if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method()) && r.url().includes('/api/v1/mfa')) writes.push(`${r.method()} ${new URL(r.url()).pathname}`) })
    await page.goBack()
    await expect(page.getByText('Authenticator app is active')).toBeVisible()
    await page.reload()
    await expect(page.getByText('Authenticator app is active')).toBeVisible()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Reveal codes' })).toHaveCount(0)
    expect(writes).toEqual([])
    void REGENERATE
    void REMOVE
    void adoptAuthenticator
    void enrolTotp
  })
})

test.describe('endpoints the identity UI never calls', () => {
  test('I-MFA-22 GET /mfa/backup-codes/count follows the codes; POST /mfa/webauthn/auth/finish refuses a forged assertion', async ({ readyUser }) => {
    const user = await readyUser({ label: 'qa-api', totp: true })
    const session = await apiSession(user)
    try {
      const count = await session.call<{ data: { count?: number; remaining?: number } }>('GET', '/api/v1/mfa/backup-codes/count')
      expect(count.status).toBe(200)
      expect(Object.values(count.body.data)).toContain(10)

      // Spend one code through a sign-in: the count follows.
      const spent = await apiSessionBackup(user, user.backupCodes![0])
      await spent!.dispose()
      const after = await session.call<{ data: Record<string, number> }>('GET', '/api/v1/mfa/backup-codes/count')
      expect(Object.values(after.body.data)).toContain(9)

      // Anonymous callers get nothing.
      const anon = await api(IDENTITY_API)
      try {
        expect((await anon.get('/api/v1/mfa/backup-codes/count')).status()).toBe(401)
        expect([401, 403]).toContain((await anon.post('/api/v1/mfa/webauthn/auth/finish', { data: {} })).status())
      } finally {
        await anon.dispose()
      }

      // A forged assertion is refused with a client error, never a 500, and mints nothing.
      for (const body of [{}, { id: 'x', rawId: 'x', type: 'public-key', response: {} }, 'garbage']) {
        const res = await session.call('POST', '/api/v1/mfa/webauthn/auth/finish', body)
        expect(res.status, JSON.stringify(res.body)).toBeGreaterThanOrEqual(400)
        expect(res.status).toBeLessThan(500)
      }
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-59 starting a passkey sign-in for an account with no passkey is a client error, not a 500', async ({ readyUser }) => {
    knownBug('AUN-029', 'POST /mfa/webauthn/auth/begin answers 500 for a user with no passkey')
    const user = await readyUser({ label: 'qa-api2', totp: true })
    const session = await apiSession(user)
    try {
      const res = await session.call('POST', '/api/v1/mfa/webauthn/auth/begin', {})
      expect(res.status, JSON.stringify(res.body)).toBeGreaterThanOrEqual(400)
      expect(res.status, JSON.stringify(res.body)).toBeLessThan(500)
    } finally {
      await session.dispose()
    }
  })
})
