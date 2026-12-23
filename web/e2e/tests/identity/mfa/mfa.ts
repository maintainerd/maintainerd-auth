import { readFileSync, statSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, type APIRequestContext, type Page } from '@playwright/test'
import type { CreatedUser, Operator } from '../../../lib/qa/operator'
import { readSeed } from '../../../lib/seed'
import { api, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { Authenticator, totpAt, currentStep } from '../../../lib/totp'
import { submitPassword } from '../../../lib/test'

// Page and API helpers owned by the identity MFA lane (docs/qa/README.md: an
// area's helpers live in its folder).

export const HUB = '/account/mfa'
const SERVER_LOG = fileURLToPath(new URL('../../../.stack/server.log', import.meta.url))

// One authenticator per user for the whole test: a code is never used twice
// (the server refuses a replay), so every sign-in of a user draws from one
// Authenticator that remembers the last step it handed out.
const authenticators = new Map<string, Authenticator>()
export function authenticatorOf(user: CreatedUser): Authenticator {
  let a = authenticators.get(user.username)
  if (!a) {
    if (!user.totpSecret || user.totpLastStep === undefined) throw new Error(`${user.username} has no TOTP`)
    a = new Authenticator(user.totpSecret, user.totpLastStep)
    authenticators.set(user.username, a)
  }
  return a
}

/** Lets later sign-ins of `user` draw from the authenticator that enrolled the secret (one step is never used twice). */
export function adoptAuthenticator(user: CreatedUser, a: Authenticator): void {
  authenticators.set(user.username, a)
}

/** A TOTP code for `secret` that no other test step uses: steps are drawn from `a`. */
export const codeFor = (a: Authenticator) => a.code()

/** Signs `user` in at the hosted login (TOTP when enrolled); lands on /account/profile. */
export async function signIn(page: Page, user: CreatedUser): Promise<void> {
  await page.goto(`${IDENTITY}/login`)
  await submitPassword(page, user)
  if (user.totpSecret) {
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorOf(user).code())
    await page.getByRole('button', { name: 'Verify' }).click()
  }
  await expect(page).toHaveURL(`${IDENTITY}/account/profile`, { timeout: 20_000 })
}

export interface Session {
  token: string
  call<T = unknown>(method: string, url: string, body?: unknown): Promise<{ status: number; body: T; headers: Record<string, string> }>
  dispose(): Promise<void>
}

function sessionFor(ctx: APIRequestContext, token: string): Session {
  return {
    token,
    async call(method, url, body) {
      const res = await ctx.fetch(url, { method, headers: { Authorization: `Bearer ${token}` }, data: body })
      const text = await res.text()
      let parsed: unknown = text
      try {
        parsed = JSON.parse(text)
      } catch {
        // not JSON
      }
      return { status: res.status(), body: parsed as never, headers: res.headers() }
    },
    dispose: () => ctx.dispose(),
  }
}

const clientQuery = () => `client_id=${encodeURIComponent(readSeed().identityClientId)}`

interface LoginData {
  access_token?: string
  mfa_challenge_token?: string
  mfa_required?: boolean
  mfa_allowed_methods?: string[]
  trusted_device_token?: string
}

/** POST /login, returning the raw `data` (a token, or an MFA challenge). */
export async function loginRaw(ctx: APIRequestContext, user: CreatedUser, extra: Record<string, unknown> = {}) {
  const res = await ctx.post(`/api/v1/login?${clientQuery()}`, { data: { username: user.username, password: user.password, ...extra } })
  return { status: res.status(), data: ((await res.json()).data ?? {}) as LoginData }
}

/** POST /login/mfa/verify. */
export async function mfaVerifyRaw(ctx: APIRequestContext, challenge: string, method: string, code: string, extra: Record<string, unknown> = {}) {
  const res = await ctx.post(`/api/v1/login/mfa/verify?${clientQuery()}`, {
    data: { mfa_challenge_token: challenge, method, code, ...extra },
  })
  let body: { data?: LoginData } = {}
  try {
    body = await res.json()
  } catch {
    // not JSON
  }
  return { status: res.status(), data: (body.data ?? {}) as LoginData, body }
}

/** A body-delivery API session for `user` (what a crafted client could do), TOTP when enrolled. */
export async function apiSession(user: CreatedUser): Promise<Session> {
  const ctx = await api(IDENTITY_API)
  let { data } = await loginRaw(ctx, user)
  if (!data.access_token) data = (await mfaVerifyRaw(ctx, data.mfa_challenge_token!, 'totp', await authenticatorOf(user).code())).data
  expect(data.access_token, 'sign-in produced no token').toBeTruthy()
  return sessionFor(ctx, data.access_token!)
}

