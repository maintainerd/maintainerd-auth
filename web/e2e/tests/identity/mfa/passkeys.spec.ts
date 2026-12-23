import { expect, knownBug, test, toast } from '../../../lib/qa/fixtures'
import { expectExactlyOneWrite } from '../../../lib/qa/writes'
import { IDENTITY } from '../../../lib/stack'
import { apiSession, apiSessionNoMfa, enrolTotp, signIn, statusOf, virtualAuthenticator } from './mfa'

// Identity › MFA › passkeys (WebAuthn).
//
// The browser ceremony runs with Chromium's virtual authenticator, but only on a
// stack whose WebAuthn relying-party id covers the identity host
// (WEBAUTHN_RP_ID, docs/contributing/environment-variables.md). The e2e stack
// does not set it: the id then comes from the API host (api.e2e.localhost),
// which is not a suffix of identity.e2e.localhost, and the browser refuses the
// ceremony. I-MFA-13 therefore skips itself on such a stack, and the rest of the
// passkey page is covered by stubbing navigator.credentials and by the API.

test.setTimeout(90_000)

const BEGIN = { method: 'POST', path: '/api/v1/mfa/webauthn/register/begin' } as const

const cancelCeremony = () => {
  navigator.credentials.create = () => Promise.reject(new DOMException('The operation was cancelled by the user', 'NotAllowedError'))
}

test.describe('passkeys', () => {
  test('I-MFA-13 register a named passkey, see it listed, then remove it (real ceremony, virtual authenticator)', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-pk', totp: true })
    const probe = await apiSession(user)
    let rpId = ''
    try {
      const begun = await probe.call<{ data: { publicKey: { rp: { id: string } } } }>('POST', '/api/v1/mfa/webauthn/register/begin', {})
      rpId = begun.body.data.publicKey.rp.id
    } finally {
      await probe.dispose()
    }
    const host = new URL(IDENTITY).hostname
    test.skip(host !== rpId && !host.endsWith(`.${rpId}`), `the stack's WebAuthn RP id is ${rpId}: set WEBAUTHN_RP_ID to a parent of ${host} to run the ceremony`)

    await virtualAuthenticator(page)
    await signIn(page, user)
    await page.goto('/account/mfa/passkeys')
    await expect(page.getByText("You haven't registered any passkeys yet.")).toBeVisible()
    await page.getByRole('textbox', { name: 'Passkey name (optional)' }).fill('Desk key')
    await page.getByRole('button', { name: 'Register passkey' }).click()
    await expect(toast(page, 'Passkey "Desk key" registered')).toBeVisible()
    await expect(page.getByText('1 registered passkey.')).toBeVisible()

    const session = await apiSession(user)
    try {
      const status = await statusOf(session)
      expect(status.webauthn_keys).toHaveLength(1)
      expect(status.webauthn_keys![0]).toMatchObject({ name: 'Desk key' })
    } finally {
      await session.dispose()
    }

    await page.getByRole('button', { name: 'Remove passkey Desk key' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove passkey' })
    await expect(dialog.getByText('"Desk key" will no longer be able to sign in to your account.')).toBeVisible()
    await dialog.getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(toast(page, 'Passkey removed')).toBeVisible()
    await expect(page.getByText("You haven't registered any passkeys yet.")).toBeVisible()
  })

  test('I-MFA-42 the registration API: options for the ceremony, a forged attestation refused', async ({ readyUser }) => {
    const user = await readyUser({ label: 'qa-pk2' })
    const session = await apiSessionNoMfa(user)
    try {
      const begun = await session.call<{ data: { publicKey: { rp: { id: string; name: string }; challenge: string; user: { id: string }; pubKeyCredParams: unknown[] } } }>('POST', '/api/v1/mfa/webauthn/register/begin', {})
      expect(begun.status).toBe(200)
      const options = begun.body.data.publicKey
      expect(options.rp.id).toBeTruthy()
      expect(options.challenge.length).toBeGreaterThanOrEqual(16)
      expect(options.pubKeyCredParams.length).toBeGreaterThan(0)

      for (const body of [{}, { id: 'x', rawId: 'x', type: 'public-key', response: { clientDataJSON: 'e30', attestationObject: 'e30' } }]) {
        const res = await session.call('POST', '/api/v1/mfa/webauthn/register/finish?name=Forged', body)
        expect(res.status, JSON.stringify(res.body)).toBeGreaterThanOrEqual(400)
        expect(res.status).toBeLessThan(500)
      }
      expect((await statusOf(session)).webauthn_keys ?? []).toEqual([])
    } finally {
      await session.dispose()
    }
  })

  test('I-MFA-54 double click on Register passkey: one registration begin', async ({ page, readyUser }) => {
    knownBug('UIX-306', 'Identity MFA buttons send a second request on a fast double click (no submit-once guard)')
    const user = await readyUser({ label: 'qa-pk3' })
    await page.addInitScript(cancelCeremony)
    await signIn(page, user)
    await page.goto('/account/mfa/passkeys')
    await expectExactlyOneWrite(
      page,
      BEGIN,
      () => page.getByRole('button', { name: 'Register passkey' }).dblclick(),
      () => expect(toast(page, 'Passkey registration was cancelled')).toBeVisible(),
    )
  })

  test('I-MFA-55 a cancelled ceremony and a server error are both said, and the page stays usable', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-pk4' })
    await page.addInitScript(cancelCeremony)
    await signIn(page, user)
    await page.goto('/account/mfa/passkeys')
    const name = page.getByRole('textbox', { name: 'Passkey name (optional)' })
    await name.fill('Laptop')
    await page.getByRole('button', { name: 'Register passkey' }).click()
    await expect(toast(page, 'Passkey registration was cancelled')).toBeVisible()
    await expect(name).toHaveValue('Laptop')
    await expect(page.getByRole('button', { name: 'Register passkey' })).toBeEnabled()

    await page.route('**/api/v1/mfa/webauthn/register/begin', (route) =>
      route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'internal_error', message: 'Internal server error' }) }),
    )
    await page.getByRole('button', { name: 'Register passkey' }).click()
    await expect(page.locator('.Toastify__toast.Toastify__toast--error').filter({ hasText: /\w/ }).last()).toBeVisible()
    await expect(toast(page, /registered/)).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Register passkey' })).toBeEnabled()
    await expect(page.getByText("You haven't registered any passkeys yet.")).toBeVisible()
    void enrolTotp
  })
})
