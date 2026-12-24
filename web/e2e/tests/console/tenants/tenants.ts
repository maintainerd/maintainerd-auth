import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers owned by the console Tenants lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export const CREATE = { method: 'POST', path: '/api/v1/tenants' } as const
export const update = (id: string) => ({ method: 'PUT', path: `/api/v1/tenants/${id}` }) as const
export const setStatus = (id: string) => ({ method: 'PUT', path: `/api/v1/tenants/${id}/status` }) as const
export const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/tenants/${id}` }) as const

/** A valid tenant name of `n` characters that no other test uses. */
export const nameOf = (n: number) => `q${randomBytes(4).toString('hex')}-`.padEnd(n, 'x').slice(0, n)

export interface ApiTenant {
  tenant_id: string
  name: string
  display_name: string
  description: string
  status: 'active' | 'inactive' | 'pending' | 'suspended'
  is_system: boolean
  console_url?: string
  identity_url?: string
}

export async function getTenant(operator: Operator, id: string): Promise<ApiTenant> {
  return operator.api<ApiTenant>('GET', `/api/v1/tenants/${id}`)
}

/** Tenants whose name matches `name` exactly (the list endpoint filters by substring). */
export async function findTenants(operator: Operator, name: string): Promise<ApiTenant[]> {
  const res = await operator.api<{ rows: ApiTenant[] }>('GET', `/api/v1/tenants?page=1&limit=50&name=${encodeURIComponent(name)}`)
  return res.rows.filter((t) => t.name === name)
}

/** The create/edit form at /tenants/create and /tenants/:id/edit. */
export class TenantForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: 'Tenant Name' }) }
  get displayName() { return this.page.getByRole('textbox', { name: 'Display Name' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Tenant' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Tenant' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under the field whose control is `field`. */
  error(field: 'Tenant Name' | 'Display Name' | 'Description') {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: field }) }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/tenants/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(tenantId: string): Promise<void> {
    await this.page.goto(`/tenants/${tenantId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async fill(values: { name?: string; displayName?: string; description?: string }): Promise<void> {
    if (values.name !== undefined) await this.name.fill(values.name)
    if (values.displayName !== undefined) await this.displayName.fill(values.displayName)
    if (values.description !== undefined) await this.description.fill(values.description)
  }

  async chooseStatus(label: 'Active' | 'Inactive' | 'Pending' | 'Suspended'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }
}

/** The Tenants listing at /tenants, narrowed to one tenant by search (the term is part of the URL, so the first list request carries it). */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/tenants?search=${encodeURIComponent(name)}`)
  // Exact text: a short name such as the root tenant's "e2e" is a substring of other tenants' names.
  const row = page.getByRole('row').filter({ has: page.getByRole('cell').getByText(name, { exact: true }) })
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

/** The details page of a tenant, once loaded. */
export async function openDetails(page: Page, tenant: { id: string; displayName: string }, tab?: 'members'): Promise<void> {
  await page.goto(`/tenants/${tenant.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: tenant.displayName })).toBeVisible()
}

// --- members ------------------------------------------------------------------

export interface ApiMember {
  tenant_member_id: string
  role: 'owner' | 'admin' | 'member'
  user: { user_id: string; username: string; email: string; fullname: string; status: string }
}

export const addMember = (id: string) => ({ method: 'POST', path: `/api/v1/tenants/${id}/members` }) as const
export const invite = (id: string) => ({ method: 'POST', path: `/api/v1/tenants/${id}/members/invites` }) as const
export const memberRole = (id: string) => ({ method: 'PATCH', path: new RegExp(`^/api/v1/tenants/${id}/members/[^/]+/role$`) }) as const
export const removeMember = (id: string) => ({ method: 'DELETE', path: new RegExp(`^/api/v1/tenants/${id}/members/[^/]+$`) }) as const

export async function listMembers(operator: Operator, tenantId: string): Promise<ApiMember[]> {
  return (await operator.api<{ rows: ApiMember[] }>('GET', `/api/v1/tenants/${tenantId}/members?page=1&limit=100`)).rows
}

/**
 * Adds `user` to the tenant through the API; returns the new member row. The
 * tenant gets its own copy of the user: the member's `user.user_id` is not the
 * pool user's id, so rows are matched by email.
 */
export async function addMemberApi(operator: Operator, tenantId: string, user: { id: string; email: string }, role: ApiMember['role'] = 'member'): Promise<ApiMember> {
  await operator.api('POST', `/api/v1/tenants/${tenantId}/members`, { user_id: user.id, role })
  const found = (await listMembers(operator, tenantId)).find((m) => m.user.email === user.email)
  if (!found) throw new Error(`${user.email} is not a member of ${tenantId} after the add`)
  return found
}

/** The Members tab of a tenant's details page, once loaded. */
export async function openMembers(page: Page, tenant: { id: string; displayName: string }): Promise<void> {
  await openDetails(page, tenant, 'members')
  await expect(page.getByText('Tenant Members')).toBeVisible()
}

/** The card of the member with this email on the Members tab. */
export function memberCard(page: Page, email: string) {
  return page
    .locator('div', { has: page.getByText(email, { exact: true }) })
    .filter({ has: page.getByRole('button', { name: 'Open menu' }) })
    .last()
}

/** Opens the member's ⋯ menu and picks `item`. */
export async function memberAction(page: Page, email: string, item: string): Promise<void> {
  await memberCard(page, email).getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

/**
 * Opens the Add Member dialog with its user list narrowed to `username`. The
 * dialog's search box sends no `search` (UIX-266, C-TEN-83), so the list is the
 * first 20 users of the pool; the request is given the search here so every
 * other case finds its user however many users parallel tests have created.
 */
export async function openAddMember(page: Page, username: string): Promise<Locator> {
  await narrowCandidates(page, username)
  await page.getByRole('button', { name: 'Add Member', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Add Member to Tenant' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('checkbox')).toHaveCount(1)
  return dialog
}

/** Gives every membership-candidates request the `search` the dialog fails to send (UIX-266). */
export async function narrowCandidates(page: Page, username: string): Promise<void> {
  await page.route(/\/api\/v1\/users\/membership-candidates/, (route) => {
    const url = new URL(route.request().url())
    url.searchParams.set('search', username)
    return route.continue({ url: url.toString() })
  })
}