/** A password-only session for a user who has no second factor. */
export async function apiSessionNoMfa(user: CreatedUser): Promise<Session> {
  const ctx = await api(IDENTITY_API)
  const { data } = await loginRaw(ctx, user)
  expect(data.access_token, 'a user without MFA signs in with the password alone').toBeTruthy()
  return sessionFor(ctx, data.access_token!)
}

/** A session reached with a backup code, or null when the code is refused. */
export async function apiSessionBackup(user: CreatedUser, backupCode: string): Promise<Session | null> {
  const ctx = await api(IDENTITY_API)
  const { data } = await loginRaw(ctx, user)
  const done = await mfaVerifyRaw(ctx, data.mfa_challenge_token!, 'backup_code', backupCode)
  if (!done.data.access_token) {
    await ctx.dispose()
    return null
  }
  return sessionFor(ctx, done.data.access_token)
}

export interface MfaStatus {
  is_totp_enabled: boolean
  is_webauthn_enabled: boolean
  is_sms_available: boolean
  is_email_otp_available: boolean
  backup_codes_count: number
  webauthn_keys?: { credential_id: string; name: string; transport: string }[]
  allowed_methods: string[]
  totp_digits: number
}

/** The user's MFA status as the server states it. */
export async function statusOf(session: Session): Promise<MfaStatus> {
  const res = await session.call<{ data: MfaStatus }>('GET', '/api/v1/mfa/status')
  expect(res.status).toBe(200)
  return res.body.data
}

/** Enrols TOTP through the API (the first factor needs no step-up) and returns the secret, authenticator and codes. */
export async function enrolTotp(session: Session): Promise<{ secret: string; auth: Authenticator; codes: string[] }> {
  const begun = await session.call<{ data: { secret: string } }>('POST', '/api/v1/mfa/totp/enroll', {})
  expect(begun.status).toBe(200)
  const secret = begun.body.data.secret
  const auth = new Authenticator(secret, currentStep() - 2)
  const done = await session.call<{ data: { codes: string[] } }>('POST', '/api/v1/mfa/totp/verify', { code: await auth.code() })
  expect(done.status).toBe(200)
  return { secret, auth, codes: done.body.data.codes }
}

/** A code of `digits` that is certainly wrong for `secret` right now (the previous, current and next steps differ from it). */
export function wrongCode(secret: string, digits = 6): string {
  const step = currentStep()
  const used = new Set([step - 1, step, step + 1].map((s) => totpAt(secret, s, digits)))
  for (let n = 0; ; n++) {
    const candidate = String(100000 + n).padEnd(digits, '0').slice(0, digits)
    if (!used.has(candidate)) return candidate
  }
}

// --- the stack's test transports -------------------------------------------

/** The current end of the server log: codes logged after it belong to the caller. */
export function logMark(): number {
  return statSync(SERVER_LOG).size
}

/**
 * The first OTP the server could not deliver (no SMS provider is configured, so
 * the development build logs it, MAINTAINERD_DEV_LOG_OTP) after `mark`, from the
 * log line whose message contains `message`.
 */
export async function loggedOtp(message: string, mark: number): Promise<string> {
  let code = ''
  await expect
    .poll(
      () => {
        for (const line of readFileSync(SERVER_LOG).subarray(mark).toString('utf8').split('\n')) {
          if (!line.startsWith('{')) continue
          const entry = JSON.parse(line) as { msg?: string; otp?: string }
          if (entry.msg?.includes(message) && /^\d{4,10}$/.test(entry.otp ?? '')) {
            code = entry.otp!
            return true
          }
        }
        return false
      },
      { message: `no "${message}" code in .stack/server.log`, timeout: 15_000 },
    )
    .toBe(true)
  return code
}

/** Enables SMS and email OTP in the tenant's MFA policy; returns the function that restores it. */
export async function allowSmsAndEmail(operator: Operator): Promise<() => Promise<void>> {
  const before = await operator.api<{ allowed_methods: string[]; allow_sms: boolean; allow_email_otp: boolean }>('GET', '/api/v1/security-settings/mfa')
  const methods = [...new Set([...before.allowed_methods, 'sms', 'email_otp'])]
  await operator.api('PUT', '/api/v1/security-settings/mfa', { allowed_methods: methods, allow_sms: true, allow_email_otp: true })
  return async () => {
    await operator.api('PUT', '/api/v1/security-settings/mfa', {
      allowed_methods: before.allowed_methods,
      allow_sms: before.allow_sms,
      allow_email_otp: before.allow_email_otp,
    })
  }
}

/** Adds a Chromium virtual authenticator (CTAP2, internal, resident key, user verified) to the page's context. */
export async function virtualAuthenticator(page: Page): Promise<void> {
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('WebAuthn.enable')
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  })
}
