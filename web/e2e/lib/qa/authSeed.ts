import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import { Operator as OperatorClass, type Operator } from './operator'

// Seeding and page helpers shared by the four areas of QA lane B (identity
// providers, registration flows, invites, branding), through the management API.

/**
 * The top bar's ⌘K hint fails colour contrast on every console page
 * (UIX-215, case C-USR-75). Scans leave it out so they still catch anything
 * else on the page.
 */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

/** A name no other test uses, at most `max` characters. */
export function slug(prefix: string, max = 40): string {
  return `${prefix}-${randomBytes(4).toString('hex')}`.slice(0, max)
}

// --- clients and registration flows -----------------------------------------

/**
 * A flow can only carry custom roles its author holds ("you cannot grant roles
 * you do not possess"; system roles are refused), and an invitation to such a
 * flow can only be sent by someone who holds them too. Giving the shared
 * seeding admin a role would revoke its own session, so the role goes to a
 * separate super-admin whose own management client is the `author`.
 */
export interface RoleAuthor {
  author: Operator
  role: { id: string; name: string }
  dispose(): Promise<void>
}

export async function roleAuthor(operator: Operator, label = 'qa-flowrole'): Promise<RoleAuthor> {
  const role = await operator.role([], label)
  const user = await operator.readyUser({ label: 'qa-flowauth', totp: true, roleIds: [await operator.superAdminRole(), role.id] })
  const author = await OperatorClass.create(user)
  return { author, role, dispose: () => author.dispose() }
}

export interface SeededClient {
  id: string
  identifier: string
  name: string
}

/** A single page app client with one redirect URI, for a registration flow. */
export async function seedClient(operator: Operator, redirect: string[] = ['https://app.example.com/callback'], displayName?: string): Promise<SeededClient> {
  const name = slug('qa-fcl', 30)
  const created = await operator.api<{ client: { client_id: string; identifier: string } }>('POST', '/api/v1/clients', {
    name,
    display_name: displayName ?? `QA client ${name}`,
    client_type: 'spa',
    domain: 'app.example.com',
    status: 'active',
    config: { grant_types: ['authorization_code', 'refresh_token'], response_types: ['code'], token_endpoint_auth_method: 'none' },
  })
  if (redirect.length) await operator.api('PUT', `/api/v1/clients/${created.client.client_id}/uris`, { redirect_uri: redirect })
  return { id: created.client.client_id, identifier: created.client.identifier, name }
}

export interface FlowApi {
  registration_flow_id: string
  name: string
  description?: string
  status: 'active' | 'inactive'
  client_id?: string
  verification_required: boolean
  required_fields?: string[]
  is_system: boolean
  roles?: { role_id: string; name: string }[]
}

export interface SeededFlow {
  id: string
  name: string
  client: SeededClient
}

/** A registration flow of its own on a client of its own. */
export async function seedFlow(
  operator: Operator,
  opts: { name?: string; status?: 'active' | 'inactive'; client?: SeededClient; roleIds?: string[]; by?: Operator; description?: string; requiredFields?: string[]; verification?: boolean } = {},
): Promise<SeededFlow> {
  const client = opts.client ?? (await seedClient(operator))
  const name = opts.name ?? slug('qa-flow', 40)
  const created = await (opts.by ?? operator).api<{ registration_flow_id: string }>('POST', '/api/v1/registration_flows', {
    name,
    description: opts.description ?? 'QA seeded flow',
    status: opts.status ?? 'active',
    client_id: client.id,
    role_ids: opts.roleIds ?? [],
    verification_required: opts.verification ?? false,
    required_fields: opts.requiredFields ?? [],
  })
  return { id: created.registration_flow_id, name, client }
}

export async function getFlow(operator: Operator, id: string): Promise<FlowApi> {
  return operator.api<FlowApi>('GET', `/api/v1/registration_flows/${id}`)
}

export async function flowRoleNames(operator: Operator, id: string): Promise<string[]> {
  const res = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/registration_flows/${id}/roles?page=1&limit=100`)
  return res.rows.map((r) => r.name).sort()
}

// --- identity providers -----------------------------------------------------

export interface IdpApi {
  identity_provider_id: string
  name: string
  display_name: string
  provider: string
  provider_type: string
  issuer?: string
  provider_client_id?: string
  status: 'active' | 'inactive'
  is_system: boolean
  is_default: boolean
  allow_registration?: boolean
  allow_jit_provisioning?: boolean
  allow_token_federation?: boolean
  allow_token_exchange?: boolean
  allowed_audiences?: string[]
  email_domains?: string[]
  config?: Record<string, unknown>
  identifier?: string
}

export interface SeededIdp {
  id: string
  name: string
  displayName: string
}

/** An Auth0 identity provider of its own (its own issuer and client id). */
export async function seedIdp(operator: Operator, opts: { status?: 'active' | 'inactive'; name?: string } = {}): Promise<SeededIdp> {
  const suffix = randomBytes(4).toString('hex')
  const name = opts.name ?? `qa-idp-${suffix}`
  const displayName = `QA IdP ${name}`
  const created = await operator.api<{ identity_provider_id: string }>('POST', '/api/v1/identity_providers', {
    name,
    display_name: displayName,
    provider: 'auth0',
    provider_type: 'enterprise',
    issuer: `https://qa-${suffix}.auth0.com`,
    provider_client_id: `qa-client-${suffix}`,
    provider_client_secret: 'qa-client-secret',
    status: opts.status ?? 'active',
    config: {},
  })
  return { id: created.identity_provider_id, name, displayName }
}

export async function getIdp(operator: Operator, id: string): Promise<IdpApi> {
  return operator.api<IdpApi>('GET', `/api/v1/identity_providers/${id}`)
}

// --- listings and dialogs ----------------------------------------------------

/** Opens the row's ⋯ menu and picks `item`. */
export async function pickRowAction(page: Page, row: Locator, item: string): Promise<void> {
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  // Until the menu has gone, its typeahead takes the keys meant for the dialog.
  await expect(page.getByRole('menu')).toBeHidden()
}

/** Opens the details header's ⋮ menu and picks `item`. */
export async function pickHeaderAction(page: Page, item: string): Promise<void> {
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

/** Types the name the type-to-confirm dialog asks for. */
export async function typeConfirmName(dialog: Locator): Promise<void> {
  await dialog.getByRole('textbox').fill(await confirmName(dialog))
}
