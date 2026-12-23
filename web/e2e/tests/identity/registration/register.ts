import { expect, type Locator, type Page } from '@playwright/test'
import { call } from '../../../lib/stack'
import { rpClient } from '../../../lib/qa/hosted'
import { uniqueName, type Operator } from '../../../lib/qa/operator'
import { codeIn, hasCode, mailbox } from '../../../lib/qa/mail'
import type { LiveTenant } from '../../../lib/qa/hosted'

// Page helpers owned by the identity Registration lane.

export const REGISTER = { method: 'POST', path: '/api/v1/register' } as const
export const VERIFY = { method: 'POST', path: '/api/v1/email-verification/verify' } as const

/** A password the default tenant policy accepts (12+ characters, hard to guess). */
export const SIGNUP_PASSWORD = 'Zq9!vLm2#xKp4wRt'

/** The sign-up form at /register. */
export class RegisterForm {
  constructor(private readonly page: Page) {}

  get fullName() { return this.page.getByRole('textbox', { name: /^Full name/ }) }
  get phone() { return this.page.getByRole('textbox', { name: /^Phone/ }) }
  get email() { return this.page.getByRole('textbox', { name: /^Email/ }) }
  get password() { return this.page.getByRole('textbox', { name: /^Password/ }) }
  get confirm() { return this.page.getByRole('textbox', { name: /^Confirm password/ }) }
  get terms() { return this.page.getByRole('checkbox', { name: /Terms of Service/ }) }
  get submit() { return this.page.getByRole('button', { name: /Create account|Creating account/ }) }
  get alert() { return this.page.getByRole('alert') }
  get heading() { return this.page.getByRole('heading', { name: 'Create your account' }) }

  async open(base = '', query = ''): Promise<void> {
    await this.page.goto(`${base}/register${query}`)
    await expect(this.heading).toBeVisible()
    await expect(this.submit).toBeEnabled()
  }

  async fill(values: { email?: string; password?: string; confirm?: string; terms?: boolean; fullName?: string; phone?: string }): Promise<void> {
    if (values.fullName !== undefined) await this.fullName.fill(values.fullName)
    if (values.phone !== undefined) await this.phone.fill(values.phone)
    if (values.email !== undefined) await this.email.fill(values.email)
    if (values.password !== undefined) await this.password.fill(values.password)
    if (values.confirm !== undefined) await this.confirm.fill(values.confirm)
    if (values.terms !== undefined) await this.terms.setChecked(values.terms)
  }

  /** The inline error under the field with this label. */
  error(label: 'Full name' | 'Phone' | 'Email' | 'Password' | 'Confirm password'): Locator {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: new RegExp(`^${label}`) }) }).getByRole('alert')
  }
}

/** Signs up through the public API (the browser form cannot: AUN-023) and returns the emailed code. */
export async function signUpByApi(tenant: LiveTenant, username: string, password = SIGNUP_PASSWORD): Promise<{ email: string; code: string }> {
  const email = `${username}@e2e.test`
  const box = mailbox(email)
  await call(await tenant.newApi(), 'POST', `/api/v1/register?client_id=${tenant.clientId}`, { body: { username, email, password } })
  return { email, code: codeIn(await box.next(hasCode)) }
}

/**
 * A registration flow that asks for `fields`, as a sign-up link names it. The
 * flow is created for real (in the system tenant, the only one an operator can
 * write flows for), but the system tenant keeps sign-up closed and its context
 * endpoint panics (AUN-024), so the form is opened on a tenant that has sign-up
 * open and the context answer is stubbed in the shape the endpoint documents.
 * Only the form's own checks are asserted with it; the server is not asked to
 * enforce the flow.
 */
export async function stubFlowContext(page: Page, operator: Operator, fields: string[]): Promise<{ flow: string; clientId: string }> {
  const client = await rpClient(operator, { label: 'qa-flow' })
  const clients = await operator.api<{ rows: { client_id: string }[] }>('GET', `/api/v1/clients?page=1&limit=5&identifier=${client}`)
  const flow = uniqueName('qa-flow')
  await operator.api('POST', '/api/v1/registration_flows', { name: flow, description: 'QA', status: 'active', client_id: clients.rows[0].client_id, required_fields: fields })
  const body = JSON.stringify({ success: true, data: { registration_flow: flow, required_fields: fields, verification_required: true }, message: 'Registration context retrieved' })
  await page.route('**/api/v1/registration_context?*', (route) => route.fulfill({ status: 200, contentType: 'application/json', body }))
  return { flow, clientId: client }
}
