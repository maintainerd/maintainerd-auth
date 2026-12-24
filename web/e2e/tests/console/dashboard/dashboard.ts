import { expect, type Locator, type Page, type Response } from '@playwright/test'

// Page helpers owned by the console Dashboard lane (docs/qa/README.md: an
// area's helpers live in its folder, so lanes never edit shared files).

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const

export const SUMMARY = '**/api/v1/dashboard/summary'
export const LOCKOUTS = '**/api/v1/auth-events/count*'
export const RECENT = /\/api\/v1\/auth-events\?/
export const MFA_STATUS = '**/api/v1/mfa/status'

export interface Summary {
  users: { total: number; active: number; inactive: number; suspended: number; pending: number }
  services: { total: number; active: number }
  clients: { total: number; active: number }
  identity_providers: { total: number; active: number }
  roles: { total: number; active: number }
  recent_logins_24h: number
  failed_logins_24h: number
}

/** 1234567 → "1,234,567", as the tiles print it. */
export const fmt = (n: number) => n.toLocaleString('en-US')

const isSummary = (r: Response) => new URL(r.url()).pathname === '/api/v1/dashboard/summary'

/**
 * Leaves the page the sign-in landed on. Signing in ends on /dashboard, whose own
 * load is still fetching the summary when the sign-in helper returns; a second
 * load of the same page on top of it races that first one (a duplicate request,
 * or a response whose body is cancelled by the navigation). Once about:blank has
 * committed, nothing of the landing load is left in flight and the session
 * cookies are kept, so the next load is the only one.
 */
export async function leaveLandingPage(page: Page): Promise<void> {
  await page.goto('about:blank')
}

/** Opens /dashboard and returns the summary the page itself received. */
export async function openDashboard(page: Page): Promise<Summary> {
  await leaveLandingPage(page)
  const response = page.waitForResponse(isSummary)
  await page.goto('/dashboard')
  const body = (await (await response).json()) as { data: Summary }
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  return body.data
}

/** Opens the dashboard as a role that cannot read the summary, which the page then never asks for (UIX-258). */
export async function openDashboardWithoutSummary(page: Page): Promise<void> {
  await leaveLandingPage(page)
  await page.goto('/dashboard')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
}

/**
 * The tile with this label. A tile is a card with no role, so it is found as
 * the label's parent block: label, value and detail sit in one container.
 */
export function tile(page: Page, label: string): Locator {
  return page.getByRole('main').getByText(label, { exact: true }).locator('..')
}

/** A stub answer for GET /dashboard/summary. */
export function summaryOf(overrides: Partial<Summary> = {}): { success: true; data: Summary; message: string } {
  return {
    success: true,
    message: 'Dashboard summary retrieved successfully',
    data: {
      users: { total: 1234567, active: 1200000, inactive: 4567, suspended: 30000, pending: 100 },
      services: { total: 3, active: 3 },
      clients: { total: 12, active: 9 },
      identity_providers: { total: 1, active: 1 },
      roles: { total: 4, active: 4 },
      recent_logins_24h: 98765,
      failed_logins_24h: 4321,
      ...overrides,
    },
  }
}
