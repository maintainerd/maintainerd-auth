import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'
import { api, IDENTITY_API } from '../../../lib/stack'

// Page helpers and seeding owned by the console Clients lane (docs/qa/README.md:
// an area's helpers live in its folder, so lanes never edit shared files).

/**
 * The top bar's ⌘K hint fails colour contrast on every console page
 * (UIX-215, case C-USR-75). Scans leave it out so they still catch anything
 * else on the page.
 */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export type ClientType = 'spa' | 'traditional' | 'mobile' | 'm2m'

export const TYPE_LABEL: Record<ClientType, string> = {
  spa: 'Single Page Application',
  traditional: 'Traditional Web Application',
  mobile: 'Native Mobile Application',
  m2m: 'Machine to Machine',
}

export interface SeededClient {
  id: string
  identifier: string
  name: string
  displayName: string
  clientType: ClientType
  /** The plaintext secret of a confidential client, as creation returned it. */
  secret?: string
}

export interface ClientApi {
  client_id: string
  identifier: string
  name: string
  display_name: string
  client_type: ClientType
  domain?: string
  status: 'active' | 'inactive'
  is_system: boolean
  is_default: boolean
  updated_at: string
  uris?: { uri_id: string; uri: string; type: string }[]
}

const CONFIG: Record<ClientType, Record<string, unknown>> = {
  spa: { grant_types: ['authorization_code', 'refresh_token'], response_types: ['code'], token_endpoint_auth_method: 'none' },
  mobile: { grant_types: ['authorization_code', 'refresh_token'], response_types: ['code'], token_endpoint_auth_method: 'none' },
  traditional: {
    grant_types: ['authorization_code', 'refresh_token'],
    response_types: ['code'],
    token_endpoint_auth_method: 'client_secret_basic',
    allowed_scopes: ['openid', 'profile'],
  },
  m2m: { grant_types: ['client_credentials'], token_endpoint_auth_method: 'client_secret_basic', allowed_scopes: ['user:read'] },
}

/** A client of its own, created through the management API (a name no other test uses). */
export async function seedClient(
  operator: Operator,
  opts: { type?: ClientType; label?: string; status?: 'active' | 'inactive'; redirect?: string[]; allowedScopes?: string[] } = {},
): Promise<SeededClient> {
  const type = opts.type ?? 'traditional'
  const name = `${(opts.label ?? 'qa-cli').slice(0, 20)}-${randomBytes(4).toString('hex').slice(0, 8)}`
  const displayName = `QA client ${name}`
  const created = await operator.api<{ client: { client_id: string; identifier: string }; credentials?: { client_secret: string } }>('POST', '/api/v1/clients', {
    name,
    display_name: displayName,
    client_type: type,
    domain: 'app.example.com',
    status: opts.status ?? 'active',
    config: opts.allowedScopes ? { ...CONFIG[type], allowed_scopes: opts.allowedScopes } : CONFIG[type],
  })
  const redirect = opts.redirect ?? (type === 'm2m' ? [] : type === 'mobile' ? ['com.example.app:/callback'] : ['https://app.example.com/callback'])
  if (redirect.length) await operator.api('PUT', `/api/v1/clients/${created.client.client_id}/uris`, { redirect_uri: redirect })
  return {
    id: created.client.client_id,
    identifier: created.client.identifier,
    name,
    displayName,
    clientType: type,
    secret: created.credentials?.client_secret,
  }
}

export async function getClient(operator: Operator, id: string): Promise<ClientApi> {
  return operator.api<ClientApi>('GET', `/api/v1/clients/${id}`)
}

export async function getClientUris(operator: Operator, id: string): Promise<{ uri: string; type: string }[]> {
  const res = await operator.api<{ uris: { uri: string; type: string }[] }>('GET', `/api/v1/clients/${id}/uris`)
  return res.uris ?? []
}

/** Exchanges the client's credentials at the token endpoint; returns the HTTP status. */
export async function clientCredentialsStatus(client: { identifier: string }, secret: string, scope = 'user:read'): Promise<number> {
  const ctx = await api(IDENTITY_API)
  try {
    const res = await ctx.post('/api/v1/oauth/token', { form: { grant_type: 'client_credentials', client_id: client.identifier, client_secret: secret, scope } })
    return res.status()
  } finally {
    await ctx.dispose()
  }
}

