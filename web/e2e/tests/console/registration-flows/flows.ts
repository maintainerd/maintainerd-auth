import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers of the console Registration flows lane (docs/qa/README.md).

export { HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT, getFlow, flowRoleNames, seedClient, seedFlow, typeConfirmName, pickRowAction, pickHeaderAction } from '../../../lib/qa/authSeed'

export const CREATE = { method: 'POST', path: '/api/v1/registration_flows' } as const
export const update = (id: string) => ({ method: 'PUT', path: `/api/v1/registration_flows/${id}` }) as const
export const setStatus = (id: string) => ({ method: 'PATCH', path: `/api/v1/registration_flows/${id}/status` }) as const
export const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/registration_flows/${id}` }) as const
export const assign = (id: string) => ({ method: 'POST', path: `/api/v1/registration_flows/${id}/roles` }) as const
export const unassign = (id: string, roleId: string) => ({ method: 'DELETE', path: `/api/v1/registration_flows/${id}/roles/${roleId}` }) as const

/** The create/edit form at /registration-flows/create and /registration-flows/:id/edit. */
export class FlowForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: 'Name' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get client() { return this.page.getByRole('combobox', { name: 'Client' }) }
  get verification() { return this.page.getByRole('switch', { name: 'Require email verification' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Registration Flow' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Registration Flow' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  field(label: 'Email' | 'Full name' | 'Phone') {
    return this.page.getByRole('checkbox', { name: label, exact: true })
  }

  role(name: string) {
    return this.page.getByRole('checkbox', { name: new RegExp(`^${name}(\\s|$)`) })
  }

  /** The inline error under the field whose control is `field`. */
  error(field: 'Name' | 'Description' | 'Client' | 'Status') {
    const control = field === 'Client' || field === 'Status' ? this.page.getByRole('combobox', { name: field }) : this.page.getByRole('textbox', { name: field })
    return this.page.getByRole('group').filter({ has: control }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/registration-flows/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(flowId: string): Promise<void> {
    await this.page.goto(`/registration-flows/${flowId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  /** Picks a client in the searchable select (the list is paged, so the name is searched for). */
  async chooseClient(name: string): Promise<void> {
    await this.client.click()
    await this.page.getByRole('dialog').getByRole('combobox').fill(name)
    await this.page.getByRole('option', { name, exact: true }).click()
    await expect(this.client).toHaveText(name)
  }
}

/** The Registration Flows tab narrowed to one flow by search. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/registration-flows?search=${encodeURIComponent(name)}`)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

export async function openDetails(page: Page, flow: { id: string; name: string }, tab?: 'roles'): Promise<void> {
  await page.goto(`/registration-flows/${flow.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: flow.name })).toBeVisible()
}

/** A user who holds a custom role: flows can only carry roles their author holds. */
export async function roleHolder(operator: Operator, label = 'qa-flowrole') {
  const role = await operator.role([], label)
  const user = await operator.readyUser({ label: 'qa-holder', totp: true, roleIds: [await operator.superAdminRole(), role.id] })
  return { role, user }
}

export function dialogOf(page: Page, name: string | RegExp): Locator {
  return page.getByRole('dialog', { name })
}
