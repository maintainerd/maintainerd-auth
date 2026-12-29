import { expect, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers and seeding owned by the console Audit logs lane (docs/qa/README.md:
// an area's helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const AUDIT_API = '/api/v1/management-audit-log'
export const AUDIT_URL = '/monitoring?tab=audit'
export const NO_ACCESS = "You don't have access"

export interface AuditEntry {
  uuid: string
  action: string
  resource_type: string
  resource_id: string
  outcome: 'success' | 'failure' | 'partial'
  ip_address?: string
  created_at: string
  actor_user_name?: string
  actor_client_name?: string
  changes?: string
  error_message?: string
  trace_id?: string
}

export interface AuditPage {
  rows: AuditEntry[]
  total: number
  page: number
  limit: number
  total_pages: number
}

export async function auditList(operator: Operator, query: Record<string, string | number> = {}): Promise<AuditPage> {
  const q = new URLSearchParams({ page: '1', limit: '100', sort_by: 'created_at', sort_order: 'desc', ...Object.fromEntries(Object.entries(query).map(([k, v]) => [k, String(v)])) })
  return operator.api<AuditPage>('GET', `${AUDIT_API}?${q}`)
}

/**
 * The audit rows of one resource, newest first. The log is shared by every
 * spec that writes, so the rows are found by resource id among the newest 100
 * of the resource type; polls briefly because a row is written after the
 * response that caused it.
 */
export async function entriesFor(operator: Operator, resourceType: string, resourceId: string, atLeast = 1): Promise<AuditEntry[]> {
  let found: AuditEntry[] = []
  await expect
    .poll(
      async () => {
        found = (await auditList(operator, { resource_type: resourceType })).rows.filter((r) => r.resource_id === resourceId)
        return found.length
      },
      { message: `audit rows of ${resourceType} ${resourceId}`, timeout: 15_000 },
    )
    .toBeGreaterThanOrEqual(atLeast)
  return found
}

export function changesOf(entry: AuditEntry): { before?: Record<string, unknown>; after?: Record<string, unknown> } {
  return entry.changes ? (JSON.parse(entry.changes) as { before?: Record<string, unknown>; after?: Record<string, unknown> }) : {}
}

/** The Audit Log tab of Monitoring, with the list state in the URL. */
export async function openAudit(page: Page, query = ''): Promise<void> {
  await page.goto(`${AUDIT_URL}${query ? `&${query}` : ''}`)
  await expect(page.getByRole('tab', { name: 'Audit Log' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('textbox', { name: /Search audit entries/ })).toBeVisible()
}

/** Seeds `n` roles so the audit log holds at least `n` role.create rows. */
export async function seedAuditPadding(operator: Operator, n: number): Promise<void> {
  for (let i = 0; i < n; i++) await operator.role([], 'qa-pad')
}

/** From the panel beside the list to the page of the entry. */
export async function openWholeEntry(page: Page, title: string): Promise<void> {
  const panel = page.getByRole('dialog', { name: title })
  await expect(panel).toBeVisible()
  await panel.getByRole('link', { name: 'Open full entry' }).click()
  await expect(page).toHaveURL(/\/audit-log\/[0-9a-f-]{36}$/)
  await expect(page.getByRole('heading', { name: title })).toBeVisible()
}
