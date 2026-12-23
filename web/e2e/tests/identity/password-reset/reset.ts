import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import { hasLink, linkIn, mailbox, type Mailbox } from '../../../lib/qa/mail'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { IDENTITY_API } from '../../../lib/stack'

// Page helpers owned by the identity Password-reset lane.

export const FORGOT = { method: 'POST', path: '/api/v1/forgot-password' } as const
export const RESET = { method: 'POST', path: '/api/v1/reset-password' } as const

/** A password the default policy accepts, different from every seeded one. */
export const FRESH_PASSWORD = 'Rv7#kLm9!qZx2Wp4'

export class ForgotForm {
  constructor(private readonly page: Page) {}

  get email() { return this.page.getByRole('textbox', { name: /^Email/ }) }
  get submit() { return this.page.getByRole('button', { name: /Send reset instructions|Sending/ }) }
  get heading() { return this.page.getByRole('heading', { name: 'Forgot your password?' }) }
  get sent() { return this.page.getByRole('heading', { name: 'Check your email' }) }
  get alert() { return this.page.getByRole('alert') }

  async open(base = '', query = ''): Promise<void> {
    await this.page.goto(`${base}/forgot-password${query}`)
    await expect(this.heading).toBeVisible()
    await expect(this.submit).toBeEnabled()
  }

  fieldError(): Locator {
    return this.page.getByRole('group').filter({ has: this.email }).getByRole('alert')
  }
}

export class ResetForm {
  constructor(private readonly page: Page) {}

  get password() { return this.page.getByRole('textbox', { name: /^New password/ }) }
  get confirm() { return this.page.getByRole('textbox', { name: /^Confirm password/ }) }
  get submit() { return this.page.getByRole('button', { name: /Reset password|Resetting/ }) }
  get heading() { return this.page.getByRole('heading', { name: 'Reset your password' }) }
  get done() { return this.page.getByRole('heading', { name: 'Password reset' }) }
  get invalid() { return this.page.getByRole('heading', { name: 'Invalid reset link' }) }

  async open(link: string): Promise<void> {
    await this.page.goto(link)
    await expect(this.heading).toBeVisible()
  }

  async fill(password: string, confirm = password): Promise<void> {
    await this.password.fill(password)
    await this.confirm.fill(confirm)
  }

  error(field: 'password' | 'confirm'): Locator {
    const box = field === 'password' ? this.password : this.confirm
    return this.page.getByRole('group').filter({ has: box }).getByRole('alert')
  }
}

/** Asks for a reset through the public API and returns the link from the user's mailbox. */
export async function requestResetLink(email: string, clientId: string, via?: () => Promise<{ post: (url: string, opts: { data: unknown }) => Promise<{ status(): number }> }>): Promise<string> {
  const box: Mailbox = mailbox(email)
  const ctx = via ? await via() : await apiFromRandomIp(IDENTITY_API)
  const res = await ctx.post(`/api/v1/forgot-password?client_id=${clientId}`, { data: { email } })
  expect(res.status()).toBe(200)
  return linkIn(await box.next(hasLink('/reset-password')), '/reset-password')
}

/** A password of exactly `length` code points that passes the default policy (random, so the strength check passes). */
export function passwordOfLength(length: number): string {
  const body = randomBytes(length).toString('base64url').slice(0, length - 2)
  return `${body}A1`.slice(0, length)
}
