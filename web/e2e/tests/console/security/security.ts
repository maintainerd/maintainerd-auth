import { expect, type Locator, type Page } from '@playwright/test'
import { test as base } from '../../../lib/qa/fixtures'
import { withLock } from '../../../lib/qa/locks'
import type { Operator } from '../../../lib/qa/operator'

// Page and seeding helpers of the console Security lane (docs/qa/README.md: an
// area's helpers live in its folder). The seven security settings are single
// rows per tenant and shared by every test running against the stack, so a test
// that writes one holds that setting's lock, changes only a field that cannot
// disturb a sign-in, and puts the row back (`withSetting`).

/** Options every page scan shares (the top bar's contrast, UIX-215, is fixed, so nothing is left out). */
export const HEADER_KBD = {}

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again|Failed to/i

export type SettingId = 'mfa' | 'password' | 'session' | 'token' | 'lockout' | 'registration' | 'threat'

/** A whole-number field: what the form checks (`client`) and what the server enforces (`server`). */
export interface NumberField {
  label: string
  key: string
  client: { min?: number; max?: number }
  server: { min?: number; max?: number }
  /**
   * A value at either limit can be saved on the shared stack without disturbing
   * another spec (a step-up window of one minute, a minimum length of 128, a
   * TOTP period of 90 seconds or a lockout after one attempt would). Only these
   * fields have their limits written; for the others a limit is only refused.
   */
  safe?: boolean
}

export interface Setting {
  id: SettingId
  tab: string
  /** The tab's name and the configure page's heading. */
  tabLabel: string
  configureTitle: string
  api: string
  saved: string
  numbers: NumberField[]
  /** A field a save may change without disturbing any sign-in, and a value other than its default. */
  benign: { label: string; key: string; value: number }
}

const n = (label: string, key: string, client: NumberField['client'], server: NumberField['server'] = client, safe = false): NumberField => ({ label, key, client, server, safe })

