import { randomBytes } from 'node:crypto'
import { expect, type Locator, type Page } from '@playwright/test'
import { test as base } from '../../../lib/qa/fixtures'
import type { Operator } from '../../../lib/qa/operator'

// Page and seeding helpers of the console Webhooks lane (docs/qa/README.md: an
// area's helpers live in its folder). A tenant holds at most 50 endpoints, so
// every endpoint a test creates is deleted when the test ends.

/** Options every page scan shares (the top bar's contrast, UIX-215, is fixed, so nothing is left out). */
export const HEADER_KBD = {}

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again|Failed to/i

export const API = '/api/v1/webhook-endpoints'
export const MISSING = '11111111-2222-4333-8444-555555555555'

/** A public-looking HTTPS URL no other test uses. */
export const uniqueUrl = (label = 'hook') => `https://hooks.qa.example/${label}-${randomBytes(6).toString('hex')}`

export interface Webhook {
  webhook_endpoint_id: string
  url: string
  signing_secret?: string
  subscribe_all: boolean
  max_retries: number
  timeout_seconds: number
  status: 'active' | 'inactive'
  description: string
  last_triggered_at: string | null
}

export interface Seeded {
  id: string
  url: string
  secret: string
}

export interface Hooks {
  /** Creates an endpoint through the API; it is deleted when the test ends. */
  seed: (opts?: Partial<{ url: string; status: 'active' | 'inactive'; description: string; subscribe_all: boolean; max_retries: number; timeout_seconds: number }>) => Promise<Seeded>
  /** Registers an endpoint the UI created, for the same clean-up. */
  track: (id: string) => void
}

export const test = base.extend<{ hooks: Hooks }>({
  hooks: async ({ operator }, use) => {
    const ids: string[] = []
    await use({
      seed: async (opts = {}) => {
        const url = opts.url ?? uniqueUrl()
        const created = await operator.api<Webhook>('POST', API, {
          url,
          status: 'active',
          max_retries: 3,
          timeout_seconds: 30,
          subscribe_all: true,
          description: '',
          ...opts,
        })
        ids.push(created.webhook_endpoint_id)
        return { id: created.webhook_endpoint_id, url, secret: created.signing_secret ?? '' }
      },
      track: (id) => ids.push(id),
    })
    for (const id of ids) await operator.raw('DELETE', `${API}/${id}`).catch(() => undefined)
  },
})

export async function getWebhook(operator: Operator, id: string): Promise<Webhook> {
  return operator.api<Webhook>('GET', `${API}/${id}`)
}

/** Finds endpoints by their URL (the list filters on `url`). */
export async function findByUrl(operator: Operator, url: string): Promise<Webhook[]> {
  const res = await operator.api<{ rows: Webhook[] }>('GET', `${API}?page=1&limit=50&url=${encodeURIComponent(url)}`)
  return res.rows.filter((w) => w.url === url)
}

/** The create and edit form at /webhooks/create and /webhooks/:id/edit. */
export class WebhookForm {
  constructor(private readonly page: Page) {}

  get url() { return this.page.getByRole('textbox', { name: 'Payload URL' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get subscribeAll() { return this.page.getByRole('switch', { name: 'Subscribe to all events' }) }
  get maxRetries() { return this.page.getByRole('spinbutton', { name: 'Max retries' }) }
  get timeout() { return this.page.getByRole('spinbutton', { name: 'Timeout (seconds)' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get rotate() { return this.page.getByRole('switch', { name: 'Rotate signing secret' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Webhook' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Webhook' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under a field (the group holding `control`). */
  error(control: Locator): Locator {
    return this.page.getByRole('group').filter({ has: control }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/webhooks/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(id: string): Promise<void> {
    await this.page.goto(`/webhooks/${id}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.url).not.toHaveValue('')
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }
}

/** The one-time secret page shown after a create or a rotation. */
export function secretPanel(page: Page) {
  return {
    heading: page.getByRole('heading', { name: /signing secret/i, level: 1 }),
    copy: page.getByRole('button', { name: 'Copy' }),
    done: page.getByRole('button', { name: /I've saved it/ }),
    /** The shown secret: the monospace block under the heading. */
    value: page.locator('code').first(),
  }
}

export async function openListingFor(page: Page, url: string) {
  await page.goto(`/events?tab=webhooks&search=${encodeURIComponent(url)}`)
  const row = page.getByRole('row').filter({ hasText: url })
  await expect(row).toHaveCount(1)
  return row
}

export async function rowAction(page: Page, url: string, item: string): Promise<void> {
  const row = await openListingFor(page, url)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

export async function headerAction(page: Page, item: string): Promise<void> {
  await page.getByRole('button', { name: 'Open actions' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

export async function openDetails(page: Page, hook: { id: string; url: string }, tab?: 'events' | 'deliveries'): Promise<void> {
  await page.goto(`/webhooks/${hook.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByRole('heading', { name: hook.url })).toBeVisible()
}

/** The URL a type-to-confirm dialog asks for. */
export async function typeConfirmName(dialog: Locator): Promise<void> {
  const prompt = (await dialog.getByRole('textbox').evaluate((el: HTMLInputElement) => el.labels?.[0]?.textContent ?? '')).trim()
  const name = /^Type (.+) to confirm$/.exec(prompt)?.[1]
  if (!name) throw new Error(`unexpected confirm prompt: ${prompt}`)
  await dialog.getByRole('textbox').fill(name)
}
