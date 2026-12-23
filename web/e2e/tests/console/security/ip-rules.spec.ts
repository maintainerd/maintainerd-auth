import { randomUUID } from 'node:crypto'
import { request } from '@playwright/test'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { IDENTITY_API } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { HEADER_KBD, IP_API, openRules, RuleDialog, ruleAction, rulesWithAddress, SERVER_ERROR, SERVER_ERROR_TEXT, test, uniqueIp, type IpRule } from './security'

// Console › Security › IP restrictions: the rule dialog and its actions
// (docs/qa/README.md, console/security C-SEC-200…). A rule is enforced on every
// request of the stack: a spec saves only Deny rules on addresses no client
// uses, or inactive Allow rules, and deletes what it made.

test.describe.configure({ timeout: 120_000 })

const CREATE = { method: 'POST', path: IP_API } as const
const update = (id: string) => ({ method: 'PUT', path: `${IP_API}/${id}` }) as const
const status = (id: string) => ({ method: 'PATCH', path: `${IP_API}/${id}/status` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `${IP_API}/${id}` }) as const

const rulesNamed = rulesWithAddress

test.describe('add IP rule', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SEC-200 A happy path: a Deny rule from the dialog is listed and returned by the API as entered', async ({ page, operator, rules }) => {
    const ip = uniqueIp()
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await expect(dialog.root).toBeVisible()
    await dialog.fillDeny(ip, 'Created by the QA suite ✓')
    await dialog.submit.click()
    await expect(toast(page, 'IP rule created successfully')).toBeVisible()
    await expect(dialog.root).toBeHidden()
    const [created] = await rulesNamed(operator, ip)
    rules.track(created.ip_restriction_rule_id)
    expect(created).toMatchObject({ type: 'deny', description: 'Created by the QA suite ✓', status: 'active' })
    await expect(page.getByRole('row').filter({ hasText: ip })).toContainText('Deny')
  })

  test('C-SEC-201 A addresses of every shape are accepted and returned: IPv4, IPv4 CIDR, IPv6, IPv6 CIDR', async ({ page, operator, rules }) => {
    for (const ip of ['198.51.100.77', '198.51.100.0/25', '2001:db8:aaaa::7', '2001:db8:bbbb::/48']) {
      await openRules(page)
      await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
      const dialog = new RuleDialog(page)
      await dialog.fillDeny(ip, `shape ${ip}`)
      await dialog.submit.click()
      await expect(toast(page, 'IP rule created successfully')).toBeVisible()
      await expect(dialog.root).toBeHidden()
      const found = (await operator.api<{ rows: IpRule[] }>('GET', `${IP_API}?page=1&limit=100&description=${encodeURIComponent(`shape ${ip}`)}`)).rows
      expect(found, ip).toHaveLength(1)
      rules.track(found[0].ip_restriction_rule_id)
      expect(found[0].ip_address.replace(/\/(32|128)$/, ''), 'stored as entered (a host route may carry its prefix)').toBe(ip)
    }
  })

  test('C-SEC-202 B an empty dialog: IP address and Description are required; no POST', async ({ page }) => {
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await expectNoWrite(page, CREATE, () => dialog.submit.click(), () => expect(dialog.error(dialog.ip)).toBeVisible())
    await expect(dialog.error(dialog.ip)).toHaveText('IP address is required')
    await expect(dialog.error(dialog.description)).toHaveText('Description is required')
    await expect(dialog.ip).toHaveAttribute('aria-invalid', 'true')
    await expect(dialog.root).toBeVisible()
  })

  test('C-SEC-203 C addresses that are not IPs or CIDR ranges are refused with the format message; valid shapes are not', async ({ page }) => {
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await dialog.description.fill('format check')
    // The dialog validates on submit, then on every change.
    await dialog.ip.fill('999.1.1.1')
    await expectNoWrite(page, CREATE, () => dialog.submit.click(), () => expect(dialog.error(dialog.ip)).toBeVisible())
    for (const bad of ['999.1.1.1', 'abc', '1.2.3', '10.0.0.0/33', '2001:db8::g', 'http://203.0.113.4', '203.0.113.4/', '1.2.3.4/-1', '::/129']) {
      await dialog.ip.fill(bad)
      await expect(dialog.error(dialog.ip), JSON.stringify(bad)).toContainText(/IPv4\/IPv6 address or CIDR/)
    }
    for (const good of ['203.0.113.9', '203.0.113.0/24', '2001:db8::/32', '::1']) {
      await dialog.ip.fill(good)
      await expect(dialog.error(dialog.ip), good).toHaveCount(0)
    }
  })

  test('C-SEC-204 D a description of 255 characters is saved as typed', async ({ page, operator, rules }) => {
    const ip = uniqueIp()
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await dialog.fillDeny(ip, 'd'.repeat(255))
    await dialog.submit.click()
    await expect(toast(page, 'IP rule created successfully')).toBeVisible()
    const [created] = await rulesNamed(operator, ip)
    rules.track(created.ip_restriction_rule_id)
    expect(created.description).toHaveLength(255)
  })

  test('C-SEC-212 D a description of 200 accented letters (400 bytes, 200 characters) is saved as typed', async ({ page, operator, rules }) => {
    const ip = uniqueIp()
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await dialog.fillDeny(ip, 'é'.repeat(200))
    await dialog.submit.click()
    await expect(toast(page, 'IP rule created successfully')).toBeVisible()
    const [created] = await rulesNamed(operator, ip)
    rules.track(created.ip_restriction_rule_id)
    expect(created.description).toBe('é'.repeat(200))
  })

  test('C-SEC-205 D the server refuses an over-long description and a whitespace-only one (crafted requests)', async ({ operator, rules }) => {
    knownBug('PLT-046', 'free-text fields are stored without a content check: blank or unbounded template bodies, SMS messages and IP rule descriptions')
    for (const description of ['d'.repeat(5000), '   ']) {
      const res = await operator.raw('POST', IP_API, { ip_address: uniqueIp(), type: 'deny', description, status: 'inactive' })
      if (res.status() === 201) rules.track((await res.json()).data.ip_restriction_rule_id)
      expect(res.status(), JSON.stringify(description.slice(0, 10))).toBe(400)
    }
  })

  test('C-SEC-206 E there is no uniqueness rule: a second rule for the same address is created by the form and by the API alike', async ({ page, operator, rules }) => {
    // Documented behaviour, not a refusal: the server answers 201 to a repeated
    // address (even with the opposite type), so the form and the API must agree.
    const first = await rules.seed()
    const api = await operator.raw('POST', IP_API, { ip_address: first.ip_address, type: 'deny', description: 'again (API)', status: 'inactive' })
    expect(api.status()).toBe(201)
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await dialog.fillDeny(first.ip_address, 'again (form)')
    const ui = await expectExactlyOneWrite(page, CREATE, () => dialog.submit.click(), () => expect(toast(page, 'IP rule created successfully')).toBeVisible())
    expect(ui.status()).toBe(201)
    const all = await rulesNamed(operator, first.ip_address)
    for (const r of all) rules.track(r.ip_restriction_rule_id)
    expect(all).toHaveLength(3)
  })

  test('C-SEC-207 F double click Add Rule sends exactly one POST; one rule exists', async ({ page, operator, rules }) => {
    knownBug('UIX-291', 'a second click is sent while the first request is in flight: the IP rule dialog and the webhook event switches (the class of UIX-219 and UIX-226)')
    const ip = uniqueIp()
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await dialog.fillDeny(ip, 'double')
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(dialog.submit), () => expect(toast(page, 'IP rule created successfully')).toBeVisible())
    const found = await rulesNamed(operator, ip)
    for (const r of found) rules.track(r.ip_restriction_rule_id)
    expect(found).toHaveLength(1)
  })

  test('C-SEC-208 G a 500 on create: the message is shown, the dialog stays open with its values, nothing claims success', async ({ page }) => {
    await page.route(`**${IP_API}`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const ip = uniqueIp()
    await openRules(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await dialog.fillDeny(ip, 'kept')
    await dialog.submit.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'IP rule created successfully')).toHaveCount(0)
    await expect(dialog.root).toBeVisible()
    await expect(dialog.ip).toHaveValue(ip)
    await expect(dialog.description).toHaveValue('kept')
    await expect(dialog.submit).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'ip rule dialog after a 500')
  })

  test('C-SEC-209 J Cancel and Escape close the dialog without a request; reopening it is empty', async ({ page }) => {
    await openRules(page)
    const dialog = new RuleDialog(page)
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    await dialog.ip.fill('203.0.113.5')
    await expectNoWrite(page, CREATE, () => dialog.cancel.click(), () => expect(dialog.root).toBeHidden())
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    await expect(dialog.ip).toHaveValue('')
    await expectNoWrite(page, CREATE, () => page.keyboard.press('Escape'), () => expect(dialog.root).toBeHidden())
  })

  test('C-SEC-210 K keyboard only: open the dialog with Enter, fill, choose the type with the keys, Enter submits; focus returns to the opener', async ({ page, operator, rules }) => {
    const ip = uniqueIp()
    await openRules(page)
    const opener = page.getByRole('button', { name: 'Add IP Rule' }).first()
    await opener.focus()
    await page.keyboard.press('Enter')
    const dialog = new RuleDialog(page)
    await expect(dialog.root).toBeVisible()
    await dialog.ip.focus()
    await page.keyboard.type(ip)
    await page.keyboard.press('Tab')
    await expect(dialog.type).toBeFocused()
    await page.keyboard.press('Enter')
    await page.getByRole('option', { name: 'Deny (Blacklist)', exact: true }).focus()
    await page.keyboard.press('Enter')
    await expect(dialog.type).toContainText('Deny')
    await page.keyboard.press('Tab')
    await expect(dialog.description).toBeFocused()
    await page.keyboard.type('by keyboard')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'IP rule created successfully')).toBeVisible()
    for (const r of await rulesNamed(operator, ip)) rules.track(r.ip_restriction_rule_id)
    await expect(opener).toBeFocused()
  })

  test('C-SEC-211 K and L axe and raw-key scan: the empty tab, the list, the add dialog with errors', async ({ page, rules }) => {
    await openRules(page)
    await expectAccessible(page, 'ip rules, list', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'ip rules, list')
    await page.getByRole('button', { name: 'Add IP Rule' }).first().click()
    const dialog = new RuleDialog(page)
    await expectAccessible(page, 'add ip rule dialog', { include: '[role="dialog"]' })
    await dialog.submit.click()
    await expect(dialog.error(dialog.ip)).toBeVisible()
    await expectAccessible(page, 'add ip rule dialog with errors', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'add ip rule dialog with errors')
    void rules
  })
})

