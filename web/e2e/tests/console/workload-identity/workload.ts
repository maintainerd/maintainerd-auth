import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'
import { seedApi } from '../apis/apis'
import { seedClient } from '../clients/clients'

// Page helpers and seeding owned by the console Workload identity lane
// (docs/qa/README.md: an area's helpers live in its folder, so lanes never edit
// shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again|Failed to/i
export const WLI_API = '/api/v1/workload-identity-federations'
export const NO_ACCESS = "You don't have access"

/**
 * An OIDC issuer the server can discover: create and update probe the issuer's
 * discovery document from the server (a live HTTPS call that refuses loopback
 * and private addresses), so the cases use a public issuer. Accounts.google.com
 * serves /.well-known/openid-configuration and needs no credentials.
 */
export const ISSUER = 'https://accounts.google.com'

export interface ApiFederation {
  workload_identity_federation_id: string
  client_id: string
  name: string
  description: string
  issuer_url: string
  audience: string
  subject_claim: string
  subject_pattern: string
  allowed_scopes: string[]
  attribute_mapping: Record<string, string>
  is_active: boolean
  created_at: string
  updated_at: string
}

export const hex = (n = 4): string => randomBytes(n).toString('hex')

export function federationName(prefix = 'qa-wli'): string {
  return `${prefix}-${hex(4)}`
}

export interface Workload {
  client: { id: string; identifier: string; name: string; displayName: string }
  api: { id: string; identifier: string; displayName: string }
}

/** A client linked to an active API with an identifier: what a federation needs (the audience is that identifier). */
export async function seedWorkload(operator: Operator, opts: { apiStatus?: 'active' | 'inactive' } = {}): Promise<Workload> {
  const client = await seedClient(operator, { type: 'm2m', label: 'qa-wli-cli' })
  const api = await seedApi(operator, { label: 'qa-wli-api', identifier: `https://api-${hex(5)}.example.com/wli`, status: opts.apiStatus })
  await operator.api('POST', `/api/v1/clients/${client.id}/apis`, { api_ids: [api.id] })
  return {
    client: { id: client.id, identifier: client.identifier, name: client.name, displayName: client.displayName },
    api: { id: api.id, identifier: api.identifier, displayName: api.displayName },
  }
}

export interface FederationBody {
  client_id: string
  name: string
  description?: string
  issuer_url?: string
  audience: string
  subject_claim?: string
  subject_pattern?: string
  allowed_scopes?: string[]
  attribute_mapping?: Record<string, string>
  is_active?: boolean
}

export function federationBody(w: Workload, over: Partial<FederationBody> = {}): FederationBody {
  return {
    client_id: w.client.id,
    name: federationName(),
    description: 'QA federation',
    issuer_url: ISSUER,
    audience: w.api.identifier,
    subject_claim: 'sub',
    subject_pattern: 'repo:acme/app:ref:refs/heads/main',
    allowed_scopes: [],
    attribute_mapping: {},
    is_active: true,
    ...over,
  }
}

/** A federation of its own (new client and API), created through the API. */
export async function seedFederation(operator: Operator, over: Partial<FederationBody> = {}): Promise<{ fed: ApiFederation; workload: Workload }> {
  const workload = await seedWorkload(operator)
  const fed = await operator.api<ApiFederation>('POST', WLI_API, federationBody(workload, over))
  return { fed, workload }
}

export async function getFederation(operator: Operator, id: string): Promise<ApiFederation> {
  return operator.api<ApiFederation>('GET', `${WLI_API}/${id}`)
}

export async function findFederations(operator: Operator, name: string): Promise<ApiFederation[]> {
  const res = await operator.api<{ rows: ApiFederation[] }>('GET', `${WLI_API}?page=1&limit=100&name=${encodeURIComponent(name)}`)
  return res.rows.filter((f) => f.name === name)
}

/**
 * GET /clients/{id}/apis leaves the identifier of each API empty, so the form's
 * linked-API check never passes (the ticket behind C-WLI-17). Every other case
 * needs the form past that check to reach what it tests, so it answers the
 * request with the identifiers the API holds: the real response, patched.
 */
