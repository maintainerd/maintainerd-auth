import { randomBytes, randomInt } from 'node:crypto'
import { request, type APIRequestContext } from '@playwright/test'
import type { SeedUser } from '../seed'
import { call, clientIp, CONSOLE_API, IDENTITY_API, login, NEXT_PASSWORD, PASSWORD } from '../stack'
import { Authenticator, currentStep } from '../totp'

// Seeding through the real management API (README "Seeding"). An Operator is a
// super-admin from global-setup's pool, signed in with TOTP because management
// writes need acr=2 inside the tenant's step-up window. It creates whatever a
// test needs (users, roles, a second tenant) with names no other test uses.

/** A name no other test, worker or run uses: `<prefix>-<8 hex>`. */
export function uniqueName(prefix: string): string {
  return `${prefix}-${randomBytes(4).toString('hex')}`
}

/** An API client acting from a random client IP, so seeding never spends a spec's login budget. */
export function apiFromRandomIp(baseURL: string): Promise<APIRequestContext> {
  return request.newContext({
    baseURL,
    ignoreHTTPSErrors: true,
    extraHTTPHeaders: { 'X-Forwarded-For': clientIp(randomInt(1, 0xffffff)) },
  })
}

/**
 * A phone number no other test uses: +1 <area> 555-01xx, the range NANP keeps
 * for fiction in every area code. Phones are unique per tenant.
 */
export function uniquePhone(): { e164: string; national: string } {
  const national = `${randomInt(201, 990)}55501${String(randomInt(0, 100)).padStart(2, '0')}`
  return { e164: `+1${national}`, national }
}

export type UserStatus = 'active' | 'inactive' | 'pending' | 'suspended'

export interface ApiUser {
  user_id: string
  username: string
  email: string
  phone?: string
  status: UserStatus
  metadata?: Record<string, unknown>
  deleted_at?: string | null
  is_email_verified: boolean
  is_phone_verified: boolean
}

export interface CreatedUser extends SeedUser {
  id: string
  email: string
}

export interface UserOptions {
  /** Username prefix; a random suffix keeps it unique. */
  label?: string
  status?: UserStatus
  phone?: string
  metadata?: Record<string, unknown>
  /** Role ids to assign after creation. */
  roleIds?: string[]
}

export interface ReadyUserOptions extends UserOptions {
  /** Enrol TOTP, so a console sign-in reaches acr=2. */
  totp?: boolean
}

export interface Tenant {
  id: string
  name: string
  displayName: string
}

interface Page<T> {
  rows: T[]
  total?: number
}

// The step-up window is 5 minutes by default; renew well inside it.
const TOKEN_MAX_AGE_MS = 3 * 60_000

export class Operator {
  private token = ''
  private renewing?: Promise<string>
  private issuedAt = 0
  private readonly authenticator: Authenticator
  private consoleClientId = ''
  private superAdminRoleId = ''

  private constructor(
    private readonly self: SeedUser,
    private readonly consoleApi: APIRequestContext,
    private identityApi: APIRequestContext,
  ) {
    // A worker that replaced a crashed one may find the last steps spent: start
    // at the newest accepted step and walk forward on a refusal (signIn).
    this.authenticator = new Authenticator(self.totpSecret!, Math.max(self.totpLastStep ?? 0, currentStep()))
  }

  static async create(user: SeedUser): Promise<Operator> {
    if (!user.totpSecret) throw new Error(`${user.username} has no TOTP`)
    const op = new Operator(user, await apiFromRandomIp(CONSOLE_API), await apiFromRandomIp(IDENTITY_API))
    const tenant = await call<{ client: { client_id: string } }>(op.consoleApi, 'GET', '/api/v1/tenant?domain=console.e2e.localhost')
    op.consoleClientId = tenant.client.client_id
    return op
  }

  async dispose(): Promise<void> {
    await Promise.all([this.consoleApi.dispose(), this.identityApi.dispose()])
  }

  /** A fresh acr=2 access token, renewed before the step-up window closes. */
  async accessToken(): Promise<string> {
    if (this.token && Date.now() - this.issuedAt < TOKEN_MAX_AGE_MS) return this.token
    // One renewal at a time: parallel seeding calls would otherwise each sign in,
    // and the burst trips the per-IP limit on the credential routes.
    this.renewing ??= this.renew().finally(() => {
      this.renewing = undefined
    })
    return this.renewing
  }

