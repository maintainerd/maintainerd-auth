import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers owned by the console APIs lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }
export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export interface SeededApi {
  id: string
  name: string
  displayName: string
  identifier: string
  serviceId: string
  serviceName: string
  serviceDisplayName: string
}

export function hex(n = 4): string {
  return randomBytes(n).toString('hex').slice(0, n)
}

/** A custom service, as an admin creates one. */
export async function seedService(operator: Operator, label = 'qa-svc') {
  const name = `${label}-${hex(10)}`
  const displayName = `QA ${name}`
  const s = await operator.api<{ service_id: string }>('POST', '/api/v1/services', { name, display_name: displayName, description: '', version: 'v1', status: 'active' })
  return { id: s.service_id, name, displayName }
}

/** A custom API in its own custom service. */
export async function seedApi(operator: Operator, opts: { label?: string; displayName?: string; status?: 'active' | 'inactive'; service?: { id: string; name: string; displayName: string }; identifier?: string } = {}): Promise<SeededApi> {
  const service = opts.service ?? (await seedService(operator))
  const name = `${opts.label ?? 'qa-api'}-${hex(10)}`
  const displayName = opts.displayName ?? `QA ${name}`
  const a = await operator.api<{ api_id: string; identifier: string }>('POST', '/api/v1/apis', {
    name,
    display_name: displayName,
    description: 'QA seeded API',
    status: opts.status ?? 'active',
    service_id: service.id,
    ...(opts.identifier && { identifier: opts.identifier }),
  })
  return { id: a.api_id, name, displayName, identifier: a.identifier, serviceId: service.id, serviceName: service.name, serviceDisplayName: service.displayName }
}

export interface ApiRow {
  api_id: string
  name: string
  display_name: string
  description: string
  identifier: string
  status: string
  is_system: boolean
  include_permissions_in_token: boolean
  service?: { service_id: string; display_name: string }
}

export const getApi = (operator: Operator, id: string) => operator.api<ApiRow>('GET', `/api/v1/apis/${id}`)

export async function findApis(operator: Operator, search: string): Promise<ApiRow[]> {
  return (await operator.api<{ rows: ApiRow[] }>('GET', `/api/v1/apis?page=1&limit=50&name=${encodeURIComponent(search)}`)).rows
}

export interface PermissionRow {
  permission_id: string
  name: string
  description: string
  status: string
  is_system: boolean
}

export async function seedPermission(operator: Operator, apiId: string, label = 'qa'): Promise<PermissionRow> {
  // `<label>x:read` stays out of the reserved first-segment namespaces.
  return operator.api<PermissionRow>('POST', '/api/v1/permissions', {
    name: `${label}${hex(10)}:read`,
    description: 'QA seeded permission',
    status: 'active',
    api_id: apiId,
  })
}

export async function apiPermissions(operator: Operator, apiId: string): Promise<PermissionRow[]> {
  return (await operator.api<{ rows: PermissionRow[] }>('GET', `/api/v1/permissions?page=1&limit=100&api_id=${apiId}`)).rows
}