export const SETTINGS: Setting[] = [
  {
    id: 'password',
    tab: 'password',
    tabLabel: 'Password Policy',
    configureTitle: 'Configure Password Policy',
    api: '/api/v1/security-settings/password',
    saved: 'Password policy saved successfully',
    numbers: [
      n('Minimum Length *', 'min_length', { min: 1, max: 128 }, { min: 1, max: 128 }),
      n('Maximum Length *', 'max_length', { min: 64, max: 128 }),
      n('Password History Count', 'password_history_count', { min: 0, max: 24 }, { min: 0, max: 24 }, true),
      n('Minimum Strength Score', 'min_strength_score', { min: 0, max: 4 }),
      n('Max Age (days)', 'max_age_days', { min: 0, max: 3650 }, { min: 0, max: 3650 }, true),
      n('Temporary Password Validity (hours)', 'temporary_password_validity_hours', { min: 1, max: 720 }, { min: 1, max: 720 }, true),
    ],
    benign: { label: 'Temporary Password Validity (hours)', key: 'temporary_password_validity_hours', value: 71 },
  },
  {
    id: 'mfa',
    tab: 'mfa',
    tabLabel: 'Multi-Factor Auth',
    configureTitle: 'Configure MFA',
    api: '/api/v1/security-settings/mfa',
    saved: 'MFA configuration saved successfully',
    numbers: [
      n('Period (seconds)', 'totp_period_seconds', { min: 30, max: 90 }),
      n('Trusted Device (days)', 'trusted_device_period_days', { min: 0 }, { min: 0, max: 365 }, true),
      n('Enrollment Grace (days)', 'grace_period_days', { min: 0 }, { min: 0, max: 90 }, true),
      n('Admin Grace (days)', 'admin_grace_period_days', { min: 0 }, { min: 0, max: 90 }, true),
      n('Step-Up TTL (minutes)', 'step_up_ttl_minutes', { min: 1, max: 60 }),
    ],
    benign: { label: 'Trusted Device (days)', key: 'trusted_device_period_days', value: 15 },
  },
  {
    id: 'lockout',
    tab: 'lockout',
    tabLabel: 'Account Lockout',
    configureTitle: 'Configure Account Lockout',
    api: '/api/v1/security-settings/lockout',
    saved: 'Lockout configuration saved successfully',
    numbers: [
      n('Max Failed Attempts', 'max_failed_attempts', { min: 1, max: 100 }),
      n('Lockout Duration (minutes)', 'lockout_duration_minutes', { min: 1 }, { min: 1, max: 525600 }),
      n('Observation Window (minutes)', 'observation_window_minutes', { min: 1 }, { min: 1, max: 525600 }),
      n('Max Lockout Duration (minutes)', 'max_lockout_duration_minutes', { min: 1 }, { min: 1, max: 525600 }),
      n('Progression Reset (hours)', 'progression_reset_hours', { min: 1 }, { min: 1, max: 8760 }, true),
    ],
    benign: { label: 'Progression Reset (hours)', key: 'progression_reset_hours', value: 23 },
  },
  {
    id: 'session',
    tab: 'sessions',
    tabLabel: 'Sessions',
    configureTitle: 'Configure Sessions',
    api: '/api/v1/security-settings/session',
    saved: 'Session settings saved successfully',
    numbers: [
      n('Access Token TTL (minutes)', 'access_token_ttl_minutes', { min: 1, max: 60 }),
      n('Refresh Token TTL (days)', 'refresh_token_ttl_days', { min: 1, max: 365 }),
      n('Idle Timeout (minutes)', 'idle_timeout_minutes', { min: 1 }, { min: 1, max: 525600 }),
      n('Absolute Timeout (hours)', 'absolute_timeout_hours', { min: 1 }, { min: 1, max: 8760 }),
      n('Max Concurrent Sessions', 'max_concurrent_sessions', { min: 0 }, { min: 0, max: 10000 }),
      n('Reuse Grace (seconds)', 'refresh_token_reuse_interval_seconds', { min: 0 }, { min: 0, max: 86400 }, true),
    ],
    benign: { label: 'Reuse Grace (seconds)', key: 'refresh_token_reuse_interval_seconds', value: 11 },
  },
  {
    id: 'token',
    tab: 'tokens',
    tabLabel: 'Tokens',
    configureTitle: 'Configure Tokens',
    api: '/api/v1/security-settings/token',
    saved: 'Token configuration saved successfully',
    numbers: [n('Clock Skew Leeway (seconds)', 'clock_skew_leeway_seconds', { min: 0, max: 300 })],
    benign: { label: 'Clock Skew Leeway (seconds)', key: 'clock_skew_leeway_seconds', value: 31 },
  },
  {
    id: 'registration',
    tab: 'registration',
    tabLabel: 'Registration',
    configureTitle: 'Configure Registration',
    api: '/api/v1/security-settings/registration',
    saved: 'Registration configuration saved successfully',
    numbers: [
      n('Rate Limit (per IP per hour)', 'registration_rate_limit_per_ip_per_hour', { min: 1 }, { min: 1, max: 10000 }),
      n('Verification Token TTL (hours)', 'verification_token_ttl_hours', { min: 1 }, { min: 1, max: 8760 }, true),
      n('Deletion Grace Period (days)', 'account_deletion_grace_days', { min: 0, max: 30 }),
    ],
    benign: { label: 'Verification Token TTL (hours)', key: 'verification_token_ttl_hours', value: 25 },
  },
  {
    id: 'threat',
    tab: 'threat',
    tabLabel: 'Threat Protection',
    configureTitle: 'Configure Threat Protection',
    api: '/api/v1/security-settings/threat',
    saved: 'Attack protection settings saved successfully',
    numbers: [
      n('Step-Up Threshold', 'risk_step_up_threshold', { min: 0, max: 100 }),
      n('Block Threshold', 'risk_block_threshold', { min: 0, max: 100 }),
      n('Velocity Limit (failures/IP/hour)', 'velocity_failures_per_ip_per_hour', { min: 1 }, { min: 1, max: 10000 }),
      n('Distinct Accounts Limit (accounts/IP/hour)', 'distinct_accounts_per_ip_per_hour', { min: 1 }, { min: 1, max: 10000 }),
    ],
    benign: { label: 'Distinct Accounts Limit (accounts/IP/hour)', key: 'distinct_accounts_per_ip_per_hour', value: 11 },
  },
]

