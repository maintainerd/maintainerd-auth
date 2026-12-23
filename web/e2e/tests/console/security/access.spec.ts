import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { HEADER_KBD, IP_API, ruleRow, SETTINGS, settingById, test, uniqueIp, withSetting, type IpRule } from './security'

// Console › Security › tabs, permission denied for a lesser role, signing
// keys (docs/qa/README.md, console/security C-SEC-300…). Rotating, retiring or
// compromising a signing key is not exercised: it would stop every other
// spec's tokens from verifying on the shared stack (TOK-021).

test.describe.configure({ timeout: 120_000 })

test.describe('security tabs', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SEC-300 J the selected tab is part of the URL and survives a reload; the default is Password Policy; an unknown tab falls back', async ({ page }) => {
    await page.goto('/security')
    await expect(page.getByRole('tab', { name: 'Password Policy' })).toHaveAttribute('aria-selected', 'true')
    for (const s of SETTINGS) {
      await page.getByRole('tab', { name: s.tabLabel }).click()
      if (s.id !== 'password') await expect(page).toHaveURL(new RegExp(`tab=${s.tab}`))
      await page.reload()
      await expect(page.getByRole('tab', { name: s.tabLabel })).toHaveAttribute('aria-selected', 'true')
    }
    await page.goto('/security?tab=bogus')
    await expect(page.getByRole('tab', { selected: true })).toHaveCount(1)
    await expect(page.getByRole('heading', { name: /not found|something went wrong/i })).toHaveCount(0)
  })

  test('C-SEC-301 A every view tab shows the stored values: what the API holds is what the tab says', async ({ page, operator }) => {
    const password = await operator.api<Record<string, number>>('GET', settingById('password').api)
    await page.goto('/security?tab=password')
    await expect(page.getByRole('tabpanel')).toContainText(`${password.min_length} characters`)
    await expect(page.getByRole('tabpanel')).toContainText(`${password.max_length} characters`)
    const session = await operator.api<Record<string, number>>('GET', settingById('session').api)
    await page.goto('/security?tab=sessions')
    await expect(page.getByRole('tabpanel')).toContainText(String(session.access_token_ttl_minutes))
    const lockout = await operator.api<Record<string, number>>('GET', settingById('lockout').api)
    await page.goto('/security?tab=lockout')
    await expect(page.getByRole('tabpanel')).toContainText(String(lockout.max_failed_attempts))
  })

  test('C-SEC-302 K keyboard only: the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form', async ({ page }) => {
    await page.goto('/security?tab=password')
    await page.getByRole('tab', { name: 'Password Policy' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(page.getByRole('tab', { name: 'Multi-Factor Auth' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('tab', { name: 'Multi-Factor Auth' })).toHaveAttribute('aria-selected', 'true')
    const configure = page.getByRole('button', { name: 'Configure' })
    for (let i = 0; i < 6 && !(await configure.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(configure).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/security\/mfa\/configure$/)
  })

  test('C-SEC-303 A Configure on each tab opens its own form', async ({ page }) => {
    for (const s of SETTINGS) {
      await page.goto(`/security?tab=${s.tab}`)
      await page.getByRole('button', { name: 'Configure' }).click()
      await expect(page.getByRole('heading', { name: s.configureTitle })).toBeVisible()
    }
  })

  test('C-SEC-304 A the Signing Keys tab lists the active key; Mark compromised asks first and Cancel sends nothing', async ({ page, operator }) => {
    await page.goto('/security?tab=signing-keys')
    await expect(page.getByText(/Signing/).first()).toBeVisible()
    await expect(page.getByRole('button', { name: 'Rotate key' })).toBeVisible()
    const compromise = page.getByRole('button', { name: 'Mark compromised' }).first()
    await compromise.click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'mark compromised dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'mark compromised dialog')
    let sent = false
    page.on('request', (r) => {
      if (r.method() === 'POST' && /signing-keys/.test(r.url())) sent = true
    })
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toBeHidden()
    expect(sent, 'Cancel sends no request').toBe(false)
    expect((await operator.raw('GET', '/api/v1/oauth/signing-keys')).status()).toBe(200)
  })

  test('C-SEC-305 K and L axe and raw-key scan of the Signing Keys tab', async ({ page }) => {
    await page.goto('/security?tab=signing-keys')
    await expect(page.getByRole('button', { name: 'Rotate key' })).toBeVisible()
    await expectAccessible(page, 'signing keys', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'signing keys')
  })
})

test.describe('security: permission denied for a lesser role', () => {
  test('C-SEC-310 H a security-setting:read-only admin sees every settings tab but no Configure button; the configure routes are refused', async ({ page, operator, readyUser }) => {
    knownBug('UIX-290', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security, messaging)')
    const reader = await operator.role(['security-setting:read', 'user:read'], 'qa-sec-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    await signInToConsole(page, lesser)
    for (const s of SETTINGS) {
      await page.goto(`/security?tab=${s.tab}`)
      await expect(page.getByRole('tabpanel', { name: s.tabLabel })).toBeVisible()
      await expect(page.getByText('Loading')).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'Configure' }), `Configure on ${s.tab}`).toHaveCount(0)
      await page.goto(`/security/${s.id}/configure`)
      await expect(page.getByRole('heading', { name: "You don't have access" }), s.id).toBeVisible()
    }
  })

  test('C-SEC-311 H the same admin\'s browser reads every setting and is answered 403 to every save; nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['security-setting:read', 'user:read'], 'qa-sec-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    const setting = settingById('token')
    await withSetting(operator, setting, async (original) => {
      await signInToConsole(page, lesser)
      for (const s of SETTINGS) expect((await pageFetch(page, 'GET', s.api)).status, `GET ${s.id}`).toBe(200)
      for (const s of SETTINGS) expect((await pageFetch(page, 'PUT', s.api, { [s.benign.key]: s.benign.value })).status, `PUT ${s.id}`).toBe(403)
      expect((await operator.api<Record<string, unknown>>('GET', setting.api)).clock_skew_leeway_seconds).toBe(original.clock_skew_leeway_seconds)
    })
  })

  test('C-SEC-312 H an admin with no security permission gets "You don\'t have access" on /security and 403 from every setting', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-sec-none')
    const lesser = await readyUser({ roleIds: [none.id], totp: true })
    await signInToConsole(page, lesser)
    await page.goto('/security')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    for (const s of SETTINGS) expect((await pageFetch(page, 'GET', s.api)).status, s.id).toBe(403)
    expect((await pageFetch(page, 'GET', IP_API)).status).toBe(403)
  })

  test('C-SEC-313 H an ip-restriction-rule:read-only admin sees the rules but no Add IP Rule or row actions; the browser is answered 403 to create, update, status and delete', async ({ page, operator, readyUser, rules }) => {
    knownBug('UIX-290', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security, messaging)')
    const reader = await operator.role(['ip-restriction-rule:read', 'user:read'], 'qa-ip-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    const rule = await rules.seed()
    await signInToConsole(page, lesser)
    const row = await ruleRow(page, rule.ip_address)
    await expect(page.getByRole('button', { name: 'Add IP Rule' })).toHaveCount(0)
    await row.getByRole('button', { name: 'Open menu' }).click().catch(() => undefined)
    for (const item of ['Edit Rule', 'Activate Rule', 'Deactivate Rule', 'Delete Rule']) await expect(page.getByRole('menuitem', { name: item }), item).toHaveCount(0)
    await page.keyboard.press('Escape')
    const body = { ip_address: uniqueIp(), type: 'deny', description: 'hijack', status: 'active' }
    expect((await pageFetch(page, 'POST', IP_API, body)).status).toBe(403)
    expect((await pageFetch(page, 'PUT', `${IP_API}/${rule.ip_restriction_rule_id}`, body)).status).toBe(403)
    expect((await pageFetch(page, 'PATCH', `${IP_API}/${rule.ip_restriction_rule_id}/status`, { status: 'inactive' })).status).toBe(403)
    expect((await pageFetch(page, 'DELETE', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe(403)
    expect((await operator.api<IpRule>('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe('active')
  })

  test('C-SEC-314 H a lesser admin cannot rotate, retire or compromise a signing key', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['security-setting:read', 'user:read'], 'qa-key-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    await signInToConsole(page, lesser)
    await page.goto('/security?tab=signing-keys')
    await expect(page.getByRole('button', { name: 'Rotate key' })).toHaveCount(0)
    expect((await pageFetch(page, 'POST', '/api/v1/oauth/signing-keys/rotate', {})).status).toBe(403)
    expect((await pageFetch(page, 'POST', '/api/v1/oauth/signing-keys/no-such-kid/retire', {})).status).toBe(403)
    expect((await pageFetch(page, 'POST', '/api/v1/oauth/signing-keys/no-such-kid/compromise', {})).status).toBe(403)
  })
})
