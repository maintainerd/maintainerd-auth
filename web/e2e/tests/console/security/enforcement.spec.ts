import { expect, knownBug, test } from '../../../lib/qa/fixtures'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { CONSOLE, IDENTITY_API, login } from '../../../lib/stack'
import { submitPassword } from '../../../lib/test'
import { settingById, withSetting } from './security'

// Console › Security › a saved policy changes what the identity app does on the
// next sign-in (docs/qa/README.md, console/security C-SEC-13 → C-SEC-170…).
// The setting is shared by the whole stack, so each case changes one field
// that only its own throwaway user meets, and puts it back at once. Not run
// here: MFA mode, sessions, registration and threat settings, whose effect is
// tenant-wide and would sign out or lock out the other specs running beside
// these (they are covered by the Go tests of internal/secpolicy).

test.describe.configure({ timeout: 120_000 })

async function identityClient(operator: { api: <T>(m: 'GET', u: string) => Promise<T> }): Promise<string> {
  const clients = await operator.api<{ rows: { identifier: string; name: string }[] }>('GET', '/api/v1/clients?page=1&limit=50&name=auth-identity')
  return clients.rows.find((c) => c.name === 'auth-identity')!.identifier
}

test('C-SEC-170 A a lower Max Failed Attempts locks the account on the hosted login after that many wrong passwords', async ({ page, operator, readyUser }) => {
  const user = await readyUser({ label: 'qa-lock' })
  await withSetting(operator, settingById('lockout'), async () => {
    await operator.api('PUT', settingById('lockout').api, { enabled: true, max_failed_attempts: 3 })
    await page.goto(`${CONSOLE}/`)
    await page.getByRole('button', { name: 'Sign in' }).click()
    for (let attempt = 1; attempt <= 3; attempt++) {
      await submitPassword(page, { ...user, password: `Wrong-Passw0rd!-${attempt}` })
      await expect(page.getByText(/incorrect|invalid|not match|locked/i).first()).toBeVisible()
    }
    await submitPassword(page, user)
    await expect(page.getByText(/Too many attempts/i)).toBeVisible()
  })
})

test('C-SEC-171 A Require Number makes the server refuse a password without a digit, and accept one with a digit', async ({ operator }) => {
  await withSetting(operator, settingById('password'), async () => {
    await operator.api('PUT', settingById('password').api, { require_number: true })
    const name = `qa-pw-${Date.now().toString(36)}`
    const noDigit = await operator.raw('POST', '/api/v1/users', { username: name, email: `${name}@e2e.test`, password: 'Only-Letters-And-Symbols-Here!', status: 'active' })
    expect(noDigit.status()).toBe(400)
    expect(await noDigit.text()).toMatch(/number|digit/i)
    const withDigit = await operator.raw('POST', '/api/v1/users', { username: `${name}b`, email: `${name}b@e2e.test`, password: 'Letters-And-Symbols-And-1-Digit!', status: 'active' })
    expect(withDigit.status()).toBe(201)
  })
})

test('C-SEC-172 A dropping the roles claim in the Token settings removes it from the next access token (tenant_id is always stamped)', async ({ operator, readyUser }) => {
  const user = await readyUser({ label: 'qa-claims' })
  const clientId = await identityClient(operator)
  const claimsOf = async () => {
    const ctx = await apiFromRandomIp(IDENTITY_API)
    try {
      const { access_token } = await login(ctx, clientId, user.username, user.password)
      return JSON.parse(Buffer.from(access_token!.split('.')[1], 'base64url').toString()) as Record<string, unknown>
    } finally {
      await ctx.dispose()
    }
  }
  await withSetting(operator, settingById('token'), async () => {
    const before = await claimsOf()
    await operator.api('PUT', settingById('token').api, { additional_access_token_claims: ['tenant_id'] })
    const after = await claimsOf()
    expect(before, 'the default token carries the optional roles claim').toHaveProperty('roles')
    expect(after).not.toHaveProperty('roles')
    expect(after).toHaveProperty('tenant_id')
  })
})

test('C-SEC-173 A every additional claim can be removed: saving an empty list stores an empty list', async ({ operator }) => {
  knownBug('PLT-047', 'the Token settings cannot be saved with no additional claims: an empty list is dropped by the update and the server answers "config cannot be empty"')
  await withSetting(operator, settingById('token'), async () => {
    await operator.api('PUT', settingById('token').api, { additional_id_token_claims: [], additional_access_token_claims: [] })
    const after = await operator.api<Record<string, unknown>>('GET', settingById('token').api)
    expect(after.additional_id_token_claims ?? []).toEqual([])
    expect(after.additional_access_token_claims ?? []).toEqual([])
  })
})