/**
 * Answers every PUT of the setting with a canned 200, so a form that wrongly lets
 * a value through (UIX-294) cannot write it to the shared stack. The browser still
 * sends the request, which is what `expectNoWrite` counts.
 */
export async function swallowWrites(page: Page, setting: Setting): Promise<void> {
  await page.route(`**${setting.api}`, (route) =>
    route.request().method() === 'PUT' ? route.fulfill({ status: 200, json: { success: true, data: {}, message: 'swallowed by the spec' } }) : route.fallback(),
  )
}

export const settingById = (id: SettingId) => SETTINGS.find((s) => s.id === id)!

export type Snapshot = Record<string, unknown>

/** Holds the setting's lock, runs `fn` with the row as it was, and PUTs the whole row back afterwards. */
export function withSetting<T>(operator: Operator, setting: Setting, fn: (original: Snapshot) => Promise<T>): Promise<T> {
  return withLock(`security-${setting.id}`, async () => {
    const original = await operator.api<Snapshot>('GET', setting.api)
    try {
      return await fn(original)
    } finally {
      await operator.api('PUT', setting.api, restoreBody(original))
    }
  })
}

/** What GET answers back as a PUT body: the writable fields only. */
function restoreBody(original: Snapshot): Snapshot {
  return Object.fromEntries(Object.entries(original).filter(([key]) => key !== 'created_at' && key !== 'updated_at'))
}

/** The configure page of one setting. */
export class ConfigPage {
  constructor(
    private readonly page: Page,
    readonly setting: Setting,
  ) {}

