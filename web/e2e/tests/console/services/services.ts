import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers owned by the console Services lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }
export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export type ServiceStatus = 'active' | 'maintenance' | 'deprecated' | 'inactive'

export interface ApiService {
  service_id: string
  name: string
  display_name: string
  description: string
  version: string
  status: ServiceStatus
  is_system: boolean
}

/** A service name no other test uses (3–50 chars, lowercase/digits/hyphen). */
export function serviceName(prefix = 'qa-svc'): string {
  return `${prefix}-${randomBytes(4).toString('hex')}`
}

/** The create/edit form at /services/create and /services/:id/edit. */
export class ServiceForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: 'Service Name' }) }
  get displayName() { return this.page.getByRole('textbox', { name: 'Display Name' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get version() { return this.page.getByRole('textbox', { name: 'Version' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Service' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Service' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under the field whose textbox is `field`. */
  error(field: 'Service Name' | 'Display Name' | 'Description' | 'Version') {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: field }) }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/services/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(serviceId: string): Promise<void> {
    await this.page.goto(`/services/${serviceId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async fill(v: { name?: string; displayName?: string; description?: string; version?: string }): Promise<void> {
    if (v.name !== undefined) await this.name.fill(v.name)
    if (v.displayName !== undefined) await this.displayName.fill(v.displayName)
    if (v.description !== undefined) await this.description.fill(v.description)
    if (v.version !== undefined) await this.version.fill(v.version)
  }

  async chooseStatus(label: 'Active' | 'Maintenance' | 'Deprecated' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }
}

/** The Services listing at /services, narrowed to one service by search. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/services?search=${encodeURIComponent(name)}`)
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

/** The details page of a service, once loaded. */
export async function openDetails(page: Page, service: { id: string; displayName?: string }, tab?: 'apis' | 'policies'): Promise<void> {
  await page.goto(`/services/${service.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByText('Service Name', { exact: true })).toBeVisible()
}

// --- seeding through the management API -------------------------------------

export interface SeededService { id: string; name: string; displayName: string }

// The listing search ANDs name, display name, description and version
// (UIX-237), so a seeded service repeats its name in
// the description and the version to be reachable by search. C-SVC-80 seeds one without that.
export async function seedService(operator: Operator, opts: { label?: string; status?: ServiceStatus; description?: string; plain?: boolean } = {}): Promise<SeededService> {
  const name = serviceName(opts.label ?? 'qa-svc')
  const displayName = `QA ${name}`
  const s = await operator.api<{ service_id: string }>('POST', '/api/v1/services', {
    name,
    display_name: displayName,
    description: opts.description ?? (opts.plain ? 'QA seeded service' : name),
    version: opts.plain ? 'v1.0.0' : name.slice(0, 20),
    status: opts.status ?? 'active',
  })
  return { id: s.service_id, name, displayName }
}

export async function getService(operator: Operator, id: string): Promise<ApiService> {
  return operator.api<ApiService>('GET', `/api/v1/services/${id}`)
}

/** A custom policy with one allow statement the seeded admin holds. */
export async function seedPolicy(operator: Operator, label = 'qa-pol'): Promise<{ id: string; name: string }> {
  const name = `${label}-${randomBytes(4).toString('hex')}`
  const p = await operator.api<{ policy_id: string }>('POST', '/api/v1/policies', {
    name,
    description: 'QA seeded policy',
    version: 'v1',
    status: 'active',
    document: { version: 'v1', statement: [{ effect: 'allow', action: ['user:read'], resource: ['auth:*'] }] },
  })
  return { id: p.policy_id, name }
}

export const policyUrl = (serviceId: string, policyId: string) => `/api/v1/services/${serviceId}/policies/${policyId}`

export async function servicePolicyNames(operator: Operator, serviceId: string): Promise<string[]> {
  const res = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/policies?service_id=${serviceId}&page=1&limit=100`)
  return res.rows.map((p) => p.name).sort()
}

/** A system service (is_system) of the seeded tenant. */
export async function systemService(operator: Operator): Promise<ApiService> {
  const res = await operator.api<{ rows: ApiService[] }>('GET', '/api/v1/services?page=1&limit=50&is_system=true')
  const s = res.rows.find((r) => r.is_system)
  if (!s) throw new Error('no system service seeded')
  return s
}

/** The listing narrowed to system services (Type filter in the URL), the one system row opened. */
export async function openSystemRow(page: Page, sys: ApiService) {
  await page.goto('/services?is_system=system')
  const row = page.getByRole('row').filter({ hasText: sys.display_name })
  await expect(row).toHaveCount(1)
  return row
}
