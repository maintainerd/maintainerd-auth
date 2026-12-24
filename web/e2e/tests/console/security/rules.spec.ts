import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import type { Page } from '@playwright/test'
import { ConfigPage, settingById, withSetting, type SettingId } from './security'

// Console › Security › rules the server enforces: some the form checks too,
// some only the server does (docs/qa/README.md, console/security C-SEC-100…).
// Every case holds the setting's lock and restores the row, so a server that
// accepted the bad value (a bug) would not leave it behind.

test.describe.configure({ timeout: 120_000 })

interface Rule {
  n: number
  setting: SettingId
  name: string
  /** The crafted body the server must refuse. */
  body: Record<string, unknown>
  /** The same mistake made on the form; absent when the form cannot make it. */
  form?: (page: ConfigPage) => Promise<void>
  /** Whether the form already refuses it before any request (the rest are gaps). */
  formChecks: boolean
}

const RULES: Rule[] = [
  { n: 1, setting: 'mfa', name: 'Trusted Device above 365 days', body: { trusted_device_period_days: 366 }, form: (p) => p.number('Trusted Device (days)').fill('366'), formChecks: false },
  { n: 2, setting: 'mfa', name: 'Enrollment Grace above 90 days', body: { grace_period_days: 91 }, form: (p) => p.number('Enrollment Grace (days)').fill('91'), formChecks: false },
  { n: 3, setting: 'mfa', name: 'Admin Grace above 90 days', body: { admin_grace_period_days: 91 }, form: (p) => p.number('Admin Grace (days)').fill('91'), formChecks: false },
  { n: 4, setting: 'mfa', name: 'Recovery Codes between 1 and 7', body: { recovery_codes_count: 5 }, formChecks: false },
  { n: 5, setting: 'mfa', name: 'SMS as a method while Allow SMS is off', body: { allowed_methods: ['totp', 'sms'], allow_sms: false }, formChecks: false },
  { n: 6, setting: 'mfa', name: 'a preferred method that is not allowed', body: { allowed_methods: ['totp'], preferred_method: 'webauthn' }, formChecks: false },
  { n: 7, setting: 'session', name: 'SameSite None without Secure cookies', body: { cookie_same_site: 'None', cookie_secure: false }, formChecks: false },
  { n: 8, setting: 'lockout', name: 'Max Lockout Duration shorter than Lockout Duration', body: { lockout_duration_minutes: 30, max_lockout_duration_minutes: 10 }, form: (p) => p.number('Max Lockout Duration (minutes)').fill('1'), formChecks: false },
  { n: 9, setting: 'registration', name: 'Auto-Confirm together with Require Email Verification', body: { auto_confirm_enabled: true, require_email_verification: true }, formChecks: false },
  { n: 10, setting: 'registration', name: 'a domain in both the allowed and the blocked list', body: { allowed_email_domains: ['qa-overlap.example'], blocked_email_domains: ['qa-overlap.example'] }, formChecks: false },
  { n: 11, setting: 'registration', name: 'an email domain that is not a domain', body: { blocked_email_domains: ['not a domain'] }, formChecks: false },
  { n: 12, setting: 'threat', name: 'Step-Up Threshold above Block Threshold', body: { risk_step_up_threshold: 90, risk_block_threshold: 50 }, form: async (p) => { await p.number('Block Threshold').fill('10'); await p.number('Step-Up Threshold').fill('90') }, formChecks: false },
  { n: 13, setting: 'threat', name: 'IP Reputation Check turned on (no provider is configured)', body: { ip_reputation_check_enabled: true }, formChecks: false },
  { n: 14, setting: 'threat', name: 'Block Tor Exit Nodes turned on (no provider is configured)', body: { block_tor_exit_nodes: true }, formChecks: false },
  { n: 15, setting: 'token', name: 'an unknown token claim', body: { additional_id_token_claims: ['bogus'] }, formChecks: false },
  { n: 16, setting: 'token', name: 'an unknown signing algorithm', body: { signing_algorithm: 'HS256' }, formChecks: false },
  { n: 17, setting: 'password', name: 'Minimum Length above Maximum Length', body: { min_length: 100, max_length: 64 }, form: async (p) => { await p.number('Maximum Length *').fill('64'); await p.number('Minimum Length *').fill('100') }, formChecks: true },
  { n: 18, setting: 'password', name: 'an unknown hashing algorithm', body: { hash_algorithm: 'md5' }, formChecks: false },
  { n: 19, setting: 'mfa', name: 'an unknown mode', body: { mode: 'sometimes' }, formChecks: false },
]

