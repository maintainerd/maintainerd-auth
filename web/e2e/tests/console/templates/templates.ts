import { expect, type Locator, type Page } from '@playwright/test'
import { withAnyLock } from '../../../lib/qa/locks'
import type { Operator } from '../../../lib/qa/operator'

// Page and seeding helpers of the console Email and SMS templates lane
// (docs/qa/README.md: an area's helpers live in its folder).

/** Options every page scan shares (the top bar's contrast, UIX-215, is fixed, so nothing is left out). */
export const HEADER_KBD = {}

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export interface Kind {
  key: 'email' | 'sms'
  /** "Email Template" / "SMS Template" as the dialogs and menus say it. */
  label: string
  tab: string
  api: string
  idKey: string
  permission: string
  /** The form's text fields: label, API key, and a short valid value. */
  fields: { label: string; key: string; textarea: boolean; required: string }[]
  updated: string
  activated: string
  deactivated: string
  /** The body field the server refuses to save empty (it is the last form field for SMS, the HTML body for email). */
  serverRequired: { label: string; key: string }
  /** A template no test writes: read-only cases use it, so a concurrent edit cannot change what they see. */
  reader: string
  /** Templates the writing cases take turns on; each is restored after the test. */
  pool: string[]
}

export const EMAIL: Kind = {
  key: 'email',
  label: 'Email Template',
  tab: 'email-templates',
  api: '/api/v1/email_templates',
  idKey: 'email_template_id',
  permission: 'email-template',
  fields: [
    { label: 'Subject', key: 'subject', textarea: false, required: 'Subject is required' },
    { label: 'HTML Content', key: 'body_html', textarea: true, required: 'HTML content is required' },
    { label: 'Plain Text Content', key: 'body_plain', textarea: true, required: 'Plain text content is required' },
  ],
  serverRequired: { label: 'HTML Content', key: 'body_html' },
  updated: 'Email template updated successfully',
  activated: 'Email template activated successfully',
  deactivated: 'Email template deactivated successfully',
  // Not sent by any flow another lane drives (invite, reset, verification, MFA).
  reader: 'user:mfa:enroll',
  // Nor one that must keep its link or code (UIX-362).
  pool: ['user:device:approved', 'user:account:deletion', 'user:security:notice', 'user:email:changed'],
}

export const SMS: Kind = {
  key: 'sms',
  label: 'SMS Template',
  tab: 'sms-templates',
  api: '/api/v1/sms_templates',
  idKey: 'sms_template_id',
  permission: 'sms-template',
  fields: [
    { label: 'Description', key: 'description', textarea: false, required: 'Description is required' },
    { label: 'Message', key: 'message', textarea: true, required: 'Message is required' },
  ],
  serverRequired: { label: 'Message', key: 'message' },
  updated: 'SMS template updated successfully',
  activated: 'SMS template activated successfully',
  deactivated: 'SMS template deactivated successfully',
  reader: 'sms:login:otp',
  pool: ['sms:mfa:enroll', 'sms:mfa:stepup'],
}

export interface TemplateRow {
  name: string
  status: string
  [key: string]: string
}

export const idOf = (kind: Kind, t: Record<string, string>) => t[kind.idKey]

/** One template by name, as the API reports it (the list omits the bodies). */
export async function getTemplate(operator: Operator, kind: Kind, name: string): Promise<TemplateRow & Record<string, string>> {
  const found = await operator.api<{ rows: Record<string, string>[] }>('GET', `${kind.api}?page=1&limit=50&name=${encodeURIComponent(name)}`)
  const row = found.rows.find((r) => r.name === name)
  if (!row) throw new Error(`no ${kind.key} template named ${name}`)
  return operator.api(`GET`, `${kind.api}/${idOf(kind, row)}`)
}

// --- one writer per template -------------------------------------------------
// Every spec file runs in its own worker and a tenant has one template per
// name, so two tests writing the same template would overwrite each other:
// a test takes the first free template of the pool (lib/qa/locks).

/**
 * Runs `fn` with exclusive use of a free template of the kind's pool and puts
 * the template back as it was afterwards, whatever `fn` did.
 */
export async function withTemplate<T>(
  operator: Operator,
  kind: Kind,
  fn: (template: TemplateRow & Record<string, string>) => Promise<T>,
): Promise<T> {
  return withAnyLock(
    kind.pool.map((name) => `${kind.key}-${name}`),
    async (lock) => {
      const original = await getTemplate(operator, kind, lock.slice(kind.key.length + 1))
      try {
        return await fn(original)
      } finally {
        const body: Record<string, string> = { status: original.status }
        for (const f of kind.fields) body[f.key] = original[f.key]
        await operator.api('PUT', `${kind.api}/${idOf(kind, original)}`, body)
      }
    },
  )
}

// --- pages -------------------------------------------------------------------

export class TemplateForm {
  constructor(
    private readonly page: Page,
    readonly kind: Kind,
  ) {}

  field(label: string): Locator {
    return this.page.getByRole('textbox', { name: label })
  }
  get name() { return this.page.getByRole('textbox', { name: 'Name' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Template' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under a field. */
  error(label: string): Locator {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: label }) }).getByRole('alert')
  }

  async open(id: string): Promise<void> {
    await this.page.goto(`/branding/${this.kind.tab}/${id}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  /** Fills a text field in one step; the body fields are large. */
  async set(label: string, value: string): Promise<void> {
    await this.field(label).fill(value)
  }
}

/** The listing narrowed to one template by the URL's search. */
export async function openListingFor(page: Page, kind: Kind, name: string) {
  await page.goto(`/branding?tab=${kind.tab}&search=${encodeURIComponent(name)}`)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

export async function rowAction(page: Page, kind: Kind, name: string, item: string): Promise<void> {
  const row = await openListingFor(page, kind, name)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

export async function headerAction(page: Page, item: string): Promise<void> {
  await page.getByRole('button', { name: 'Open actions' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

export async function openDetails(page: Page, kind: Kind, name: string, id: string): Promise<void> {
  await page.goto(`/branding/${kind.tab}/${id}`)
  await expect(page.getByRole('heading', { name })).toBeVisible()
}
