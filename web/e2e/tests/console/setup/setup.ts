import { expect, type Locator, type Page, type Request } from '@playwright/test'
import { SETUP_TOKEN } from '../../../lib/stack'

// Page helpers owned by the console Setup lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).
//
// The stack is set up by global-setup before any spec runs, so the wizard's
// pages redirect away from a set-up instance. The wizard is therefore driven
// against a stubbed GET /setup/status that reports the step under test, and
// every write it sends is answered by a stub or checked on the wire; the
// server's own setup rules are checked with crafted requests that a set-up
// instance still validates (and refuses to act on).

export const WRONG_TOKEN = 'not-the-setup-token'
export { SETUP_TOKEN }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const

export interface StubStatus {
  is_tenant_setup: boolean
  is_admin_setup?: boolean
  setup_token_required?: boolean
}

/** Makes GET /setup/status report an instance at the given step. */
export async function stubStatus(page: Page, status: StubStatus): Promise<void> {
  await page.route('**/api/v1/setup/status', (route) =>
    route.fulfill({
      status: 200,
      json: {
        success: true,
        message: 'Setup status retrieved successfully',
        data: {
          is_tenant_setup: status.is_tenant_setup,
          is_admin_setup: status.is_admin_setup ?? false,
          is_profile_setup: false,
          is_setup_complete: false,
          controlled: false,
          setup_token_required: status.setup_token_required ?? true,
        },
      },
    }),
  )
}

export const CREATE_TENANT = { method: 'POST', path: '/api/v1/setup/create_tenant' } as const
export const CREATE_ADMIN = { method: 'POST', path: '/api/v1/setup/create_admin' } as const
export const COMPLETE = { method: 'POST', path: '/api/v1/setup/complete' } as const
export const ANY_SETUP_WRITE = { method: 'POST', path: /^\/api\/v1\/setup\/(create_tenant|create_admin|complete|register-control-service)$/ } as const

/** The first-run tenant form at /setup/tenant. */
export class TenantStep {
  constructor(private readonly page: Page) {}

  get token() { return this.page.getByLabel(/^Setup token/) }
  get name() { return this.page.getByRole('textbox', { name: /^Tenant name/ }) }
  get displayName() { return this.page.getByRole('textbox', { name: /^Display name/ }) }
  get submit() { return this.page.getByRole('button', { name: /^Create tenant|^Creating tenant/ }) }

  async open(): Promise<void> {
    await stubStatus(this.page, { is_tenant_setup: false })
    await this.page.goto('/setup/tenant')
    await expect(this.page.getByRole('heading', { name: 'Create your tenant' })).toBeVisible()
  }

  error(field: Locator): Locator {
    return this.page.getByRole('group').filter({ has: field }).getByRole('alert')
  }

  async fill(values: { token?: string; name?: string; displayName?: string }): Promise<void> {
    if (values.token !== undefined) await this.token.fill(values.token)
    if (values.name !== undefined) await this.name.fill(values.name)
    if (values.displayName !== undefined) await this.displayName.fill(values.displayName)
  }
}

/** The first-run admin form at /setup/admin. */
export class AdminStep {
  constructor(private readonly page: Page) {}

  get token() { return this.page.getByLabel(/^Setup token/) }
  get email() { return this.page.getByRole('textbox', { name: /^Email/ }) }
  get password() { return this.page.getByLabel(/^Password/) }
  get confirm() { return this.page.getByLabel(/^Confirm password/) }
  get submit() { return this.page.getByRole('button', { name: /^Complete setup|^Creating admin/ }) }

  /** `tokenRequired` false hides the token field, as an instance without SETUP_BOOTSTRAP_TOKEN does. */
  async open(tokenRequired = true): Promise<void> {
    await stubStatus(this.page, { is_tenant_setup: true, setup_token_required: tokenRequired })
    await this.page.goto('/setup/admin')
    await expect(this.page.getByRole('heading', { name: 'Create admin account' })).toBeVisible()
  }

  error(field: Locator): Locator {
    return this.page.getByRole('group').filter({ has: field }).getByRole('alert')
  }

  async fill(values: { token?: string; email?: string; password?: string; confirm?: string }): Promise<void> {
    if (values.token !== undefined) await this.token.fill(values.token)
    if (values.email !== undefined) await this.email.fill(values.email)
    if (values.password !== undefined) await this.password.fill(values.password)
    if (values.confirm !== undefined) await this.confirm.fill(values.confirm)
  }
}

/** The JSON body of a request. */
export const bodyOf = (request: Request) => request.postDataJSON() as Record<string, unknown>
