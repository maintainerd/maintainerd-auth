import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'

// Page helpers owned by the console Roles lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).

/**
 * The top bar's ⌘K hint fails colour contrast on every console page
 * (UIX-215, case C-USR-75). Scans leave it out so they still catch anything
 * else on the page.
 */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

/** The create/edit form at /roles/create and /roles/:id/edit. */
export class RoleForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: 'Name' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Role' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Role' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under the field whose control is `field`. */
  error(field: 'Name' | 'Description') {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: field }) }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/roles/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(roleId: string): Promise<void> {
    await this.page.goto(`/roles/${roleId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }
}

/** The Roles listing at /roles, narrowed to one role by search. */
export async function openListingFor(page: Page, name: string) {
  // The search is part of the URL, so the first list request already carries it
  // (typing it would re-render the rows under a menu that is already open).
  await page.goto(`/roles?search=${encodeURIComponent(name)}`)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

/** Opens the row's ⋯ menu and picks `item`. */
export async function rowAction(page: Page, name: string, item: string): Promise<void> {
  const row = await openListingFor(page, name)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  // Until the menu has gone, its typeahead takes the keys meant for the dialog.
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

/** Types the name the type-to-confirm dialog asks for. */
export async function typeConfirmName(dialog: Locator): Promise<void> {
  await dialog.getByRole('textbox').fill(await confirmName(dialog))
}

/** The details page of a role, once loaded. */
export async function openDetails(page: Page, role: { id: string; name: string }, tab?: 'permissions' | 'users' | 'policies'): Promise<void> {
  await page.goto(`/roles/${role.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: role.name })).toBeVisible()
}

// --- seeding through the management API -------------------------------------

type Operator = import('../../../lib/qa/operator').Operator

export interface SeededApi {
  displayName: string
  permissions: { id: string; name: string }[]
}

/**
 * Four real permissions (`webhook-endpoint:*`) of the seeded Auth API. A role can
 * only be granted permissions the granting admin holds (the escalation guard
 * answers 403 "you cannot grant … because you do not hold it"), so cases use
 * permissions the seeded super-admin holds instead of minting new ones.
 */
export async function seedApi(operator: Operator, count = 2): Promise<SeededApi> {
  const found = await operator.api<{ rows: { permission_id: string; name: string; api: { display_name: string } }[] }>(
    'GET',
    '/api/v1/permissions?page=1&limit=50&name=webhook-endpoint',
  )
  const rows = found.rows.filter((p) => /^webhook-endpoint:(read|create|update|delete)$/.test(p.name)).sort((a, b) => a.name.localeCompare(b.name))
  if (rows.length < count) throw new Error(`only ${rows.length} webhook-endpoint permissions are seeded`)
  return {
    displayName: rows[0].api.display_name,
    permissions: rows.slice(0, count).map((p) => ({ id: p.permission_id, name: p.name })),
  }
}

/** A custom policy with one allow statement the admin holds (policies cannot grant more than their author has). */
export async function seedPolicy(operator: Operator, label = 'qa-pol'): Promise<{ id: string; name: string }> {
  const name = `${label}-${randomBytes(4).toString('hex').slice(0, 8)}`
  const p = await operator.api<{ policy_id: string }>('POST', '/api/v1/policies', {
    name,
    description: 'QA seeded policy',
    version: 'v1',
    status: 'active',
    document: { version: 'v1', statement: [{ effect: 'allow', action: ['user:read'], resource: ['auth:*'] }] },
  })
  return { id: p.policy_id, name }
}

/** A role's permission names, as the API reports them. */
export async function rolePermissionNames(operator: Operator, roleId: string): Promise<string[]> {
  const res = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/roles/${roleId}/permissions?page=1&limit=100`)
  return res.rows.map((p) => p.name).sort()
}

export async function getRole(operator: Operator, roleId: string) {
  return operator.api<{ role_id: string; name: string; description: string; status: string; is_system: boolean; is_default: boolean }>(
    'GET',
    `/api/v1/roles/${roleId}`,
  )
}

/** Picks `api` in the Add Permissions dialog's API combobox, then narrows the permission list to the `webhook-endpoint:*` ones. */
export async function chooseApi(page: Page, dialog: Locator, api: { displayName: string }): Promise<void> {
  await dialog.getByRole('combobox').filter({ hasText: 'Select an API' }).click()
  await page.getByPlaceholder('Search APIs…').fill(api.displayName)
  await page.getByRole('option', { name: new RegExp(api.displayName) }).click()
  await dialog.getByPlaceholder('Search permissions…').fill('webhook-endpoint')
  await expect(dialog.getByRole('checkbox', { name: /webhook-endpoint:read/ })).toBeVisible()
}

/** The checkbox of a permission in the add dialog. */
export function permissionBox(dialog: Locator, name: string) {
  return dialog.getByRole('checkbox', { name: new RegExp(`^${name}(\\s|$)`) })
}

/** A username that sorts first in the assign dialogs, which list the first 100 users by username. */
export const FIRST_USERS_LABEL = 'aa-qa'

/** The Permissions tab starts as a table of what the role can do; the list has the names, their API and the menu. */
export async function showPermissionNames(page: Page): Promise<void> {
  await page.getByRole('tabpanel', { name: 'Permissions' }).getByLabel('How to show the permissions').getByText('List', { exact: true }).click()
}
