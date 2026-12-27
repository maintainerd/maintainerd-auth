import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import { withLock } from '../../../lib/qa/locks'
import type { Operator } from '../../../lib/qa/operator'

// Page and seeding helpers of the console Messaging lane (docs/qa/README.md:
// an area's helpers live in its folder). The email and SMS configs are single
// rows per tenant, so every test that writes one holds a lock and puts the row
// back afterwards.

/** Options every page scan shares (the top bar's contrast, UIX-215, is fixed, so nothing is left out). */
export const HEADER_KBD = {}

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

/** A secret no real credential looks like, unique per call, for "never shown again" scans. */
export const secretValue = (label: string) => `qa-${label}-${randomBytes(6).toString('hex')}`

export interface EmailConfig {
  email_config_id: string
  provider: string
  host: string
  port: number
  username: string
  from_address: string
  from_name: string
  reply_to: string
  encryption: string
  logo_url: string
}

export interface SmsConfig {
  sms_config_id: string
  provider: string
  account_sid: string
  from_number: string
  sender_id: string
  region: string
  daily_send_limit: number
  allowed_providers: string[]
}

export const EMAIL_API = '/api/v1/email-config'
export const SMS_API = '/api/v1/sms-config'

/** The body that puts `c` back (the API cannot unset a From address, so a never-configured row gets a placeholder one). */
export const emailBody = (c: EmailConfig) => ({
  provider: 'smtp',
  host: c.host,
  port: c.port,
  username: c.username,
  from_address: c.from_address || 'qa-restore@e2e.test',
  from_name: c.from_name,
  reply_to: c.reply_to,
  encryption: c.encryption,
  logo_url: c.logo_url,
})

/** Holds the email-config lock, runs `fn` with the row as it was, and puts it back. */
export function withEmailConfig<T>(operator: Operator, fn: (original: EmailConfig) => Promise<T>): Promise<T> {
  return withLock('email-config', async () => {
    const original = await operator.api<EmailConfig>('GET', EMAIL_API)
    try {
      return await fn(original)
    } finally {
      await operator.api('PUT', EMAIL_API, emailBody(original))
    }
  })
}

/** A complete Twilio configuration: an incomplete one is refused (PLT-065). */
export const twilioBody = () => ({ provider: 'twilio', account_sid: 'ACqa', auth_token: secretValue('sms'), from_number: '+12025550100', daily_send_limit: 1000 })

/** Holds the sms-config lock and runs `fn` on a complete Twilio row, which is also what it leaves behind. */
export function withSmsConfig<T>(operator: Operator, fn: (original: SmsConfig) => Promise<T>): Promise<T> {
  return withLock('sms-config', async () => {
    await operator.api('PUT', SMS_API, twilioBody())
    try {
      return await fn(await operator.api<SmsConfig>('GET', SMS_API))
    } finally {
      await operator.api('PUT', SMS_API, twilioBody())
    }
  })
}

/** What GET answers for a tenant that never saved a config (the empty state's input). */
export const NO_EMAIL_CONFIG: EmailConfig = {
  email_config_id: '00000000-0000-0000-0000-000000000000',
  provider: 'smtp',
  host: '',
  port: 0,
  username: '',
  from_address: '',
  from_name: '',
  reply_to: '',
  encryption: '',
  logo_url: '',
}

export const NO_SMS_CONFIG: SmsConfig = {
  sms_config_id: '00000000-0000-0000-0000-000000000000',
  provider: '',
  account_sid: '',
  from_number: '',
  sender_id: '',
  region: '',
  daily_send_limit: 1000,
  allowed_providers: ['twilio', 'sns', 'vonage', 'log'],
}

/** Answers GET `url` with `data` as the API's envelope does, for the empty states. */
export async function stubGet(page: Page, url: string, data: unknown): Promise<void> {
  await page.route(`**${url}`, (route) =>
    route.request().method() === 'GET' ? route.fulfill({ status: 200, json: { success: true, data, message: 'ok' } }) : route.fallback(),
  )
}

/** The configure pages share their layout; `field` finds a control by its label. */
export class ConfigForm {
  constructor(
    private readonly page: Page,
    readonly kind: 'email' | 'sms',
  ) {}

  /** A label, with the required marker (" *") that some fields only carry while they are required. */
  private named(label: string): RegExp {
    const base = label.replace(/ \*$/, '').replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    return new RegExp(`^${base}( [*])?$`)
  }
  text(label: string): Locator { return this.page.getByRole('textbox', { name: this.named(label) }) }
  number(label: string): Locator { return this.page.getByRole('spinbutton', { name: this.named(label) }) }
  select(label: string): Locator { return this.page.getByRole('combobox', { name: label }) }
  /** A text or number control by its label. */
  control(label: string): Locator { return this.text(label).or(this.number(label)) }
  /** The inline error of a select (a combobox, which `error` does not look for). */
  selectError(label: string): Locator {
    return this.page.getByRole('group').filter({ has: this.select(label) }).getByRole('alert')
  }
  get save() { return this.page.getByRole('button', { name: 'Save Changes' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under a field (found by the textbox or spinbutton inside the group). */
  error(label: string): Locator {
    return this.page
      .getByRole('group')
      .filter({ has: this.control(label) })
      .getByRole('alert')
  }

  async open(): Promise<void> {
    await this.page.goto(`/messaging/${this.kind}/configure`)
    await expect(this.cancel).toBeVisible()
    await expect(this.page.getByText('Loading')).toHaveCount(0)
  }

  async choose(select: Locator, option: string): Promise<void> {
    await select.click()
    await this.page.getByRole('option', { name: option, exact: true }).click()
    await expect(select).toHaveText(option)
  }
}

/** The delivery tab's text, for "the secret is not on the page" checks. */
export async function pageText(page: Page): Promise<string> {
  return page.evaluate(() => document.body.innerText + Array.from(document.querySelectorAll('input')).map((i) => i.value).join(' '))
}