  private async renew(): Promise<string> {
    let lastError: unknown
    for (let attempt = 0; attempt < 3; attempt++) {
      try {
        const challenge = await login(this.identityApi, this.consoleClientId, this.self.username, this.self.password)
        const done = await call<{ access_token: string }>(
          this.identityApi,
          'POST',
          `/api/v1/login/mfa/verify?client_id=${encodeURIComponent(this.consoleClientId)}`,
          { body: { mfa_challenge_token: challenge.mfa_challenge_token, method: 'totp', code: await this.authenticator.code() } },
        )
        this.token = done.access_token
        this.issuedAt = Date.now()
        return this.token
      } catch (err) {
        lastError = err // a step spent by a previous worker in this slot: the next one is free
        // The credential routes allow 10 requests a minute per client IP: sign in again from a fresh one.
        if (String(err).includes('-> 429')) {
          await this.identityApi.dispose()
          this.identityApi = await apiFromRandomIp(IDENTITY_API)
        }
      }
    }
    throw lastError
  }

  /** A management API call as this operator; returns the envelope's `data`. */
  async api<T>(method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE', url: string, body?: unknown): Promise<T> {
    return call<T>(this.consoleApi, method, url, { token: await this.accessToken(), body })
  }

  /** The raw response, for status-code assertions (403, 404, …). */
  async raw(method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE', url: string, body?: unknown) {
    return this.consoleApi.fetch(url, { method, data: body, headers: { Authorization: `Bearer ${await this.accessToken()}` } })
  }

  // --- roles ---------------------------------------------------------------

  async superAdminRole(): Promise<string> {
    if (!this.superAdminRoleId) this.superAdminRoleId = await this.roleIdByName('super-admin')
    return this.superAdminRoleId
  }

  async roleIdByName(name: string): Promise<string> {
    const roles = await this.api<Page<{ role_id: string; name: string }>>('GET', `/api/v1/roles?page=1&limit=10&name=${encodeURIComponent(name)}`)
    const role = roles.rows.find((r) => r.name === name)
    if (!role) throw new Error(`no role named ${name}`)
    return role.role_id
  }

  /** A custom role holding exactly `permissions` (by name), e.g. ['user:read']. */
  async role(permissions: string[], label = 'qa-role'): Promise<{ id: string; name: string }> {
    // Role names are 3–20 characters: keep the random suffix, shorten the label.
    const name = uniqueName(label.slice(0, 11))
    const role = await this.api<{ role_id: string }>('POST', '/api/v1/roles', { name, description: 'QA seeded role', status: 'active' })
    const ids: string[] = []
    for (const permission of permissions) {
      const found = await this.api<Page<{ permission_id: string; name: string }>>(
        'GET',
        `/api/v1/permissions?page=1&limit=10&name=${encodeURIComponent(permission)}`,
      )
      const match = found.rows.find((p) => p.name === permission)
      if (!match) throw new Error(`no permission named ${permission}`)
      ids.push(match.permission_id)
    }
    if (ids.length) await this.api('POST', `/api/v1/roles/${role.role_id}/permissions`, { permissions: ids })
    return { id: role.role_id, name }
  }

  // --- users ---------------------------------------------------------------

  /** A user as an admin creates one: verified email, the initial password still to change. */
  async user(opts: UserOptions = {}): Promise<CreatedUser> {
    const username = uniqueName(opts.label ?? 'qa-user')
    const email = `${username}@e2e.test`
    const created = await this.api<{ user_id: string }>('POST', '/api/v1/users', {
      username,
      email,
      password: PASSWORD,
      status: opts.status ?? 'active',
      ...(opts.phone && { phone: opts.phone }),
      ...(opts.metadata && { metadata: opts.metadata }),
    })
    // Phone first: verifying the email drops an unverified phone (AUN-016).
    if (opts.phone) await this.api('PATCH', `/api/v1/users/${created.user_id}/verify-phone`, {})
    await this.api('PATCH', `/api/v1/users/${created.user_id}/verify-email`, {})
    if (opts.roleIds?.length) await this.api('POST', `/api/v1/users/${created.user_id}/roles`, { role_ids: opts.roleIds })
    return { id: created.user_id, username, email, password: PASSWORD, phone: opts.phone }
  }

