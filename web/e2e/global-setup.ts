import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname } from 'node:path'
import type { APIRequestContext } from '@playwright/test'
import { Authenticator, currentStep } from './lib/totp'
import { api, call, CONSOLE_API, IDENTITY_API, login, NEXT_PASSWORD, PASSWORD, SETUP_TOKEN } from './lib/stack'
import { OTHER_RP, RP, SEED_FILE, type Seed, type SeedUser } from './lib/seed'

// Seeds the freshly booted stack once, through its public APIs only, the way
// tests/integration/harness seeds the Go e2e tier: first-run setup (system
// tenant + admin) with SETUP_BOOTSTRAP_TOKEN in X-Setup-Token, then an acr=2
// admin token for the management writes. Every spec gets its own users, so the
// specs stay independent and can run in any order.

const ADMIN = { username: 'admin', password: 'E2e-Admin-Pass-9!x' }
// A number in the range reserved for fiction (NANP 555-0100..0199).
const SMS_PHONE = '+12025550142'
// More than any machine runs workers in parallel (playwright.config.ts).
const QA_OPERATORS = 16

interface Client {
  client: { client_id: string; identifier: string }
}

export default async function globalSetup(): Promise<void> {
  const consoleApi = await api(CONSOLE_API)
  const identityApi = await api(IDENTITY_API)

  const setupHeaders = { 'X-Setup-Token': SETUP_TOKEN }
  const status = await call<{ is_setup_complete: boolean }>(consoleApi, 'GET', '/api/v1/setup/status')
  if (status.is_setup_complete) {
    throw new Error('the stack is already set up: the suite needs an empty database (see web/e2e/README.md)')
  }
  await call(consoleApi, 'POST', '/api/v1/setup/create_tenant', {
    headers: setupHeaders,
    body: { name: 'e2e', display_name: 'E2E' },
  })
  await call(consoleApi, 'POST', '/api/v1/setup/create_admin', {
    headers: setupHeaders,
    body: { ...ADMIN, email: 'admin@e2e.test' },
  })

  const bootstrap = await call<{ client: { client_id: string } }>(
    consoleApi,
    'GET',
    '/api/v1/tenant?domain=console.e2e.localhost',
  )
  const consoleClientId = bootstrap.client.client_id

  // The admin enrols TOTP and signs in with it: management writes need acr=2.
  const first = await login(identityApi, consoleClientId, ADMIN.username, ADMIN.password)
  await call(identityApi, 'POST', '/api/v1/profile', {
    token: first.access_token,
    body: { first_name: 'Ada', last_name: 'Admin', display_name: 'Ada Admin', gender: 'female' },
  })
  const adminTotp = await enrolTotp(identityApi, first.access_token!)
  const op = await mfaLogin(identityApi, consoleClientId, ADMIN.username, ADMIN.password, adminTotp.auth)

  const providers = await call<{ rows: { identity_provider_id: string }[] }>(
    consoleApi,
    'GET',
    '/api/v1/identity_providers?page=1&limit=10',
    { token: op },
  )
  const providerId = providers.rows[0].identity_provider_id

  const clients = await call<{ rows: { client_id: string; identifier: string; name: string }[] }>(
    consoleApi,
    'GET',
    '/api/v1/clients?page=1&limit=50',
    { token: op },
  )
  const identityClientId = clients.rows.find((c) => c.name === 'auth-identity')!.identifier

  const registerClient = async (name: string, requireConsent: boolean, origin = RP) => {
    const created = await call<Client>(consoleApi, 'POST', '/api/v1/clients', {
      token: op,
      body: {
        name,
        display_name: `Playwright ${name}`,
        client_type: 'spa',
        domain: new URL(origin).hostname,
        status: 'active',
        identity_provider_id: providerId,
        config: {
          grant_types: ['authorization_code', 'refresh_token'],
          token_endpoint_auth_method: 'none',
          allowed_scopes: ['openid', 'profile', 'email'],
          require_consent: requireConsent,
        },
      },
    })
    for (const [type, uri] of [
      ['redirect_uri', `${origin}/cb`],
      ['logout_uri', `${origin}/logged-out`],
    ]) {
      await call(consoleApi, 'POST', `/api/v1/clients/${created.client.client_id}/uris`, { token: op, body: { uri, type } })
    }
    return created.client.identifier
  }

  const roles = await call<{ rows: { role_id: string; name: string }[] }>(consoleApi, 'GET', '/api/v1/roles?page=1&limit=50', {
    token: op,
  })
  const superAdmin = roles.rows.find((r) => r.name === 'super-admin')!.role_id

  let n = 0
  // A user as an admin creates one: the first sign-in must change the password.
  const createUser = async (label: string, phone?: string) => {
    const username = `${label}-${++n}`
    const user = await call<{ user_id: string }>(consoleApi, 'POST', '/api/v1/users', {
      token: op,
      body: { username, email: `${username}@e2e.test`, password: PASSWORD, status: 'active', ...(phone && { phone }) },
    })
    // Before the email: verifying an email drops an unverified phone (AUN-016).
    if (phone) await call(consoleApi, 'PATCH', `/api/v1/users/${user.user_id}/verify-phone`, { token: op, body: {} })
    await call(consoleApi, 'PATCH', `/api/v1/users/${user.user_id}/verify-email`, { token: op, body: {} })
    return { id: user.user_id, username }
  }
  // Plus the forced change and a profile, i.e. a user who has signed in before.
  const readyUser = async (label: string, opts: { admin?: boolean; totp?: boolean; phone?: string } = {}): Promise<SeedUser> => {
    const { id, username } = await createUser(label, opts.phone)
    if (opts.admin) await call(consoleApi, 'POST', `/api/v1/users/${id}/roles`, { token: op, body: { role_ids: [superAdmin] } })
    const userApi = await api(IDENTITY_API) // its own client IP
    const ticket = (await login(userApi, identityClientId, username, PASSWORD)).password_change_params!
    const token = (
      await call<{ access_token: string }>(userApi, 'POST', `/api/v1/login/password-change?${new URLSearchParams(ticket)}`, {
        body: { new_password: NEXT_PASSWORD },
      })
    ).access_token
    await call(userApi, 'POST', '/api/v1/profile', {
      token,
      body: { first_name: label, last_name: 'E2E', display_name: `${label} E2E`, gender: 'female' },
    })
    const totp = opts.totp ? await enrolTotp(userApi, token) : undefined
    await userApi.dispose()
    if (!totp) return { username, password: NEXT_PASSWORD, phone: opts.phone }
    return { username, password: NEXT_PASSWORD, phone: opts.phone, totpSecret: totp.secret, totpLastStep: totp.auth.lastStep, backupCodes: totp.backupCodes }
  }

  // A tenant an operator suspended: both apps must refuse to serve it.
  const tenant = await call<{ tenant_id: string }>(consoleApi, 'POST', '/api/v1/tenants', {
    token: op,
    body: { name: 'suspended-co', display_name: 'Suspended Co', description: 'Playwright', status: 'active' },
  })
  await call(consoleApi, 'PUT', `/api/v1/tenants/${tenant.tenant_id}/status`, { token: op, body: { status: 'suspended' } })

  const seed: Seed = {
    identityClientId,
    rpClientId: await registerClient('e2e-rp', false),
    consentClientId: await registerClient('e2e-rp-consent', true),
    otherRpClientId: await registerClient('e2e-other-rp', false, OTHER_RP),
    otherConsentClientId: await registerClient('e2e-other-consent', true, OTHER_RP),
    suspendedTenant: 'suspended-co',
    // lib/qa/operator.ts: each parallel worker seeds through its own admin, so
    // no two workers ever spend the same TOTP step.
    qaOperators: await Promise.all(Array.from({ length: QA_OPERATORS }, (_, i) => readyUser(`qa-operator-${i}`, { admin: true, totp: true }))),
    users: {
      otherSite: await readyUser('other-site'),
      otherSiteTotp: await readyUser('other-site-totp', { totp: true }),
      otherSiteForced: { username: (await createUser('other-site-forced')).username, password: PASSWORD },
      otherSiteConsent: await readyUser('other-site-consent'),
      consoleSession: await readyUser('console-session', { admin: true }),
      consoleStepUp: await readyUser('console-stepup', { admin: true, totp: true }),
      password: await readyUser('password'),
      totp: await readyUser('totp', { totp: true }),
      forced: { username: (await createUser('forced')).username, password: PASSWORD },
      promptLogin: await readyUser('prompt-login'),
      maxAge: await readyUser('max-age'),
      acr: await readyUser('acr', { totp: true }),
      consent: await readyUser('consent'),
      logout: await readyUser('logout'),
      logoutRedirect: await readyUser('logout-redirect'),
      recovery: await readyUser('recovery', { totp: true }),
      reauthReturn: await readyUser('reauth-return'),
      stateTamper: await readyUser('state-tamper', { admin: true }),
      sms: await readyUser('sms', { phone: SMS_PHONE }),
    },
  }
  mkdirSync(dirname(SEED_FILE), { recursive: true })
  writeFileSync(SEED_FILE, JSON.stringify(seed, null, 2))
  await Promise.all([consoleApi.dispose(), identityApi.dispose()])
}

async function enrolTotp(ctx: APIRequestContext, token: string) {
  const { secret } = await call<{ secret: string }>(ctx, 'POST', '/api/v1/mfa/totp/enroll', { token, body: {} })
  const auth = new Authenticator(secret, currentStep() - 2)
  const { codes } = await call<{ codes: string[] }>(ctx, 'POST', '/api/v1/mfa/totp/verify', {
    token,
    body: { code: await auth.code() },
  })
  return { auth, secret, backupCodes: codes }
}

async function mfaLogin(ctx: APIRequestContext, clientId: string, username: string, password: string, auth: Authenticator) {
  const challenge = await login(ctx, clientId, username, password)
  const done = await call<{ access_token: string }>(ctx, 'POST', `/api/v1/login/mfa/verify?client_id=${encodeURIComponent(clientId)}`, {
    body: { mfa_challenge_token: challenge.mfa_challenge_token, method: 'totp', code: await auth.code() },
  })
  return done.access_token
}
