import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers owned by the console Tenant settings lane (docs/qa/README.md:
// an area's helpers live in its folder, so lanes never edit shared files).

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again/i

export type Panel = 'rate-limit' | 'audit' | 'maintenance'

export const PANELS: Record<Panel, { tab: string; path: string; saved: string; loadFailed: string }> = {
  'rate-limit': { tab: 'Rate Limits', path: '/api/v1/tenant-settings/rate-limit', saved: 'Rate limit config saved successfully', loadFailed: 'Failed to load rate limit configuration.' },
  audit: { tab: 'Audit', path: '/api/v1/tenant-settings/audit', saved: 'Audit config saved successfully', loadFailed: 'Failed to load audit configuration.' },
  maintenance: { tab: 'Maintenance', path: '/api/v1/tenant-settings/maintenance', saved: 'Maintenance config saved successfully', loadFailed: 'Failed to load maintenance configuration.' },
}

export const put = (panel: Panel) => ({ method: 'PUT', path: PANELS[panel].path }) as const

// The configs are the root tenant's own, shared by every spec on the stack, so a
// case only saves values that cannot disturb another test (rate limiting and
// maintenance stay off; audit stays on) and puts the snapshot back after it.
export interface Snapshot {
  rateLimit: Record<string, unknown>
  audit: Record<string, unknown>
  maintenance: Record<string, unknown>
}

const pick = (config: Record<string, unknown>, keys: string[]) => Object.fromEntries(keys.map((k) => [k, config[k]]))

export async function snapshot(operator: Operator): Promise<Snapshot> {
  return {
    rateLimit: await operator.api('GET', PANELS['rate-limit'].path),
    audit: await operator.api('GET', PANELS.audit.path),
    maintenance: await operator.api('GET', PANELS.maintenance.path),
  }
}

export async function restore(operator: Operator, before: Snapshot): Promise<void> {
  await operator.api('PUT', PANELS['rate-limit'].path, pick(before.rateLimit, ['enabled', 'requests_per_window', 'window_duration_seconds', 'per_ip']))
  await operator.api('PUT', PANELS.audit.path, pick(before.audit, ['enabled', 'retention_days', 'pii_masking', 'log_level']))
  await operator.api('PUT', PANELS.maintenance.path, pick(before.maintenance, ['enabled', 'message', 'scheduled_start', 'scheduled_end']))
}

/** The Tenant Settings page with one panel's tab open and loaded. */
export class SettingsPage {
  constructor(private readonly page: Page) {}

  /** Waits for the "saved" toast of `panel` and closes it: a stack of toasts covers Save Changes. */
  async saved(panel: Panel): Promise<void> {
    const toast = this.page.locator('.Toastify__toast').filter({ hasText: PANELS[panel].saved }).first()
    await expect(toast).toBeVisible()
    await toast.click()
    await expect(toast).toBeHidden()
  }

  get save() { return this.page.getByRole('button', { name: 'Save Changes' }) }

  async open(panel: Panel | 'general'): Promise<void> {
    await this.page.goto(panel === 'general' ? '/settings' : `/settings?tab=${panel}`)
    if (panel === 'general') await expect(this.page.getByText('Tenant Members')).toBeVisible()
    else await this.loaded(panel)
  }

  async loaded(panel: Panel): Promise<void> {
    await expect(this.save).toBeEnabled()
    await expect(this.page.getByRole('tab', { name: PANELS[panel].tab })).toHaveAttribute('aria-selected', 'true')
  }

  // Rate limit
  get requests() { return this.page.getByRole('spinbutton', { name: 'Requests per Window' }) }
  get window() { return this.page.getByRole('spinbutton', { name: 'Window Duration (seconds)' }) }
  get perIp() { return this.page.getByRole('switch', { name: 'Per IP' }) }
  // Audit
  get retention() { return this.page.getByRole('spinbutton', { name: 'Retention (days)' }) }
  get logLevel() { return this.page.getByRole('combobox', { name: 'Log Level' }) }
  get piiMasking() { return this.page.getByRole('switch', { name: 'PII Masking' }) }
  // Maintenance
  get message() { return this.page.getByRole('textbox', { name: 'Maintenance Message' }) }
  get start() { return this.page.getByLabel('Scheduled Start') }
  get end() { return this.page.getByLabel('Scheduled End') }
  // Shared
  get enabled() { return this.page.getByRole('switch', { name: 'Enabled' }) }

  /** The inline error under the field with this label. */
  error(label: string): Locator {
    return this.page.getByRole('group').filter({ has: this.page.getByLabel(label) }).getByRole('alert')
  }

  async chooseLogLevel(label: 'Debug' | 'Info' | 'Warn' | 'Critical'): Promise<void> {
    await this.logLevel.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.logLevel).toHaveText(label)
  }
}