  number(label: string): Locator { return this.page.getByRole('spinbutton', { name: label, exact: true }) }
  switch(label: string): Locator { return this.page.getByRole('switch', { name: label, exact: true }) }
  get save() { return this.page.getByRole('button', { name: 'Save Changes' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under a number field. */
  error(label: string): Locator {
    return this.page.getByRole('group').filter({ has: this.number(label) }).getByRole('alert')
  }

  async open(): Promise<void> {
    await this.page.goto(`/security/${this.setting.id === 'session' ? 'session' : this.setting.id}/configure`)
    await expect(this.page.getByRole('heading', { name: this.setting.configureTitle })).toBeVisible()
    await expect(this.save).toBeVisible()
    await expect(this.page.getByText('Loading')).toHaveCount(0)
  }

  /** The tab's view page. */
  async openView(): Promise<void> {
    await this.page.goto(`/security?tab=${this.setting.tab}`)
    await expect(this.page.getByRole('tab', { name: this.setting.tabLabel })).toHaveAttribute('aria-selected', 'true')
    await expect(this.page.getByRole('button', { name: 'Configure' })).toBeVisible()
  }

  async choose(select: Locator, option: string): Promise<void> {
    await select.click()
    await this.page.getByRole('option', { name: option, exact: true }).click()
    await expect(select).toHaveText(option)
  }
}

// --- IP rules ----------------------------------------------------------------

export const IP_API = '/api/v1/ip-restriction-rules'

export interface IpRule {
  ip_restriction_rule_id: string
  ip_address: string
  type: 'allow' | 'deny'
  description: string
  status: 'active' | 'inactive'
}

/** A documentation-range (RFC 5737) address no test client uses: a deny rule on it cannot lock anyone out. */
export function docIp(): string {
  return `203.0.113.${1 + Math.floor(Math.random() * 250)}`
}


export interface Rules {
  /** Creates a rule through the API; it is deleted when the test ends. Default: an inactive-safe Deny rule on a unique IPv6 documentation address. */
  seed: (opts?: Partial<{ ip_address: string; type: 'allow' | 'deny'; description: string; status: 'active' | 'inactive' }>) => Promise<IpRule>
  track: (id: string) => void
}

/**
 * A rule may deny or allow every client of the stack, so a test makes only Deny
 * rules on addresses no client uses, or Allow rules that are inactive. The
 * default `type` and `status` of the console's own dialog (Allow, Active) would
 * lock every other test out: the specs always set them.
 */
export const test = base.extend<{ rules: Rules }>({
  rules: async ({ operator }, use) => {
    const ids: string[] = []
    await use({
      seed: async (opts = {}) => {
        const rule = await operator.api<IpRule>('POST', IP_API, {
          ip_address: uniqueIp(),
          type: 'deny',
          description: 'QA seeded rule',
          status: 'active',
          ...opts,
        })
        if (rule.type === 'allow' && rule.status === 'active') throw new Error('refusing to leave an active Allow rule on a shared stack')
        ids.push(rule.ip_restriction_rule_id)
        return rule
      },
      track: (id) => ids.push(id),
    })
    for (const id of ids) await operator.raw('DELETE', `${IP_API}/${id}`).catch(() => undefined)
  },
})

/** A unique address in the IPv6 documentation range (2001:db8::/32). */
export function uniqueIp(): string {
  const bytes = Array.from({ length: 2 }, () => Math.floor(Math.random() * 0xffff).toString(16))
  return `2001:db8:${bytes[0]}:${bytes[1]}::1`
}

/**
 * The rules tab at 50 rows a page. The search box cannot be used to find a rule:
 * it filters on `ip_address`, which the API answers with a 500 (PLT-050), so a
 * spec finds its rule on the page it is on, as the tenant holds few rules.
 */
export async function openRules(page: Page, search?: string): Promise<void> {
  await page.goto(`/security?tab=ip-restrictions&limit=50${search ? `&search=${encodeURIComponent(search)}` : ''}`)
  await expect(page.getByRole('tab', { name: 'IP Restrictions' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('Loading')).toHaveCount(0)
}

/** The rules of the tenant with this address (the filter matches a substring, so the rows are narrowed to the address itself). */
export async function rulesWithAddress(operator: Operator, ip: string): Promise<IpRule[]> {
  const res = await operator.api<{ rows: IpRule[] }>('GET', `${IP_API}?page=1&limit=100&ip_address=${encodeURIComponent(ip)}`)
  return res.rows.filter((r) => r.ip_address === ip || r.ip_address === `${ip}/128` || r.ip_address === `${ip}/32`)
}

export async function ruleRow(page: Page, ip: string) {
  await openRules(page)
  const row = page.getByRole('row').filter({ hasText: ip })
  await expect(row).toHaveCount(1)
  return row
}

export async function ruleAction(page: Page, ip: string, item: string): Promise<void> {
  const row = await ruleRow(page, ip)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

/** The Add/Edit IP rule dialog. */
export class RuleDialog {
  constructor(private readonly page: Page) {}
  get root() { return this.page.getByRole('dialog') }
  // Not rooted at the dialog: `error()` hands these to `filter({ has })`, which looks inside each group.
  get ip() { return this.page.getByRole('textbox', { name: 'IP Address/Range' }) }
  get description() { return this.page.getByRole('textbox', { name: 'Description' }) }
  get type() { return this.page.getByRole('combobox', { name: 'Type' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get submit() { return this.root.getByRole('button', { name: /^(Add Rule|Update)$/ }) }
  get cancel() { return this.root.getByRole('button', { name: 'Cancel' }) }
  /** The inline error under a field: the group of the dialog that holds a control of that name. */
  error(control: Locator) { return this.root.getByRole('group').filter({ has: control }).getByRole('alert') }

  async choose(select: Locator, option: string): Promise<void> {
    await select.click()
    await this.page.getByRole('option', { name: option, exact: true }).click()
    await expect(select).toContainText(option)
  }

  /** Fills a Deny rule: the only kind a spec may save as active. */
  async fillDeny(ip: string, description: string): Promise<void> {
    await this.ip.fill(ip)
    await this.choose(this.type, 'Deny (Blacklist)')
    await this.description.fill(description)
  }
}
