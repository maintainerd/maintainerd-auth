import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers owned by the console Permissions lane (docs/qa/README.md: an
// area's helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215, case C-USR-75). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

const hex = (n = 4) => randomBytes(n).toString('hex')

export interface SeededApi {
  id: string
  name: string
  displayName: string
  serviceId: string
}

/** A custom service and a custom API under it (permissions cannot be added to a system API). */
export async function seedApi(operator: Operator, label = 'qa-prm'): Promise<SeededApi> {
  const suffix = hex()
  const service = await operator.api<{ service_id: string }>('POST', '/api/v1/services', {
    name: `${label}-svc-${suffix}`,
    display_name: `QA service ${suffix}`,
    description: 'QA seeded service',
    version: 'v1',
    status: 'active',
  })
  const name = `${label}-api-${suffix}`
  const displayName = `QA API ${suffix}`
  const api = await operator.api<{ api_id: string }>('POST', '/api/v1/apis', {
    name,
    display_name: displayName,
    description: 'QA seeded API',
    status: 'active',
    service_id: service.service_id,
  })
  return { id: api.api_id, name, displayName, serviceId: service.service_id }
}

/** A permission name no other test uses: `qa<hex>:<action>`. */
export function permissionName(action = 'read'): string {
  return `qa${hex()}:${action}`
}

export interface ApiPermission {
  permission_id: string
  name: string
  description: string
  status: 'active' | 'inactive'
  is_system: boolean
  api?: { api_id: string; name: string; display_name: string }
}

export async function seedPermission(
  operator: Operator,
  api: { id: string },
  opts: { name?: string; description?: string; status?: 'active' | 'inactive' } = {},
): Promise<ApiPermission> {
  const name = opts.name ?? permissionName()
  const created = await operator.api<{ permission_id: string }>('POST', '/api/v1/permissions', {
    name,
    // the listing's search ANDs name and description (UIX-232), so the default description holds the name
    description: opts.description ?? name,
    status: opts.status ?? 'active',
    api_id: api.id,
  })
  return getPermission(operator, created.permission_id)
}

export async function getPermission(operator: Operator, id: string): Promise<ApiPermission> {
  return operator.api<ApiPermission>('GET', `/api/v1/permissions/${id}`)
}

/** Permissions whose name contains `name`. */
export async function findPermissions(operator: Operator, name: string): Promise<ApiPermission[]> {
  const res = await operator.api<{ rows: ApiPermission[] }>('GET', `/api/v1/permissions?page=1&limit=100&name=${encodeURIComponent(name)}`)
  return res.rows
}

/** The Add Permission dialog on /permissions. */
export class PermissionDialog {
  constructor(private readonly page: Page) {}

  get dialog() { return this.page.getByRole('dialog', { name: 'Add Permission' }) }
  get api() { return this.dialog.getByRole('combobox', { name: /^API/ }) }
  get name() { return this.dialog.getByRole('textbox', { name: /Permission Name/ }) }
  get description() { return this.dialog.getByRole('textbox', { name: /^Description/ }) }
  get status() { return this.dialog.getByRole('combobox', { name: /^Status/ }) }
  get create() { return this.dialog.getByRole('button', { name: /Create Permission|Saving/ }) }
  get cancel() { return this.dialog.getByRole('button', { name: 'Cancel' }) }

  /** The inline error under the field whose control is `field`. */
  error(field: 'api' | 'name' | 'description'): Locator {
    // `has` is matched inside each group, so the control is located from the page, not through the dialog.
    const control =
      field === 'api'
        ? this.page.getByRole('combobox', { name: /^API/ })
        : field === 'name'
          ? this.page.getByRole('textbox', { name: /Permission Name/ })
          : this.page.getByRole('textbox', { name: /^Description/ })
    return this.dialog.getByRole('group').filter({ has: control }).getByRole('alert')
  }

  async open(): Promise<void> {
    await this.page.goto('/permissions')
    await this.page.getByRole('button', { name: 'New Permission' }).click()
    await expect(this.dialog).toBeVisible()
  }

  async chooseApi(api: { displayName: string }): Promise<void> {
    await this.api.click()
    await this.page.getByPlaceholder(/Search/).last().fill(api.displayName)
    // The list is searched on the server: pick once it has narrowed to the one match.
    await expect(this.page.getByRole('option')).toHaveCount(1)
    await this.page.getByRole('option', { name: new RegExp(api.displayName) }).click()
  }

  async fill(values: { name?: string; description?: string }): Promise<void> {
    if (values.name !== undefined) await this.name.fill(values.name)
    if (values.description !== undefined) await this.description.fill(values.description)
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }
}

/** The Permissions listing, narrowed to one permission by the search box. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/permissions?search=${encodeURIComponent(name)}`)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

type Raw = { id: string; name: string }

/** A custom API created inside another tenant, by the root operator's cross-tenant routes. */
export async function foreignApi(operator: Operator, tenantId: string): Promise<Raw> {
  const suffix = hex()
  const service = await operator.api<{ service_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/services`, {
    name: `qa-fsvc-${suffix}`,
    display_name: `Foreign service ${suffix}`,
    description: 'other tenant',
    version: 'v1',
    status: 'active',
  })
  const name = `qa-fapi-${suffix}`
  const api = await operator.api<{ api_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/apis`, {
    name,
    display_name: `Foreign API ${suffix}`,
    description: 'other tenant',
    status: 'active',
    service_id: service.service_id,
  })
  return { id: api.api_id, name }
}

/** A custom permission inside another tenant. */
export async function foreignPermission(operator: Operator, tenantId: string, apiId: string, name = permissionName()): Promise<Raw> {
  const created = await operator.api<{ permission_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/permissions`, {
    name,
    description: 'other tenant',
    status: 'active',
    api_id: apiId,
  })
  return { id: created.permission_id, name }
}

/** Types `term` in the listing's search and waits for the list request that carries it, so a stale page is never asserted on. */
export async function searchFor(page: Page, term: string): Promise<void> {
  const answered = page.waitForResponse((r) => r.url().includes('/api/v1/permissions?') && r.url().includes(`=${encodeURIComponent(term)}`))
  await page.getByRole('textbox', { name: /Search permissions/ }).fill(term)
  await answered
}
