import { expect, type Locator, type Page } from '@playwright/test'
import { submitPassword } from '../../../lib/test'
import type { SeedUser } from '../../../lib/seed'

// Page helpers owned by the identity Sign-in lane (docs/qa/README.md: an area's
// helpers live in its folder).

export const LOGIN = { method: 'POST', path: '/api/v1/login' } as const

/** The password form at /login. */
export class LoginForm {
  constructor(private readonly page: Page) {}

  get identifier() { return this.page.getByLabel('Email or username') }
  get password() { return this.page.getByRole('textbox', { name: 'Password' }) }
  get submit() { return this.page.getByRole('button', { name: /Sign in|Signing in/ }) }
  get alert() { return this.page.getByRole('alert') }
  get heading() { return this.page.getByRole('heading', { name: 'Welcome back' }) }

  async open(query = ''): Promise<void> {
    await this.page.goto(`/login${query}`)
    await expect(this.heading).toBeVisible()
    await expect(this.submit).toBeEnabled()
  }

  async fill(identifier: string, password: string): Promise<void> {
    await this.identifier.fill(identifier)
    await this.password.fill(password)
  }

  async signIn(user: Pick<SeedUser, 'username' | 'password'>): Promise<void> {
    await submitPassword(this.page, user as SeedUser)
  }

  /** The inline error under the field with this label. */
  fieldError(label: 'Email or username' | 'Password'): Locator {
    return this.page.getByRole('group').filter({ has: this.page.getByLabel(label, { exact: false }) }).getByRole('alert')
  }
}