for (const rule of RULES) {
  const setting = settingById(rule.setting)
  const id = `C-SEC-${100 + rule.n}`

  test(`${id} D the server refuses ${rule.name}, and the row is unchanged`, async ({ operator }) => {
    await withSetting(operator, setting, async (original) => {
      const res = await operator.raw('PUT', setting.api, rule.body)
      expect(res.status(), `${JSON.stringify(rule.body)} → ${await res.text()}`).toBe(400)
      const after = await operator.api<Record<string, unknown>>('GET', setting.api)
      for (const key of Object.keys(rule.body)) expect(after[key], key).toEqual(original[key])
    })
  })

  if (!rule.form) continue
  const formRule = rule.form

  test(`C-SEC-${150 + rule.n} C the form refuses ${rule.name} on the field before any request`, async ({ page, operator, admin }) => {
    await signInToConsole(page, admin)
    await withSetting(operator, setting, async () => {
      const form = new ConfigPage(page, setting)
      await form.open()
      await formRule(form)
      await expectNoWrite(page, { method: 'PUT', path: setting.api }, () => form.save.click(), () => expect(form.summary).toBeVisible())
    })
  })
}


// The form refuses Max Lockout Duration below Lockout Duration (UIX-288), so the
// 400 the server still gives is reached by sending the form's valid value
// rewritten to the refused one: the console only ever sees the server's answer.
async function sendRefusedMaxLockout(page: Page, refused: number): Promise<void> {
  await page.route('**/security-settings/lockout*', async (route) => {
    const request = route.request()
    if (request.method() !== 'PUT') return route.fallback()
    const body = JSON.parse(request.postData() ?? '{}') as Record<string, unknown>
    await route.continue({ postData: JSON.stringify({ ...body, max_lockout_duration_minutes: refused }) })
  })
}

test.describe('a refusal from the server reaches the person', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SEC-130 G a real 400 (Max Lockout Duration below Lockout Duration): the reason is shown, the form keeps the values and is usable', async ({ page, operator }) => {
    const setting = settingById('lockout')
    await withSetting(operator, setting, async (original) => {
      const form = new ConfigPage(page, setting)
      await form.open()
      const duration = Number(original.lockout_duration_minutes)
      const refused = Math.max(1, duration - 1)
      await form.number('Max Lockout Duration (minutes)').fill(String(duration))
      await sendRefusedMaxLockout(page, refused)
      const res = await expectExactlyOneWrite(page, { method: 'PUT', path: setting.api }, () => form.save.click(), () => expect(toast(page, /lockout|duration|must/i).first()).toBeVisible())
      expect(res.status()).toBe(400)
      await expect(toast(page, setting.saved)).toHaveCount(0)
      await expect(page).toHaveURL(/\/security\/lockout\/configure$/)
      await expect(form.number('Max Lockout Duration (minutes)')).toHaveValue(String(duration))
      await expect(form.save).toBeEnabled()
    })
  })

  test('C-SEC-131 G the 400 is shown on the field it names, not only as a toast', async ({ page, operator }) => {
    const setting = settingById('lockout')
    await withSetting(operator, setting, async (original) => {
      const form = new ConfigPage(page, setting)
      await form.open()
      const duration = Number(original.lockout_duration_minutes)
      await form.number('Max Lockout Duration (minutes)').fill(String(duration))
      await sendRefusedMaxLockout(page, Math.max(1, duration - 1))
      await form.save.click()
      await expect(form.error('Max Lockout Duration (minutes)')).toBeVisible()
    })
  })

  test('C-SEC-132 A a save is a partial patch: a field left out of a PUT keeps its value; a field the setting does not have is refused', async ({ operator }) => {
    const setting = settingById('token')
    await withSetting(operator, setting, async (original) => {
      expect((await operator.raw('PUT', setting.api, { clock_skew_leeway_seconds: 33, not_a_setting: 'x' })).status()).toBe(400)
      expect((await operator.raw('PUT', setting.api, { clock_skew_leeway_seconds: 33 })).status()).toBe(200)
      const after = await operator.api<Record<string, unknown>>('GET', setting.api)
      expect(after.clock_skew_leeway_seconds).toBe(33)
      expect(after.require_pkce).toBe(original.require_pkce)
      expect(after.signing_algorithm).toBe(original.signing_algorithm)
    })
  })

  test('C-SEC-133 A every setting is readable and complete before anything is saved (defaults are served)', async ({ operator }) => {
    for (const id of ['mfa', 'password', 'session', 'token', 'lockout', 'registration', 'threat'] as const) {
      const body = await operator.api<Record<string, unknown>>('GET', settingById(id).api)
      expect(Object.keys(body).length, id).toBeGreaterThan(3)
      expect(Object.values(body).filter((v) => v === null || v === undefined), id).toEqual([])
    }
  })
})