/** The steps of a new application at /clients/create (UIX-389). Its edit page has every setting at once. */
export class NewClient {
  constructor(private readonly page: Page) {}

  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get next() { return this.page.getByRole('button', { name: 'Next', exact: true }) }
  get back() { return this.page.getByRole('button', { name: 'Back', exact: true }) }
  get create() { return this.page.getByRole('button', { name: /^(Create application|Saving…)$/ }) }
  get displayName() { return this.page.getByRole('textbox', { name: /^Display Name\b/ }) }
  get name() { return this.page.getByRole('textbox', { name: /^Name\b/ }) }
  get domain() { return this.page.getByRole('textbox', { name: /^Domain\b/ }) }
  get scopes() { return this.page.getByRole('textbox', { name: /^Allowed Scopes\b/ }) }
  /** The one title at the top of the current step. */
  title(name: string | RegExp) { return this.page.getByRole('heading', { name, level: 2 }) }
  type(type: ClientType) { return this.page.getByRole('radio', { name: new RegExp(`^${NEW_TYPE_LABEL[type]}`) }) }
  redirect(n = 1) { return this.page.getByRole('textbox', { name: `Address after sign-in ${n}` }) }
  logout(n = 1) { return this.page.getByRole('textbox', { name: `Address after sign-out ${n}` }) }
  origin(n = 1) { return this.page.getByRole('textbox', { name: `Allowed web origin ${n}` }) }
  error(field: 'Name' | 'Display Name' | 'Domain') {
    const box = field === 'Name' ? this.name : field === 'Display Name' ? this.displayName : this.domain
    return this.page.getByRole('group').filter({ has: box }).getByRole('alert')
  }

  async open(): Promise<void> {
    await this.page.goto('/clients/create')
    await expect(this.title('What are you connecting?')).toBeVisible()
  }

  async chooseType(type: ClientType): Promise<void> {
    await this.type(type).check({ force: true })
    await expect(this.type(type)).toBeChecked()
  }

  /** From the start to the About step of `type`. */
  async openAbout(type: ClientType = 'spa'): Promise<void> {
    await this.open()
    await this.chooseType(type)
    await this.next.click()
    await expect(this.displayName).toBeVisible()
  }

  async fillAbout(values: { name: string; displayName: string; domain?: string }): Promise<void> {
    // The name follows the display name until it is typed, so it is filled last.
    await this.displayName.fill(values.displayName)
    await this.name.fill(values.name)
    if (values.domain !== undefined) await this.domain.fill(values.domain)
  }

  /** From the start to the third step: Sign-in, or Access of a job. */
  async openSignIn(values: { name: string; displayName: string; type?: ClientType; domain?: string }): Promise<void> {
    await this.openAbout(values.type)
    await this.fillAbout(values)
    await this.next.click()
    await expect(values.type === 'm2m' ? this.scopes : this.redirect()).toBeVisible()
  }

  /** From the start to the last step, with everything filled in. */
  async openCheck(values: { name: string; displayName: string; type?: ClientType; domain?: string; redirect?: string; scopes?: string }): Promise<void> {
    await this.openSignIn(values)
    if (values.redirect) await this.redirect().fill(values.redirect)
    if (values.scopes) await this.scopes.fill(values.scopes)
    await this.toCheck()
  }

  async toCheck(): Promise<void> {
    await this.next.click()
    await expect(this.create).toBeEnabled()
  }

  /** Opens one of the advanced settings of the last step. */
  async openSetting(name: RegExp): Promise<void> {
    await this.page.getByRole('button', { name }).click()
  }

  /** The last screen, for which there is no toast: it would cover its buttons. */
  get done() { return this.page.getByRole('button', { name: 'Connect another app' }) }
  ready(displayName: string) { return this.title(`${displayName} is ready`) }
}

const NEW_TYPE_LABEL: Record<ClientType, string> = {
  spa: 'Single page app',
  traditional: 'Website with a server',
  mobile: 'Mobile or desktop app',
  m2m: 'Job or service',
}

