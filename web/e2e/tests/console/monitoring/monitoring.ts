import { randomInt } from 'node:crypto'
import { expect, request, type Page } from '@playwright/test'
import type { CreatedUser, Operator, Tenant } from '../../../lib/qa/operator'
import { clientIp, IDENTITY_API, PASSWORD } from '../../../lib/stack'

// Page helpers and seeding owned by the console Monitoring lane (docs/qa/README.md:
// an area's helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const EVENTS_API = '/api/v1/auth-events'
export const LOGS_URL = '/monitoring?tab=logs'
export const NO_ACCESS = "You don't have access"

export interface AuthEvent {
  auth_event_id: string
  ip_address?: string
  user_agent?: string
  category: 'AUTHN' | 'AUTHZ' | 'SESSION' | 'USER' | 'SYSTEM'
  event_type: string
  severity: 'INFO' | 'WARN' | 'CRITICAL'
  result: 'success' | 'failure'
  description?: string
  error_reason?: string
  trace_id?: string
  metadata?: Record<string, unknown>
  created_at: string
}

export interface EventPage {
  rows: AuthEvent[]
  total?: number
  page: number
  limit: number
  total_pages?: number
  total_is_estimate?: boolean
}

export async function eventList(operator: Operator, query: Record<string, string | number> = {}): Promise<EventPage> {
  const q = new URLSearchParams({ page: '1', limit: '100', ...Object.fromEntries(Object.entries(query).map(([k, v]) => [k, String(v)])) })
  return operator.api<EventPage>('GET', `${EVENTS_API}?${q}`)
}

export const uniqueIp = (): string => clientIp(randomInt(1, 0xffffff))

/** The id of the tenant's identity client (the hosted login's). */
async function identityClient(operator: Operator, tenant?: Tenant): Promise<string> {
  const path = tenant ? `/api/v1/admin/tenants/${tenant.id}/clients` : '/api/v1/clients'
  const clients = await operator.api<{ rows: { identifier: string; name: string }[] }>('GET', `${path}?page=1&limit=50&name=auth-identity`)
  return clients.rows.find((c) => c.name === 'auth-identity')!.identifier
}

/** Sends a login to the hosted login's API from `ip` (a user of the root tenant, or of `tenant`). */
export async function loginFrom(operator: Operator, ip: string, username: string, password: string, tenant?: Tenant): Promise<number> {
  const ctx = await request.newContext({ baseURL: IDENTITY_API, ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': ip } })
  try {
    const res = await ctx.post(`/api/v1/login?client_id=${encodeURIComponent(await identityClient(operator, tenant))}`, { data: { username, password } })
    return res.status()
  } finally {
    await ctx.dispose()
  }
}

/**
 * One failed and one successful sign-in of a fresh user from an address no other
 * spec uses, so the events are found by `ip_address` however busy the log is.
 */
export async function seedSignIns(operator: Operator, seedUser: () => Promise<CreatedUser>): Promise<{ ip: string; user: CreatedUser; failure: AuthEvent; success: AuthEvent }> {
  const ip = uniqueIp()
  const user = await seedUser()
  expect(await loginFrom(operator, ip, user.username, 'Wrong-Passw0rd!-nope')).toBe(401)
  expect(await loginFrom(operator, ip, user.username, PASSWORD)).toBe(200)
  let rows: AuthEvent[] = []
  await expect.poll(async () => (rows = (await eventList(operator, { ip_address: ip })).rows).length, { timeout: 15_000 }).toBeGreaterThanOrEqual(2)
  const failure = rows.find((r) => r.result === 'failure')!
  const success = rows.find((r) => r.result === 'success')!
  return { ip, user, failure, success }
}

/** The Sign-in Logs tab of Monitoring with the list state in the URL. */
export async function openLogs(page: Page, query = ''): Promise<void> {
  await page.goto(`${LOGS_URL}${query ? `&${query}` : ''}`)
  await expect(page.getByRole('tab', { name: 'Sign-in Logs' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('textbox', { name: /Search events/ })).toBeVisible()
}

export async function rowTexts(page: Page): Promise<string[]> {
  const rows = page.getByRole('row').filter({ has: page.getByRole('cell') })
  return rows.evaluateAll((els) => els.map((e) => (e as HTMLElement).innerText.replace(/\s+/g, ' ').trim()))
}

/** The rows once the list has loaded: the loading skeleton's empty rows are not rows, the "No results" row is. */
export async function loadedRows(page: Page): Promise<string[]> {
  let rows: string[] = []
  await expect.poll(async () => (rows = (await rowTexts(page)).filter((t) => t !== '')).length, { message: 'the list has loaded' }).toBeGreaterThan(0)
  return rows
}

/** An event beside the list. */
export const eventPanel = (page: Page) => page.getByRole('dialog').filter({ has: page.getByRole('link', { name: 'Open full entry' }) })

/** From the panel beside the list to the page of the event. */
export async function openWholeEvent(page: Page): Promise<void> {
  await eventPanel(page).getByRole('link', { name: 'Open full entry' }).click()
  await expect(page).toHaveURL(/\/logs\/[0-9a-f-]{36}$/)
}