/** The create/edit form at /apis/create and /apis/:id/edit. */
export class ApiForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: 'API Name' }) }
  get displayName() { return this.page.getByRole('textbox', { name: 'Display Name' }) }
  get identifier() { return this.page.getByRole('textbox', { name: /Identifier/ }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get service() { return this.page.getByRole('combobox', { name: /Service/ }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get includePermissions() { return this.page.getByRole('switch', { name: /Add permissions in the access token/ }) }
  get create() { return this.page.getByRole('button', { name: 'Create API' }) }
  get update() { return this.page.getByRole('button', { name: 'Update API' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under a text field. */
  error(field: 'API Name' | 'Display Name' | 'Identifier' | 'Description') {
    const box = field === 'Identifier' ? this.identifier : this.page.getByRole('textbox', { name: field })
    return this.page.getByRole('group').filter({ has: box }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/apis/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(apiId: string): Promise<void> {
    await this.page.goto(`/apis/${apiId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async fill(v: { name?: string; displayName?: string; identifier?: string; description?: string }): Promise<void> {
    if (v.name !== undefined) await this.name.fill(v.name)
    if (v.displayName !== undefined) await this.displayName.fill(v.displayName)
    if (v.identifier !== undefined) await this.identifier.fill(v.identifier)
    if (v.description !== undefined) await this.description.fill(v.description)
  }

  /** Picks the service in the searchable select. */
  async chooseService(displayName: string): Promise<void> {
    await this.service.click()
    await this.page.getByPlaceholder(/Search/).fill(displayName)
    await expect(this.page.getByRole('option', { name: displayName })).toHaveCount(1)
    await this.page.getByRole('option', { name: displayName }).click()
    await expect(this.page.getByRole('listbox')).toBeHidden()
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  /** A create form filled with valid values for `service`. */
  async fillValid(service: { displayName: string }, v: { name?: string; displayName?: string; identifier?: string; description?: string } = {}) {
    const name = v.name ?? `qa-api-${hex(10)}`
    await this.fill({ name, displayName: v.displayName ?? `QA ${name}`, identifier: v.identifier, description: v.description })
    await this.chooseService(service.displayName)
    return name
  }
}

/** The permission dialog opened from the API details Permissions tab. */
export class PermissionDialog {
  constructor(private readonly page: Page) {}

  get dialog() { return this.page.getByRole('dialog') }
  get name() { return this.dialog.getByRole('textbox', { name: 'Permission Name' }) }
  get description() { return this.dialog.getByRole('textbox', { name: 'Description' }) }
  get status() { return this.dialog.getByRole('combobox', { name: 'Status' }) }
  get create() { return this.dialog.getByRole('button', { name: 'Create Permission' }) }
  get update() { return this.dialog.getByRole('button', { name: 'Update Permission' }) }
  get cancel() { return this.dialog.getByRole('button', { name: 'Cancel' }) }

  error(field: 'Permission Name' | 'Description') {
    return this.dialog.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: field }) }).getByRole('alert')
  }

  async openAdd(): Promise<void> {
    await this.page.getByRole('button', { name: 'Add Permission' }).click()
    await expect(this.create).toBeEnabled()
  }

  async fill(v: { name?: string; description?: string }): Promise<void> {
    if (v.name !== undefined) await this.name.fill(v.name)
    if (v.description !== undefined) await this.description.fill(v.description)
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }
}

/** A permission's row on the API details Permissions tab. */
export function permissionItem(page: Page, name: string) {
  return page.locator('[data-md-listing-item]').filter({ hasText: name })
}

/** Picks `item` in the permission row's menu. */
export async function permissionAction(page: Page, name: string, item: 'Edit Permission' | 'Delete Permission'): Promise<void> {
  await permissionItem(page, name).getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

/** The APIs listing, newest first with a page of 100, to reach one API by name. */
export async function openListingFor(page: Page, name: string) {
  await page.goto('/apis?sortBy=created_at&sortOrder=desc&limit=100')
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

export async function rowAction(page: Page, name: string, item: string): Promise<void> {
  const row = await openListingFor(page, name)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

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

export async function openDetails(page: Page, api: { id: string; displayName: string }): Promise<void> {
  await page.goto(`/apis/${api.id}`)
  await expect(page.getByRole('heading', { name: api.displayName })).toBeVisible()
  const search = permissionSearch(page)
  await expect(search.or(page.getByText('No permissions', { exact: true })).or(page.getByText('Failed to load permissions')).first()).toBeVisible()
  if (await search.isVisible()) await showPermissionList(page)
}

export const permissionSearch = (page: Page) => page.getByRole('searchbox', { name: 'Search permissions of this API' })

/** The permissions start in groups; the list has their status, description and menu. */
export async function showPermissionList(page: Page): Promise<void> {
  await page.getByLabel('How to show the permissions').getByText('List', { exact: true }).click()
  await expect(page.locator('[data-md-listing-item]').first()).toBeVisible()
}

/** An API (with its permission) in another tenant, created through the root admin routes. */
export async function seedOtherTenantApi(operator: Operator, tenant: { id: string }, opts: { name?: string } = {}) {
  const base = `/api/v1/admin/tenants/${tenant.id}`
  const svcName = `qa-osvc-${hex(10)}`
  const svc = await operator.api<{ service_id: string }>('POST', `${base}/services`, { name: svcName, display_name: `QA ${svcName}`, description: '', version: 'v1', status: 'active' })
  const name = opts.name ?? `qa-oapi-${hex(10)}`
  const api = await operator.api<{ api_id: string; identifier: string }>('POST', `${base}/apis`, { name, display_name: `QA ${name}`, description: '', status: 'active', service_id: svc.service_id })
  const permission = await operator.api<{ permission_id: string; name: string }>('POST', `${base}/permissions`, { name: `qa${hex(10)}:read`, description: 'other tenant', status: 'active', api_id: api.api_id })
  return { apiId: api.api_id, name, displayName: `QA ${name}`, identifier: api.identifier, serviceId: svc.service_id, permissionId: permission.permission_id, permissionName: permission.name }
}
