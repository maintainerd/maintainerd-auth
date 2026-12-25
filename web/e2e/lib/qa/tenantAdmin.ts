import { type APIRequestContext } from '@playwright/test'
import { call, CONSOLE_API, IDENTITY_API, login, NEXT_PASSWORD } from '../stack'
import { linkIn, nextMail, useMailSink } from './inviteMail'
import { apiFromRandomIp, uniqueName, type Operator, type Tenant } from './operator'

// Case I of areas the root tenant's /admin/tenants/{id}/… mirror does not reach
// (identity providers, registration flows, invites, branding). The root admin
// cannot create a resource inside another tenant, but every tenant is seeded
// with its own system resources (a built-in identity provider, an owner
// registration flow, themes). To learn their ids, TenantAdmin is the tenant's
// owner: invited by email, accepted through the public invite endpoint, signed
// in at acr=1, which is all a read needs. The case then attacks those ids from
// the root tenant's console and expects 404.

interface Page<T> {
  rows: T[]
}

export class TenantAdmin {
  private constructor(
    readonly tenant: Tenant,
    /** Signs in with NEXT_PASSWORD, on the tenant's own hosts. */
    readonly username: string,
    private readonly consoleApi: APIRequestContext,
    private readonly token: string,
  ) {}

  static async create(operator: Operator, tenant: Tenant): Promise<TenantAdmin> {
    const clients = await operator.api<Page<{ identifier: string; name: string }>>('GET', `/api/v1/admin/tenants/${tenant.id}/clients?page=1&limit=50`)
    const consoleClient = clients.rows.find((c) => c.name === 'auth-console')!.identifier
    await useMailSink(operator)
    const username = uniqueName('qa-tadmin')
    const email = `${username}@e2e.test`
    await operator.api('POST', `/api/v1/tenants/${tenant.id}/members/invites`, { email, role: 'owner' })
    const link = new URL(linkIn(await nextMail(email), 'invite_token'))

    const identityApi = await apiFromRandomIp(IDENTITY_API)
    try {
      const query = new URLSearchParams()
      for (const k of ['invite_token', 'expires', 'sig', 'email', 'client_id']) query.set(k, link.searchParams.get(k) ?? '')
      await call(identityApi, 'POST', `/api/v1/register/invite?${query}`, { body: { username, password: NEXT_PASSWORD } })
      const session = await login(identityApi, consoleClient, username, NEXT_PASSWORD)
      return new TenantAdmin(tenant, username, await apiFromRandomIp(CONSOLE_API), session.access_token!)
    } finally {
      await identityApi.dispose()
    }
  }

  /** A read as the other tenant's owner; returns `data`. */
  get<T>(url: string): Promise<T> {
    return call<T>(this.consoleApi, 'GET', url, { token: this.token })
  }

  async dispose(): Promise<void> {
    await this.consoleApi.dispose()
  }
}

/** The ids of what a freshly created tenant is seeded with, read as its owner. */
export interface ForeignResources {
  identityProviderId: string
  registrationFlowId: string
  brandingId: string
  inviteId: string
  admin: TenantAdmin
}

export async function foreignResources(operator: Operator, tenant: Tenant): Promise<ForeignResources> {
  const admin = await TenantAdmin.create(operator, tenant)
  const [idps, flows, brandings, invites] = await Promise.all([
    admin.get<Page<{ identity_provider_id: string }>>('/api/v1/identity_providers?page=1&limit=10'),
    admin.get<Page<{ registration_flow_id: string }>>('/api/v1/registration_flows?page=1&limit=10'),
    admin.get<{ branding_id: string }[]>('/api/v1/branding'),
    admin.get<{ invite_id: string }[]>('/api/v1/invite'),
  ])
  return {
    identityProviderId: idps.rows[0].identity_provider_id,
    registrationFlowId: flows.rows[0].registration_flow_id,
    brandingId: brandings[0].branding_id,
    inviteId: invites[0].invite_id,
    admin,
  }
}