test.describe('IP rule actions', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SEC-220 A Edit Rule: change the address, description and status; saved as entered', async ({ page, operator, rules }) => {
    const rule = await rules.seed({ description: 'before' })
    await ruleAction(page, rule.ip_address, 'Edit Rule')
    const dialog = new RuleDialog(page)
    await expect(dialog.root.getByRole('heading', { name: 'Edit IP Rule' })).toBeVisible()
    await expect(dialog.ip).toHaveValue(rule.ip_address)
    const next = uniqueIp()
    await dialog.ip.fill(next)
    await dialog.description.fill('after')
    await dialog.choose(dialog.status, 'Inactive')
    await dialog.submit.click()
    await expect(toast(page, 'IP rule updated successfully')).toBeVisible()
    expect(await operator.api<IpRule>('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).toMatchObject({ description: 'after', status: 'inactive', ip_address: expect.stringContaining(next.split('::')[0]) })
  })

  test('C-SEC-221 A Deactivate Rule explains it is no longer enforced, then Activate Rule enforces it again', async ({ page, operator, rules }) => {
    const rule = await rules.seed()
    await ruleAction(page, rule.ip_address, 'Deactivate Rule')
    const dialog = page.getByRole('dialog', { name: 'Deactivate IP Rule' })
    await expect(dialog).toContainText('It will no longer be enforced.')
    await dialog.getByRole('button', { name: /Deactivate/ }).click()
    await expect(toast(page, 'IP rule deactivated successfully')).toBeVisible()
    expect((await operator.api<IpRule>('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe('inactive')
    await ruleAction(page, rule.ip_address, 'Activate Rule')
    const confirm = page.getByRole('dialog', { name: 'Activate IP Rule' })
    await expect(confirm).toContainText('It will be enforced immediately.')
    await confirm.getByRole('button', { name: /Activate/ }).click()
    await expect(toast(page, 'IP rule activated successfully')).toBeVisible()
    expect((await operator.api<IpRule>('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe('active')
  })

  test('C-SEC-222 A a Deny rule is enforced on the sign-in route: requests from its range are refused; deactivating the rule lifts the refusal', async ({ operator, rules }) => {
    // The server caches the rules for five seconds (ipRestrictionCacheTTL), and the
    // sign-in route allows ten requests a minute per address: every probe comes
    // from another address of the same /24 documentation range.
    const clients = await operator.api<{ rows: { identifier: string; name: string }[] }>('GET', '/api/v1/clients?page=1&limit=50&name=auth-identity')
    const clientId = clients.rows.find((c) => c.name === 'auth-identity')!.identifier
    let next = 0
    const range = `203.0.113.${1 + Math.floor(Math.random() * 100)}`.replace(/\.\d+$/, '')
    // A fresh unknown username per probe: the lockout is keyed on what was typed (AUN-025).
    const probe = async () => {
      const ctx = await request.newContext({ baseURL: IDENTITY_API, ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': `${range}.${100 + (next++ % 150)}` } })
      try {
        return (await ctx.post(`/api/v1/login?client_id=${clientId}`, { data: { username: `nobody-${randomUUID()}`, password: 'x' } })).status()
      } finally {
        await ctx.dispose()
      }
    }
    expect(await probe(), 'before the rule the sign-in route answers the credentials').toBe(401)
    const rule = await rules.seed({ ip_address: `${range}.0/24`, type: 'deny', status: 'active' })
    await expect.poll(probe, { timeout: 20_000, intervals: [1000], message: 'a request from the denied range is refused' }).toBe(403)
    await operator.api('PATCH', `${IP_API}/${rule.ip_restriction_rule_id}/status`, { status: 'inactive' })
    await expect.poll(probe, { timeout: 20_000, intervals: [1000], message: 'the refusal is lifted when the rule is inactive' }).toBe(401)
  })

  test('C-SEC-223 A Delete Rule: the button waits for the exact address; the rule is gone', async ({ page, operator, rules }) => {
    const rule = await rules.seed()
    await ruleAction(page, rule.ip_address, 'Delete Rule')
    const dialog = page.getByRole('dialog', { name: 'Delete IP Rule' })
    await expect(dialog).toContainText('This action cannot be undone.')
    const confirm = dialog.getByRole('button', { name: 'Delete' })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(rule.ip_address)
    await expect(confirm).toBeEnabled()
    await confirm.click()
    await expect(toast(page, 'IP rule deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).status()).toBe(404)
  })

  test('C-SEC-224 F double click the Deactivate confirm and the Delete confirm send one request each', async ({ page, rules }) => {
    const rule = await rules.seed()
    await ruleAction(page, rule.ip_address, 'Deactivate Rule')
    await expectExactlyOneWrite(page, status(rule.ip_restriction_rule_id), () => rapidClick(page.getByRole('dialog').getByRole('button', { name: /Deactivate/ })), () => expect(toast(page, 'IP rule deactivated successfully')).toBeVisible())
    await ruleAction(page, rule.ip_address, 'Delete Rule')
    const dialog = page.getByRole('dialog', { name: 'Delete IP Rule' })
    await dialog.getByRole('textbox').fill(rule.ip_address)
    await expectExactlyOneWrite(page, remove(rule.ip_restriction_rule_id), () => rapidClick(dialog.getByRole('button', { name: 'Delete' })), () => expect(toast(page, 'IP rule deleted successfully')).toBeVisible())
  })

  test('C-SEC-225 F double click Update sends exactly one PUT', async ({ page, rules }) => {
    knownBug('UIX-291', 'a second click is sent while the first request is in flight: the IP rule dialog and the webhook event switches (the class of UIX-219 and UIX-226)')
    const rule = await rules.seed()
    await ruleAction(page, rule.ip_address, 'Edit Rule')
    const dialog = new RuleDialog(page)
    await dialog.description.fill('once')
    await expectExactlyOneWrite(page, update(rule.ip_restriction_rule_id), () => rapidClick(dialog.submit), () => expect(toast(page, 'IP rule updated successfully')).toBeVisible())
  })

  test('C-SEC-226 G a 500 on the status change and on delete: shown, no success toast, the rule is kept', async ({ page, operator, rules }) => {
    const rule = await rules.seed()
    await page.route(`**${IP_API}/${rule.ip_restriction_rule_id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await page.route(`**${IP_API}/${rule.ip_restriction_rule_id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await ruleAction(page, rule.ip_address, 'Deactivate Rule')
    await page.getByRole('dialog').getByRole('button', { name: /Deactivate/ }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'IP rule deactivated successfully')).toHaveCount(0)
    await ruleAction(page, rule.ip_address, 'Delete Rule')
    const dialog = page.getByRole('dialog', { name: 'Delete IP Rule' })
    await dialog.getByRole('textbox').fill(rule.ip_address)
    await dialog.getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, 'IP rule deleted successfully')).toHaveCount(0)
    expect((await operator.api<IpRule>('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe('active')
  })

  test('C-SEC-227 J Cancel on a confirm dialog sends nothing; K and L axe and raw-key scan of the confirm and delete dialogs', async ({ page, rules }) => {
    const rule = await rules.seed()
    await ruleAction(page, rule.ip_address, 'Deactivate Rule')
    const dialog = page.getByRole('dialog')
    await expectAccessible(page, 'deactivate ip rule dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'deactivate ip rule dialog')
    await expectNoWrite(page, status(rule.ip_restriction_rule_id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await ruleAction(page, rule.ip_address, 'Delete Rule')
    await expectAccessible(page, 'delete ip rule dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete ip rule dialog')
  })

  test('C-SEC-228 A the search box finds a rule by its address and by its description, the status filter narrows the list, and both survive a reload', async ({ page, rules }) => {
    knownBug('PLT-050', 'the IP rules list answers 500 when it is filtered by ip_address, so the search box of the tab never returns rows')
    const label = `qa-filter-${Date.now().toString(36)}`
    const [denyActive, denyInactive] = [await rules.seed({ description: `${label} a` }), await rules.seed({ description: `${label} b`, status: 'inactive' })]
    await openRules(page, denyActive.ip_address)
    await expect(page.getByRole('row').filter({ hasText: denyActive.ip_address })).toHaveCount(1)
    await openRules(page, label)
    await expect(page.getByRole('row').filter({ hasText: denyInactive.ip_address })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: denyActive.ip_address })).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: denyInactive.ip_address })).toHaveCount(1)
    await expect(page.getByRole('row').filter({ hasText: denyActive.ip_address })).toHaveCount(0)
  })

  test('C-SEC-230 A the status filter of the rules tab narrows the list and survives a reload', async ({ page, rules }) => {
    const [active, inactive] = [await rules.seed(), await rules.seed({ status: 'inactive' })]
    await openRules(page)
    await expect(page.getByRole('row').filter({ hasText: active.ip_address })).toHaveCount(1)
    await expect(page.getByRole('row').filter({ hasText: inactive.ip_address })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.ip_address })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.ip_address })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.ip_address })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.ip_address })).toHaveCount(1)
  })

  test('C-SEC-229 I an id that belongs to no tenant answers 404 on read, update, status and delete', async ({ operator }) => {
    // A second tenant's rule id cannot be obtained through any API a test may call
    // (there is no cross-tenant mirror), so this is the same answer for an id the
    // tenant does not own: 404, never 403, never data.
    const id = '11111111-2222-4333-8444-555555555555'
    for (const [method, path, body] of [
      ['GET', `${IP_API}/${id}`, undefined],
      ['PUT', `${IP_API}/${id}`, { ip_address: uniqueIp(), type: 'deny', description: 'x', status: 'active' }],
      ['PATCH', `${IP_API}/${id}/status`, { status: 'inactive' }],
      ['DELETE', `${IP_API}/${id}`, undefined],
    ] as const) {
      expect((await operator.raw(method, path, body)).status(), `${method} ${path}`).toBe(404)
    }
  })
})
