import { randomInt } from 'node:crypto'
import { request, type APIRequestContext, type Page } from '@playwright/test'
import { expectAccessible, type A11yOptions } from './a11y'
import { RP } from '../seed'
import { call, clientIp, IDENTITY, IDENTITY_API, NEXT_PASSWORD } from '../stack'
import { codeIn, hasCode, mailbox, useMailSink } from './mail'
import { uniqueName, type CreatedUser, type Operator, type Tenant } from './operator'

// Helpers for the identity-app areas (sign-in, registration, password reset,
// logout): a second tenant that is live on its own host, a client of our own
// with the options a case needs, and API sessions that act from a fresh IP.

export interface LiveTenant extends Tenant {
  /** The tenant's hosted-login origin, `https://<name>.identity.e2e.localhost:4001`. */
  origin: string
  /** Its surface client, the `client_id` the hosted login sends. */
  clientId: string
  /** An API client that reaches the tenant (its Host header), from its own client IP. */
  api: APIRequestContext
  /** Another one, from a new client IP: each credential route allows 10 requests a minute per IP. */
  newApi: () => Promise<APIRequestContext>
}

/** A tenant created active (a new one starts pending and refuses every sign-in), with self sign-up open as its default. */
export async function liveTenant(operator: Operator, label = 'qa-tenant'): Promise<LiveTenant> {
  // Every case that signs up in the tenant waits for its mail: do not rely on another spec having pointed delivery at the sink.
  await useMailSink(operator)
  const tenant = await operator.tenant(label)
  await operator.api('PUT', `/api/v1/tenants/${tenant.id}/status`, { status: 'active' })
  const origin = `https://${tenant.name}.identity.e2e.localhost:4001`
  const host = new URL(origin).host
  const newApi = () =>
    request.newContext({
      baseURL: IDENTITY_API,
      ignoreHTTPSErrors: true,
      extraHTTPHeaders: { Host: host, 'X-Forwarded-For': clientIp(randomInt(1, 0xffffff)) },
    })
  const ctx = await newApi()
  const boot = await call<{ client: { client_id: string } }>(ctx, 'GET', `/api/v1/tenant?domain=${host.split(':')[0]}`)
  return { ...tenant, origin, clientId: boot.client.client_id, api: ctx, newApi }
}

/**
 * A user of `tenant` who has signed in before, made the way a person does: the
 * public sign-up API, the emailed code, a first sign-in and a profile. (An
 * admin of another tenant cannot verify a foreign user's email, and the
 * browser form sends the email as the username, which the server refuses: see
 * the registration cases.)
 */
export async function tenantUser(operator: Operator, tenant: LiveTenant, label = 'qa-tuser'): Promise<CreatedUser> {
  await useMailSink(operator)
  const username = uniqueName(label)
  const email = `${username}@e2e.test`
  const box = mailbox(email)
  await call(tenant.api, 'POST', `/api/v1/register?client_id=${tenant.clientId}`, { body: { username, email, password: NEXT_PASSWORD } })
  await call(tenant.api, 'POST', `/api/v1/email-verification/verify?client_id=${tenant.clientId}`, {
    body: { email, otp: codeIn(await box.next(hasCode)) },
  })
  const { access_token: token } = await call<{ access_token: string }>(tenant.api, 'POST', `/api/v1/login?client_id=${tenant.clientId}`, {
    body: { username, password: NEXT_PASSWORD },
  })
  await call(tenant.api, 'POST', '/api/v1/profile', {
    token,
    body: { first_name: label, last_name: 'Tester', display_name: `${label} Tester`, gender: 'female' },
  })
  const id = (await operator.api<{ rows: { user_id: string }[] }>('GET', `/api/v1/admin/tenants/${tenant.id}/users?page=1&limit=10&search=${username}`)).rows[0]?.user_id
  return { id, username, email, password: NEXT_PASSWORD }
}

/** A client of the system tenant for the stand-in relying party, with the options a case needs. */
export async function rpClient(operator: Operator, opts: { magicLink?: boolean; label?: string } = {}): Promise<string> {
  const providers = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=10')
  const name = uniqueName(opts.label ?? 'qa-rp')
  const body = {
    name,
    display_name: `QA ${name}`,
    client_type: 'spa',
    domain: new URL(RP).hostname,
    status: 'active',
    config: {
      grant_types: ['authorization_code', 'refresh_token'],
      token_endpoint_auth_method: 'none',
      allowed_scopes: ['openid', 'profile', 'email'],
      require_consent: false,
    },
  }
  const created = await operator.api<{ client: { client_id: string; identifier: string } }>('POST', '/api/v1/clients', {
    ...body,
    identity_provider_id: providers.rows[0].identity_provider_id,
  })
  // The create call has no magic-link option (it is always off); an update sets it.
  if (opts.magicLink) await operator.api('PUT', `/api/v1/clients/${created.client.client_id}`, { ...body, allow_magic_link: true })
  for (const [type, uri] of [
    ['redirect_uri', `${RP}/cb`],
    ['logout_uri', `${RP}/logged-out`],
  ]) {
    await operator.api('POST', `/api/v1/clients/${created.client.client_id}/uris`, { uri, type })
  }
  return created.client.identifier
}

/** The hosted login URL of a client, with the authorize request it would continue (what a relying party's redirect sends). */
export function loginUrlFor(clientId: string, extra: Record<string, string> = {}): string {
  const authorize = new URLSearchParams({ response_type: 'code', client_id: clientId, redirect_uri: `${RP}/cb`, scope: 'openid', state: 's' })
  return `${IDENTITY}/login?${new URLSearchParams({ client_id: clientId, return_to: `/oauth/authorize?${authorize}`, ...extra })}`
}

/**
 * axe on an identity page. The page footer ("© 2026 Maintainerd", class
 * `text-muted-foreground/70`) fails colour contrast on every page of the app, so
 * it is left out here with its ticket (docs/qa/README.md "Known bugs": a global
 * contrast issue is excluded, not marked on every case) and everything else is
 * scanned.
 */
export async function expectIdentityAccessible(page: Page, label: string, opts: A11yOptions = {}): Promise<void> {
  await expectAccessible(page, label, { ...opts, exclude: [...(opts.exclude ?? []), '.text-muted-foreground\\/70'] })
}