export async function fixLinkedApiIdentifiers(page: Page, operator: Operator): Promise<void> {
  await page.route('**/api/v1/clients/*/apis', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback()
    const clientId = new URL(route.request().url()).pathname.split('/').at(-2)
    const data = await operator.api<{ apis?: { api: { api_id: string; identifier: string } }[] }>('GET', `/api/v1/clients/${clientId}/apis`)
    for (const entry of data.apis ?? []) {
      entry.api.identifier = (await operator.api<{ identifier: string }>('GET', `/api/v1/apis/${entry.api.api_id}`)).identifier
    }
    return route.fulfill({ json: { success: true, data, message: 'Auth client APIs retrieved successfully' } })
  })
}

/** The create and edit form at /workload-identity/create and /:id/edit. */
export class FederationForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: /^Name/ }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get client() { return this.page.getByRole('combobox', { name: /Client/ }) }
  get active() { return this.page.getByRole('switch', { name: /Active/ }) }
  get issuer() { return this.page.getByRole('textbox', { name: /Issuer URL/ }) }
  get audience() { return this.page.getByRole('textbox', { name: /Audience/ }) }
  get subjectClaim() { return this.page.getByRole('textbox', { name: /Subject claim/ }) }
  get subjectPattern() { return this.page.getByRole('textbox', { name: /Subject pattern/ }) }
  get create() { return this.page.getByRole('button', { name: 'Create Federation' }) }
  get save() { return this.page.getByRole('button', { name: 'Save Changes' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get scopes() { return this.page.getByRole('textbox', { name: 'Allowed scopes' }) }
  get addMapping() { return this.page.getByRole('button', { name: 'Add', exact: true }) }
  get mappingSource() { return this.page.getByRole('textbox', { name: 'Source claim in the workload token' }) }
  get mappingTarget() { return this.page.getByRole('textbox', { name: 'Claim name to write in the issued token' }) }
  get removeMapping() { return this.page.getByRole('button', { name: 'Remove mapping' }) }

  /** The inline error under a field. */
  error(field: Locator) {
    return this.page.getByRole('group').filter({ has: field }).getByRole('alert')
  }

  /** Submits from the keyboard (Enter in the Name field): the way to send the form again after a refusal left a toast over the button. */
  async submit(): Promise<void> {
    await this.name.press('Enter')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/workload-identity/create')
    await expect(this.create).toBeEnabled()
    await expect(this.page.getByRole('heading', { name: 'New Workload Identity Federation' })).toBeVisible()
  }

  async openEdit(fed: { workload_identity_federation_id: string; name: string }): Promise<void> {
    await this.page.goto(`/workload-identity/${fed.workload_identity_federation_id}/edit`)
    await expect(this.save).toBeEnabled()
    await expect(this.name).toHaveValue(fed.name)
  }

  async chooseClient(displayName: string): Promise<void> {
    await this.client.click()
    await this.page.getByRole('option', { name: displayName, exact: true }).click()
    await expect(this.client).toHaveText(displayName)
  }

  /** Fills every required field with valid values; undefined leaves a field alone. */
  async fill(v: { name?: string; description?: string; issuer?: string; audience?: string; subjectClaim?: string; subjectPattern?: string }): Promise<void> {
    if (v.name !== undefined) await this.name.fill(v.name)
    if (v.description !== undefined) await this.description.fill(v.description)
    if (v.issuer !== undefined) await this.issuer.fill(v.issuer)
    if (v.audience !== undefined) await this.audience.fill(v.audience)
    if (v.subjectClaim !== undefined) await this.subjectClaim.fill(v.subjectClaim)
    if (v.subjectPattern !== undefined) await this.subjectPattern.fill(v.subjectPattern)
  }
}

/** The listing narrowed to one federation by the search in the URL. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/workload-identity?search=${encodeURIComponent(name)}`)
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

export async function confirmName(dialog: Locator): Promise<string> {
  const prompt = (await dialog.getByRole('textbox').evaluate((el: HTMLInputElement) => el.labels?.[0]?.textContent ?? '')).trim()
  const name = /^Type (.+) to confirm$/.exec(prompt)?.[1]
  if (!name) throw new Error(`unexpected confirm prompt: ${prompt}`)
  return name
}

export async function typeConfirmName(dialog: Locator): Promise<void> {
  await dialog.getByRole('textbox').fill(await confirmName(dialog))
}

export async function openDetails(page: Page, fed: { workload_identity_federation_id: string; name: string }, tab?: 'trust' | 'issued-token'): Promise<void> {
  await page.goto(`/workload-identity/${fed.workload_identity_federation_id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: fed.name })).toBeVisible()
}