/** The edit form at /clients/:id/edit. */
export class ClientForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: /^Name\b/ }) }
  get displayName() { return this.page.getByRole('textbox', { name: /^Display Name\b/ }) }
  get domain() { return this.page.getByRole('textbox', { name: /^Domain\b/ }) }
  get clientType() { return this.page.getByRole('combobox', { name: /^Client Type\b/ }) }
  get status() { return this.page.getByRole('combobox', { name: /^Status\b/ }) }
  get scopes() { return this.page.getByRole('textbox', { name: /^Allowed Scopes\b/ }) }
  get update() { return this.page.getByRole('button', { name: 'Update Client' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under the field whose textbox is `field`. */
  error(field: 'Name' | 'Display Name' | 'Domain') {
    const box = field === 'Name' ? this.name : field === 'Display Name' ? this.displayName : this.domain
    return this.page.getByRole('group').filter({ has: box }).getByRole('alert')
  }

  redirect(n = 1) { return this.page.getByRole('textbox', { name: `Redirect URIs ${n}` }) }
  logout(n = 1) { return this.page.getByRole('textbox', { name: `Allowed Logout URLs ${n}` }) }
  origin(n = 1) { return this.page.getByRole('textbox', { name: `Additional Web Origins ${n}` }) }

  async openEdit(clientId: string): Promise<void> {
    await this.page.goto(`/clients/${clientId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
    // The OAuth settings load after the client itself; editing before they are in place would be overwritten.
    await expect(this.page.getByRole('combobox', { name: /^Token Endpoint Auth Method/ })).not.toHaveText(/Select auth method/)
  }

  async addMetadata(key: string, value: string): Promise<void> {
    await this.page.getByRole('button', { name: 'Add Field' }).first().click()
    await this.page.getByRole('textbox', { name: 'Metadata key' }).last().fill(key)
    await this.page.getByRole('textbox', { name: 'Metadata value' }).last().fill(value)
  }

  async chooseType(type: ClientType): Promise<void> {
    await this.clientType.click()
    await this.page.getByRole('option', { name: TYPE_LABEL[type], exact: true }).click()
    await expect(this.clientType).toHaveText(TYPE_LABEL[type])
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  /** Fills the basics of a form for a valid client of `type`. */
  async fillBasics(values: { name: string; displayName: string; type?: ClientType; domain?: string }): Promise<void> {
    await this.name.fill(values.name)
    await this.displayName.fill(values.displayName)
    if (values.type) await this.chooseType(values.type)
    if (values.domain !== undefined) await this.domain.fill(values.domain)
  }
}

/** The Clients listing at /clients, narrowed to one client by search (carried in the URL, so the first request has it). */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/clients?search=${encodeURIComponent(name)}`)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

/** Opens the row's ⋯ menu and picks `item`. */
export async function rowAction(page: Page, name: string, item: string): Promise<void> {
  const row = await openListingFor(page, name)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

/** Opens the details header's ⋮ menu and picks `item`. */
export async function headerAction(page: Page, item: string): Promise<void> {
  await page.getByRole('button', { name: 'Open actions' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

/** The name a type-to-confirm dialog asks for ("Type <name> to confirm"). */
export async function confirmName(dialog: Locator): Promise<string> {
  const prompt = (await dialog.getByRole('textbox').evaluate((el: HTMLInputElement) => el.labels?.[0]?.textContent ?? '')).trim()
  const name = /^Type (.+) to confirm$/.exec(prompt)?.[1]
  if (!name) throw new Error(`unexpected confirm prompt: ${prompt}`)
  return name
}

export async function typeConfirmName(dialog: Locator): Promise<void> {
  await dialog.getByRole('textbox').fill(await confirmName(dialog))
}

type Tab = 'overview' | 'identity-providers' | 'credentials' | 'config' | 'uris' | 'apis' | 'roles' | 'metadata'

/** The details page of a client, once loaded. */
export async function openDetails(page: Page, client: { id: string; displayName: string }, tab?: Tab): Promise<void> {
  await page.goto(`/clients/${client.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: client.displayName })).toBeVisible()
}

// --- APIs and their permissions ------------------------------------------------

export interface ApiRef {
  id: string
  displayName: string
}

/** A new API with no permissions (its own service), for cases that need a second API. */
export async function seedBareApi(operator: Operator): Promise<ApiRef> {
  const suffix = randomBytes(4).toString('hex').slice(0, 8)
  const svc = await operator.api<{ service_id: string }>('POST', '/api/v1/services', {
    name: `qa-svc-${suffix}`,
    display_name: `QA service ${suffix}`,
    description: 'QA seeded service',
    version: '1.0.0',
    status: 'active',
  })
  const displayName = `QA API ${suffix}`
  const created = await operator.api<{ api_id: string }>('POST', '/api/v1/apis', {
    name: `qa-api-${suffix}`,
    display_name: displayName,
    description: 'QA seeded API',
    status: 'active',
    service_id: svc.service_id,
  })
  return { id: created.api_id, displayName }
}

/**
 * Four real permissions (`api:*`) of the seeded Auth API. A client can only be
 * granted permissions the granting admin holds, so cases use the permissions the
 * seeded super-admin holds instead of minting new ones. They sort among the
 * first 100 permissions, the ones the console's add dialogs can list.
 */
export async function seedAuthApiPermissions(operator: Operator): Promise<{ api: ApiRef; permissions: { id: string; name: string }[] }> {
  const found = await operator.api<{ rows: { permission_id: string; name: string; api: { api_id: string; display_name: string } }[] }>(
    'GET',
    '/api/v1/permissions?page=1&limit=50&name=api:',
  )
  const rows = found.rows.filter((p) => /^api:(read|create|update|delete)$/.test(p.name)).sort((a, b) => a.name.localeCompare(b.name))
  return {
    api: { id: rows[0].api.api_id, displayName: rows[0].api.display_name },
    permissions: rows.map((p) => ({ id: p.permission_id, name: p.name })),
  }
}

/** An identity provider of its own (Auth0, its own issuer and client id), which a client can connect and disconnect. */
export async function seedIdp(operator: Operator): Promise<{ id: string; name: string; displayName: string }> {
  const suffix = randomBytes(4).toString('hex').slice(0, 8)
  const name = `qa-idp-${suffix}`
  const displayName = `QA IdP ${name}`
  const created = await operator.api<{ identity_provider_id: string }>('POST', '/api/v1/identity_providers', {
    name,
    display_name: displayName,
    provider: 'auth0',
    provider_type: 'enterprise',
    issuer: `https://qa-${suffix}.auth0.com`,
    provider_client_id: `qa-client-${suffix}`,
    provider_client_secret: 'qa-client-secret',
    status: 'active',
    config: {},
  })
  return { id: created.identity_provider_id, name, displayName }
}

export interface ClientApiRow {
  api: { api_id: string; display_name: string }
  permissions: { permission_id: string; name: string }[]
}

export async function getClientApis(operator: Operator, clientId: string): Promise<ClientApiRow[]> {
  const res = await operator.api<{ apis: ClientApiRow[] }>('GET', `/api/v1/clients/${clientId}/apis`)
  return res.apis ?? []
}

/** A client created inside another tenant, through the root tenant's admin routes. */
export async function foreignClient(operator: Operator, tenantId: string, name = `qa-foreign-${randomBytes(3).toString('hex').slice(0, 6)}`) {
  const created = await operator.api<{ client: { client_id: string; identifier: string } }>('POST', `/api/v1/admin/tenants/${tenantId}/clients`, {
    name,
    display_name: 'Foreign tenant client',
    client_type: 'spa',
    status: 'active',
    config: { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' },
  })
  return { id: created.client.client_id, name }
}

/** Role names that sort first in the assign dialogs, which list the first 100 roles by name. */
export const FIRST_ROLES_LABEL = 'aa-qa'

/** The built-in console client's row: the search term "auth" is in both its name and its display name. */
export async function openSystemClientRow(page: Page) {
  await page.goto('/clients?search=auth')
  const row = page.getByRole('row').filter({ hasText: 'Maintainerd Auth Console' })
  await expect(row).toHaveCount(1)
  return row
}
