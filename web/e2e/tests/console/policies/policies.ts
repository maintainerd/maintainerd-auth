import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers owned by the console Policies lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export interface Statement {
  sid?: string
  effect: 'allow' | 'deny'
  action: string[]
  resource: string[]
}

export interface PolicyDoc {
  version: string
  statement: Statement[]
}

export const DOC: PolicyDoc = { version: 'v1', statement: [{ effect: 'allow', action: ['user:read'], resource: ['auth:*'] }] }

export function policyName(prefix = 'qa-pol'): string {
  return `${prefix}-${randomBytes(4).toString('hex')}`
}

/**
 * The listing search sends the term as name, description AND version filters
 * (the UIX-232 bug class), so a row is only found by a term all three hold:
 * the name's random suffix, which seeded policies also carry in both.
 */
export const token = (name: string): string => name.split('-').pop()!

export interface ApiPolicy {
  policy_id: string
  name: string
  description?: string
  version: string
  status: 'active' | 'inactive'
  is_system: boolean
  document: PolicyDoc
}

/** A custom policy seeded through the API. */
export async function seedPolicy(operator: Operator, over: Partial<{ name: string; description: string; version: string; status: string; document: PolicyDoc }> = {}) {
  const name = over.name ?? policyName()
  const p = await operator.api<{ policy_id: string }>('POST', '/api/v1/policies', {
    name,
    description: over.description ?? `QA seeded policy ${token(name)}`,
    version: over.version ?? token(name),
    status: over.status ?? 'active',
    document: over.document ?? DOC,
  })
  return { id: p.policy_id, name }
}

export async function getPolicy(operator: Operator, id: string): Promise<ApiPolicy> {
  return operator.api<ApiPolicy>('GET', `/api/v1/policies/${id}`)
}

export async function findPolicies(operator: Operator, name: string): Promise<ApiPolicy[]> {
  const res = await operator.api<{ rows: ApiPolicy[] }>('GET', `/api/v1/policies?page=1&limit=50&name=${encodeURIComponent(name)}`)
  return res.rows.filter((p) => p.name === name)
}

/** A service the policy can be applied to. */
export async function seedService(operator: Operator) {
  const name = policyName('qa-svc')
  const s = await operator.api<{ service_id: string }>('POST', '/api/v1/services', { name, display_name: `QA ${name}`, description: 'QA', version: 'v1', status: 'active' })
  return { id: s.service_id, name }
}

/** The create/edit form at /policies/create and /policies/:id/edit. */
export class PolicyForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: 'Policy Name' }) }
  get version() { return this.page.getByRole('textbox', { name: 'Version' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get reason() { return this.page.getByRole('textbox', { name: 'Reason for this change' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Policy' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Policy' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get addStatement() { return this.page.getByRole('button', { name: 'Add Statement' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }
  get sids() { return this.page.getByRole('textbox', { name: 'Statement ID' }) }
  get resources() { return this.page.getByPlaceholder('e.g., auth:users, auth:*, *') }
  get actions() { return this.page.getByPlaceholder('e.g., users:read, users:write, users:*') }
  /** The effect selects, one per statement (the Status select shows Active/Inactive). */
  get effects() { return this.page.getByRole('combobox').filter({ hasText: /^(Allow|Deny)$/ }) }
  get removeStatement() { return this.page.getByRole('button', { name: 'Remove', exact: true }) }

  /** The inline error under a basic-information field. */
  error(field: 'Policy Name' | 'Version' | 'Description') {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: new RegExp(`^${field}`) }) }).getByRole('alert')
  }

  /** Any statement-level message (the editor renders them as plain paragraphs). */
  message(text: string | RegExp) {
    return this.page.getByText(text)
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/policies/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(policyId: string): Promise<void> {
    await this.page.goto(`/policies/${policyId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
    await expect(this.actions.first()).not.toHaveValue('')
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  /** Fills the basic information; undefined leaves a field alone. */
  async fill(v: { name?: string; version?: string; description?: string }): Promise<void> {
    if (v.name !== undefined) await this.name.fill(v.name)
    if (v.version !== undefined) await this.version.fill(v.version)
    if (v.description !== undefined) await this.description.fill(v.description)
  }

  /**
   * Fills the statements of a form that starts with one empty statement (create)
   * by adding statements, then each statement's resources and actions. Statement
   * i's Add Resource / Add Action buttons are the i-th of their kind.
   */
  async fillStatements(statements: Statement[]): Promise<void> {
    let resources = 0
    let actions = 0
    for (const [i, s] of statements.entries()) {
      if (i > 0) await this.addStatement.click()
      await expect(this.sids).toHaveCount(i + 1)
      if (s.sid) await this.sids.nth(i).fill(s.sid)
      if (s.effect === 'deny') await this.chooseEffect(i, 'Deny')
      for (let k = 1; k < s.resource.length; k++) await this.page.getByRole('button', { name: 'Add Resource' }).nth(i).click()
      for (let k = 1; k < s.action.length; k++) await this.page.getByRole('button', { name: 'Add Action' }).nth(i).click()
      for (const r of s.resource) await this.resources.nth(resources++).fill(r)
      for (const a of s.action) await this.actions.nth(actions++).fill(a)
    }
  }

  /** The effect select of statement i (the Status select comes first in the page). */
  async chooseEffect(i: number, label: 'Allow' | 'Deny'): Promise<void> {
    const select = this.effects.nth(i)
    await select.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(select).toHaveText(label)
  }

  /** A complete valid form: name, statements, optional version/description. */
  async fillValid(name: string, statements: Statement[] = DOC.statement, rest: { version?: string; description?: string } = {}): Promise<void> {
    await this.fill({ name, version: rest.version ?? 'v1', description: rest.description ?? 'QA policy' })
    await this.fillStatements(statements)
  }
}

/** The Policies listing narrowed to one policy by search. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/policies?search=${encodeURIComponent(token(name))}`)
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

/** Types the name a type-to-confirm dialog asks for. */
export async function typeConfirmName(dialog: Locator): Promise<void> {
  const prompt = (await dialog.getByRole('textbox').evaluate((el: HTMLInputElement) => el.labels?.[0]?.textContent ?? '')).trim()
  const name = /^Type (.+) to confirm$/.exec(prompt)?.[1]
  if (!name) throw new Error(`unexpected confirm prompt: ${prompt}`)
  await dialog.getByRole('textbox').fill(name)
}

export async function openDetails(page: Page, policy: { id: string; name: string }, tab?: 'statements' | 'services' | 'roles' | 'history'): Promise<void> {
  await page.goto(`/policies/${policy.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: policy.name })).toBeVisible()
}