  /** A user who has signed in before: password changed, profile filled, TOTP if asked. */
  async readyUser(opts: ReadyUserOptions = {}): Promise<CreatedUser> {
    const user = await this.user(opts)
    const identityClientId = await this.identityClientId()
    const userApi = await apiFromRandomIp(IDENTITY_API)
    try {
      const ticket = (await login(userApi, identityClientId, user.username, PASSWORD)).password_change_params!
      const { access_token: token } = await call<{ access_token: string }>(
        userApi,
        'POST',
        `/api/v1/login/password-change?${new URLSearchParams(ticket)}`,
        { body: { new_password: NEXT_PASSWORD } },
      )
      const first = opts.label ?? 'QA'
      await call(userApi, 'POST', '/api/v1/profile', {
        token,
        body: { first_name: first, last_name: 'Tester', display_name: `${first} Tester`, gender: 'female' },
      })
      const ready: CreatedUser = { ...user, password: NEXT_PASSWORD }
      if (!opts.totp) return ready
      const { secret } = await call<{ secret: string }>(userApi, 'POST', '/api/v1/mfa/totp/enroll', { token, body: {} })
      const auth = new Authenticator(secret, currentStep() - 2)
      const { codes } = await call<{ codes: string[] }>(userApi, 'POST', '/api/v1/mfa/totp/verify', { token, body: { code: await auth.code() } })
      return { ...ready, totpSecret: secret, totpLastStep: auth.lastStep, backupCodes: codes }
    } finally {
      await userApi.dispose()
    }
  }

  private ownProvider = ''
  /**
   * The provider with the tenant's own accounts. Not the first of the list: that
   * is the newest one, which another test may have made.
   */
  async ownProviderId(): Promise<string> {
    if (!this.ownProvider) {
      const providers = await this.api<Page<{ identity_provider_id: string; is_system: boolean }>>('GET', '/api/v1/identity_providers?page=1&limit=50&name=maintainerd')
      this.ownProvider = providers.rows.find((p) => p.is_system)!.identity_provider_id
    }
    return this.ownProvider
  }

  private identityClient = ''
  private async identityClientId(): Promise<string> {
    if (!this.identityClient) {
      const clients = await this.api<Page<{ identifier: string; name: string }>>('GET', '/api/v1/clients?page=1&limit=50&name=auth-identity')
      this.identityClient = clients.rows.find((c) => c.name === 'auth-identity')!.identifier
    }
    return this.identityClient
  }

  async getUser(id: string): Promise<ApiUser> {
    return this.api<ApiUser>('GET', `/api/v1/users/${id}`)
  }

  /** Users whose username, email, name or phone contain `search` (deleted ones with `deleted`). */
  async findUsers(search: string, opts: { deleted?: boolean } = {}): Promise<ApiUser[]> {
    const q = new URLSearchParams({ page: '1', limit: '100', search, ...(opts.deleted && { deleted: 'true' }) })
    return (await this.api<Page<ApiUser>>('GET', `/api/v1/users?${q}`)).rows
  }

  async userRoles(id: string): Promise<{ role_id: string; name: string }[]> {
    return (await this.api<Page<{ role_id: string; name: string }>>('GET', `/api/v1/users/${id}/roles?page=1&limit=100`)).rows
  }

  // --- tenants -------------------------------------------------------------

  /** A second, active tenant (seeded with its own roles and clients). */
  async tenant(label = 'qa-tenant'): Promise<Tenant> {
    const name = uniqueName(label)
    const displayName = `QA ${name}`
    const t = await this.api<{ tenant_id: string }>('POST', '/api/v1/tenants', {
      name,
      display_name: displayName,
      description: 'QA second tenant',
      status: 'active',
    })
    return { id: t.tenant_id, name, displayName }
  }

  /** A user inside another tenant, created through the root tenant's admin routes. */
  async userInTenant(tenant: Tenant, label = 'qa-other'): Promise<{ id: string; username: string; email: string }> {
    const username = uniqueName(label)
    const email = `${username}@e2e.test`
    const u = await this.api<{ user_id: string }>('POST', `/api/v1/admin/tenants/${tenant.id}/users`, {
      username,
      email,
      password: PASSWORD,
      status: 'active',
    })
    return { id: u.user_id, username, email }
  }
}
