import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { PANELS, put, restore, SERVER_ERROR, SERVER_ERROR_TEXT, SettingsPage, snapshot, type Panel, type Snapshot } from './settings'

// Console › Tenant settings › the Rate Limits, Audit and Maintenance panels
// (docs/qa/README.md, console/tenant-settings C-TNS-01…). The configs belong to
// the stack's root tenant and are shared with every other spec, so this file
// runs its tests in order in one worker, saves only harmless values and restores what it found.

test.describe.configure({ mode: 'default', timeout: 90_000 })

let before: Snapshot

test.beforeEach(async ({ page, admin, operator }) => {
  before = await snapshot(operator)
  await signInToConsole(page, admin)
})

test.afterEach(async ({ operator }) => {
  await restore(operator, before)
})

/** A moment `days` from now in the datetime-local format, and as the API reports it (UTC). */
function inDays(days: number): { local: string; iso: string } {
  const d = new Date(Date.now() + days * 86_400_000)
  d.setSeconds(0, 0)
  const pad = (n: number) => String(n).padStart(2, '0')
  return { local: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`, iso: d.toISOString() }
}

test.describe('saving the panels', () => {
  test('C-TNS-01 rate limits: requests, window and per-IP saved; the API returns exactly what was entered', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await expect(s.requests).toHaveValue(String(before.rateLimit.requests_per_window))
    await s.requests.fill('250')
    await s.window.fill('120')
    await s.perIp.click()
    await expectExactlyOneWrite(page, put('rate-limit'), () => s.save.click(), () => expect(toast(page, PANELS['rate-limit'].saved)).toBeVisible())
    expect(await operator.api('GET', PANELS['rate-limit'].path)).toMatchObject({ enabled: false, requests_per_window: 250, window_duration_seconds: 120, per_ip: !before.rateLimit.per_ip })
    await page.reload()
    await s.loaded('rate-limit')
    await expect(s.requests).toHaveValue('250')
    await expect(s.window).toHaveValue('120')
  })

  test('C-TNS-02 rate limits: the Enabled switch is sent as entered (the request is stubbed so rate limiting never turns on for the stack)', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await expect(s.enabled).not.toBeChecked()
    await s.enabled.click()
    await expect(s.enabled).toBeChecked()
    await page.route(`**${PANELS['rate-limit'].path}`, (route) => (route.request().method() === 'PUT' ? route.fulfill({ status: 200, json: { success: true, data: {}, message: 'ok' } }) : route.continue()))
    const sent = page.waitForRequest((r) => r.method() === 'PUT' && r.url().endsWith(PANELS['rate-limit'].path))
    await s.save.click()
    expect((await sent).postDataJSON()).toMatchObject({ enabled: true, requests_per_window: before.rateLimit.requests_per_window, window_duration_seconds: before.rateLimit.window_duration_seconds, per_ip: before.rateLimit.per_ip })
    await expect(toast(page, PANELS['rate-limit'].saved)).toBeVisible()
  })

  test('C-TNS-03 audit: retention, log level and PII masking saved; the API returns exactly what was entered', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('audit')
    await expect(s.retention).toHaveValue(String(before.audit.retention_days))
    await s.retention.fill('30')
    await s.chooseLogLevel('Warn')
    await s.piiMasking.click()
    await expectExactlyOneWrite(page, put('audit'), () => s.save.click(), () => expect(toast(page, PANELS.audit.saved)).toBeVisible())
    expect(await operator.api('GET', PANELS.audit.path)).toMatchObject({ enabled: before.audit.enabled, retention_days: 30, log_level: 'warn', pii_masking: !before.audit.pii_masking })
    await page.reload()
    await s.loaded('audit')
    await expect(s.retention).toHaveValue('30')
    await expect(s.logLevel).toHaveText('Warn')
  })

  test('C-TNS-04 maintenance: message and schedule saved (maintenance stays off); the datetimes round-trip through a reload', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('maintenance')
    await expect(s.message).toHaveValue(String(before.maintenance.message))
    const [start, end] = [inDays(30), inDays(31)]
    const message = `QA maintenance ${uniqueName('msg')} é✓`
    await s.message.fill(message)
    await s.start.fill(start.local)
    await s.end.fill(end.local)
    await expectExactlyOneWrite(page, put('maintenance'), () => s.save.click(), () => expect(toast(page, PANELS.maintenance.saved)).toBeVisible())
    const saved = await operator.api<{ enabled: boolean; message: string; scheduled_start: string; scheduled_end: string }>('GET', PANELS.maintenance.path)
    expect(saved).toMatchObject({ enabled: false, message })
    expect(new Date(saved.scheduled_start).toISOString()).toBe(start.iso)
    expect(new Date(saved.scheduled_end).toISOString()).toBe(end.iso)
    await page.reload()
    await s.loaded('maintenance')
    await expect(s.message).toHaveValue(message)
    await expect(s.start).toHaveValue(start.local)
    await expect(s.end).toHaveValue(end.local)
  })

  test('C-TNS-05 maintenance: clearing the schedule saves null for both', async ({ page, operator }) => {
    const [start, end] = [inDays(40), inDays(41)]
    await operator.api('PUT', PANELS.maintenance.path, { enabled: false, message: 'Scheduled', scheduled_start: start.iso, scheduled_end: end.iso })
    const s = new SettingsPage(page)
    await s.open('maintenance')
    await expect(s.start).toHaveValue(start.local)
    await s.start.fill('')
    await s.end.fill('')
    await s.save.click()
    await expect(toast(page, PANELS.maintenance.saved)).toBeVisible()
    expect(await operator.api('GET', PANELS.maintenance.path)).toMatchObject({ scheduled_start: null, scheduled_end: null })
  })

  test('C-TNS-06 maintenance: the Enabled switch is sent as entered (stubbed, so the tenant is never put into maintenance)', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('maintenance')
    await s.enabled.click()
    await page.route(`**${PANELS.maintenance.path}`, (route) => (route.request().method() === 'PUT' ? route.fulfill({ status: 200, json: { success: true, data: {}, message: 'ok' } }) : route.continue()))
    const sent = page.waitForRequest((r) => r.method() === 'PUT' && r.url().endsWith(PANELS.maintenance.path))
    await s.save.click()
    expect((await sent).postDataJSON()).toMatchObject({ enabled: true, message: before.maintenance.message, scheduled_start: null, scheduled_end: null })
  })
})

test.describe('required fields, formats and boundaries', () => {
  test('C-TNS-10 maintenance: an empty message is refused with "Message is required"; no request', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('maintenance')
    await s.message.fill('')
    await expectNoWrite(page, put('maintenance'), () => s.save.click(), () => expect(s.error('Maintenance Message')).toHaveText('Message is required'))
    await expect(s.message).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-TNS-11 maintenance: a scheduled end that is not after the start is refused; no request', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('maintenance')
    const [start, end] = [inDays(10), inDays(9)]
    await s.start.fill(start.local)
    await s.end.fill(end.local)
    await expectNoWrite(page, put('maintenance'), () => s.save.click(), () => expect(s.error('Scheduled End')).toHaveText('Scheduled end must be after scheduled start'))
    await s.end.fill(start.local)
    await s.save.click()
    await expect(s.error('Scheduled End')).toHaveText('Scheduled end must be after scheduled start')
  })

  test('C-TNS-12 numbers below 1 are refused with "Must be at least 1" on all three number fields; no request', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.fill('-5')
    await s.window.fill('-1')
    await expectNoWrite(page, put('rate-limit'), () => s.save.click(), () => expect(s.error('Requests per Window')).toHaveText('Must be at least 1'))
    await expect(s.error('Window Duration (seconds)')).toHaveText('Must be at least 1')
    await s.open('audit')
    await s.retention.fill('-30')
    await expectNoWrite(page, put('audit'), () => s.save.click(), () => expect(s.error('Retention (days)')).toHaveText('Must be at least 1'))
  })

  test('C-TNS-13 boundaries the client and the server share: 1 and the maximum are saved, for every number', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    for (const [requests, window] of [['1', '1'], ['100000', '3600']]) {
      await s.requests.fill(requests)
      await s.window.fill(window)
      await s.save.click()
      await s.saved('rate-limit')
      expect(await operator.api('GET', PANELS['rate-limit'].path)).toMatchObject({ requests_per_window: Number(requests), window_duration_seconds: Number(window) })
    }
    await s.open('audit')
    for (const days of ['1', '3650']) {
      await s.retention.fill(days)
      await s.save.click()
      await s.saved('audit')
      expect(await operator.api('GET', PANELS.audit.path)).toMatchObject({ retention_days: Number(days) })
    }
    await s.open('maintenance')
    const long = 'm'.repeat(500)
    await s.message.fill(long)
    await s.save.click()
    await s.saved('maintenance')
    expect(await operator.api('GET', PANELS.maintenance.path)).toMatchObject({ message: long })
    await s.message.fill('é'.repeat(500))
    await s.save.click()
    await s.saved('maintenance')
    expect(((await operator.api('GET', PANELS.maintenance.path)) as { message: string }).message).toBe('é'.repeat(500))
  })

  test('C-TNS-14 a maintenance message over 500 characters is refused on the field; no request', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('maintenance')
    await s.message.fill('m'.repeat(501))
    await expectNoWrite(page, put('maintenance'), () => s.save.click(), () => expect(s.error('Maintenance Message')).toBeVisible())
    await expect(s.error('Maintenance Message')).toContainText('500')
    await expectNoRawTranslationKeys(page, 'maintenance, message too long')
  })

  test('C-TNS-15 the server enforces its own bounds (crafted requests): 0 and one past the maximum, unknown keys, wrong types, empty bodies', async ({ operator }) => {
    const bad: [string, unknown][] = [
      ['rate-limit', { requests_per_window: 0 }],
      ['rate-limit', { requests_per_window: 100001 }],
      ['rate-limit', { window_duration_seconds: 0 }],
      ['rate-limit', { window_duration_seconds: 3601 }],
      ['rate-limit', { enabled: 'yes' }],
      ['rate-limit', { nonsense: true }],
      ['rate-limit', {}],
      ['audit', { retention_days: 0 }],
      ['audit', { retention_days: 3651 }],
      ['audit', { log_level: 'verbose' }],
      ['audit', { pii_masking: 1 }],
      ['audit', {}],
      ['maintenance', { message: '' }],
      ['maintenance', { message: '   ' }],
      ['maintenance', { scheduled_start: 'tomorrow' }],
      ['maintenance', { scheduled_start: '2031-01-02T00:00:00Z', scheduled_end: '2031-01-01T00:00:00Z' }],
      ['maintenance', { surprise: 1 }],
    ]
    for (const [panel, body] of bad) {
      expect((await operator.raw('PUT', PANELS[panel as Panel].path, body)).status(), `${panel} ${JSON.stringify(body)}`).toBe(400)
    }
    expect(await snapshot(operator)).toEqual(before)
  })

  test('C-TNS-16 a number above the server\'s maximum is refused on the field before a request is sent', async ({ page }) => {
    knownBug('UIX-253', 'the settings forms lack the server\'s upper bounds and the whitespace rule: the server\'s 400 comes back as a toast')
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.fill('100001')
    await s.window.fill('3601')
    await expectNoWrite(page, put('rate-limit'), () => s.save.click(), () => expect(s.error('Requests per Window')).toBeVisible())
    await expect(s.error('Window Duration (seconds)')).toBeVisible()
    await s.open('audit')
    await s.retention.fill('3651')
    await expectNoWrite(page, put('audit'), () => s.save.click(), () => expect(s.error('Retention (days)')).toBeVisible())
  })

  test('C-TNS-17 a whitespace-only maintenance message is refused on the field before a request is sent', async ({ page }) => {
    knownBug('UIX-253', 'the settings forms lack the server\'s upper bounds and the whitespace rule: the server\'s 400 comes back as a toast')
    const s = new SettingsPage(page)
    await s.open('maintenance')
    await s.message.fill('     ')
    await expectNoWrite(page, put('maintenance'), () => s.save.click(), () => expect(s.error('Maintenance Message')).toBeVisible())
  })

  test('C-TNS-18 clearing a number field leaves it empty so a new number can be typed', async ({ page }) => {
    knownBug('UIX-270', 'an emptied number field is put back to 1 at once, so typing 5 after clearing makes 15')
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.press('ControlOrMeta+A')
    await s.requests.press('Backspace')
    await expect(s.requests).toHaveValue('')
    await s.requests.pressSequentially('5')
    await expect(s.requests).toHaveValue('5')
  })
})

test.describe('double submit and server errors', () => {
  for (const panel of ['rate-limit', 'audit', 'maintenance'] as const) {
    test(`C-TNS-${{ 'rate-limit': 20, audit: 21, maintenance: 22 }[panel]} ${panel}: a double click on Save Changes sends exactly one PUT`, async ({ page }) => {
      const s = new SettingsPage(page)
      await s.open(panel)
      await expectExactlyOneWrite(page, put(panel), () => rapidClick(s.save), () => expect(toast(page, PANELS[panel].saved)).toBeVisible())
      await expect(s.save).toBeEnabled()
    })
  }

  for (const panel of ['rate-limit', 'audit', 'maintenance'] as const) {
    test(`C-TNS-${{ 'rate-limit': 23, audit: 24, maintenance: 25 }[panel]} ${panel}: PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again`, async ({ page, operator }) => {
      const s = new SettingsPage(page)
      await s.open(panel)
      const edit = { 'rate-limit': async () => s.requests.fill('321'), audit: async () => s.retention.fill('45'), maintenance: async () => s.message.fill('Never saved') }[panel]
      await edit()
      await page.route(`**${PANELS[panel].path}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.continue()))
      await s.save.click()
      await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
      await expect(toast(page, PANELS[panel].saved)).toHaveCount(0)
      await expect(s.save).toBeEnabled()
      const field = { 'rate-limit': s.requests, audit: s.retention, maintenance: s.message }[panel]
      await expect(field).toHaveValue({ 'rate-limit': '321', audit: '45', maintenance: 'Never saved' }[panel])
      await expectNoRawTranslationKeys(page, `${panel}, server error`)
      expect(await snapshot(operator)).toEqual(before)
    })
  }

  test('C-TNS-26 a real 4xx: the server refuses a value the form let through; the message is shown, the value stays, nothing is saved', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.fill('100001')
    await s.save.click()
    await expect(toast(page, /100000|between 1 and/)).toBeVisible()
    await expect(toast(page, PANELS['rate-limit'].saved)).toHaveCount(0)
    await expect(s.requests).toHaveValue('100001')
    await expect(s.save).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'rate limit, 400')
    expect(await operator.api('GET', PANELS['rate-limit'].path)).toMatchObject({ requests_per_window: before.rateLimit.requests_per_window })
  })

  for (const panel of ['rate-limit', 'audit', 'maintenance'] as const) {
    test(`C-TNS-${{ 'rate-limit': 27, audit: 28, maintenance: 29 }[panel]} ${panel}: when the config cannot be loaded the panel says so and offers no form (it never saves defaults)`, async ({ page }) => {
      await page.route(`**${PANELS[panel].path}`, (route) => (route.request().method() === 'GET' ? route.fulfill(SERVER_ERROR) : route.continue()))
      await page.goto(`/settings?tab=${panel}`)
      await expect(page.getByText(PANELS[panel].loadFailed)).toBeVisible()
      await expect(page.getByRole('button', { name: 'Save Changes' })).toHaveCount(0)
      await expectNoRawTranslationKeys(page, `${panel}, load failed`)
    })
  }
})

test.describe('reload, back and tabs', () => {
  test('C-TNS-30 an unsaved edit asks before the page is reloaded', async ({ page }) => {
    knownBug('UIX-254', 'the settings panels have no unsaved-changes guard: a reload or a tab switch drops the edit silently')
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.fill('777')
    const dialog = page.waitForEvent('dialog', { timeout: 3000 })
    const reloaded = page.reload({ waitUntil: 'commit' }).catch(() => undefined)
    const prompt = await dialog
    expect(prompt.type()).toBe('beforeunload')
    await prompt.dismiss()
    await reloaded
  })

  test('C-TNS-31 nothing is written by a reload or by switching tabs with an unsaved edit', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.fill('777')
    page.on('dialog', (d) => void d.accept())
    await expectNoWrite(page, { method: 'PUT', path: /\/api\/v1\/tenant-settings\// }, async () => {
      await page.getByRole('tab', { name: 'Audit' }).click()
      await s.loaded('audit')
      await page.reload()
      await s.loaded('audit')
    }, () => expect(s.retention).toBeVisible())
    expect(await snapshot(operator)).toEqual(before)
  })

  test('C-TNS-32 the open tab is in the URL: it survives a reload; the default tab leaves no ?tab=; an unknown tab falls back to the default', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('general')
    await expect(page).toHaveURL(/\/settings$/)
    await page.getByRole('tab', { name: 'Audit' }).click()
    await expect(page).toHaveURL(/\/settings\?tab=audit$/)
    await page.getByRole('tab', { name: 'Maintenance' }).click()
    await expect(page).toHaveURL(/tab=maintenance$/)
    await page.reload()
    await s.loaded('maintenance')
    await page.getByRole('tab', { name: 'General' }).click()
    await expect(page).toHaveURL(/\/settings$/)
    await page.goto('/settings?tab=nonsense')
    await expect(page.getByRole('tab', { name: 'General' })).toHaveAttribute('aria-selected', 'true')
  })

  test('C-TNS-33 one press of Back returns to the previous tab', async ({ page }) => {
    knownBug('UIX-256', 'every tab change on the settings page adds two history entries, so Back needs two presses')
    const s = new SettingsPage(page)
    await s.open('general')
    await page.getByRole('tab', { name: 'Audit' }).click()
    await expect(page).toHaveURL(/tab=audit$/)
    await page.getByRole('tab', { name: 'Maintenance' }).click()
    await expect(page).toHaveURL(/tab=maintenance$/)
    await page.goBack()
    await expect(page).toHaveURL(/tab=audit$/)
  })
})

test.describe('keyboard and accessibility', () => {
  test('C-TNS-40 keyboard only: Tab to the fields, type, toggle the switch with Space, Enter saves', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await s.requests.focus()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('333')
    await page.keyboard.press('Tab')
    await expect(s.window).toBeFocused()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('77')
    await page.keyboard.press('Tab')
    await expect(s.perIp).toBeFocused()
    await page.keyboard.press('Space')
    await expect(s.perIp).toHaveAttribute('aria-checked', String(!before.rateLimit.per_ip))
    await s.window.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, PANELS['rate-limit'].saved)).toBeVisible()
    expect(await operator.api('GET', PANELS['rate-limit'].path)).toMatchObject({ requests_per_window: 333, window_duration_seconds: 77, per_ip: !before.rateLimit.per_ip })
  })

  test('C-TNS-41 keyboard only: the Log Level select opens with Enter, ArrowDown picks, focus stays on it; Save with the keyboard', async ({ page, operator }) => {
    const s = new SettingsPage(page)
    await s.open('audit')
    const current = (await s.logLevel.innerText()).trim()
    const levels = ['Debug', 'Info', 'Warn', 'Critical']
    const next = levels[(levels.indexOf(current) + 1) % levels.length]
    await s.logLevel.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: current, exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: next, exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(s.logLevel).toBeFocused()
    const level = (await s.logLevel.innerText()).trim().toLowerCase()
    expect(level).not.toBe(String(before.audit.log_level))
    await s.save.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, PANELS.audit.saved)).toBeVisible()
    expect(await operator.api('GET', PANELS.audit.path)).toMatchObject({ log_level: level })
  })

  test('C-TNS-42 the tabs are reachable by keyboard: ArrowRight moves between them and shows the panel', async ({ page }) => {
    const s = new SettingsPage(page)
    await s.open('general')
    await page.getByRole('tab', { name: 'General' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(page.getByRole('tab', { name: 'Rate Limits' })).toBeFocused()
    await page.keyboard.press('Enter')
    await s.loaded('rate-limit')
  })

  test('C-TNS-43 axe scan and raw-key check: every tab, with errors shown and in the load-failed state', async ({ page }) => {
    const s = new SettingsPage(page)
    for (const panel of ['rate-limit', 'audit', 'maintenance'] as const) {
      await s.open(panel)
      await expectAccessible(page, `settings › ${panel}`)
      await expectNoRawTranslationKeys(page, `settings › ${panel}`)
    }
    await s.message.fill('')
    await s.save.click()
    await expect(s.error('Maintenance Message')).toBeVisible()
    await expectAccessible(page, 'settings › maintenance, errors')
    await expectNoRawTranslationKeys(page, 'settings › maintenance, errors')
    await s.open('audit')
    await s.logLevel.click()
    await expect(page.getByRole('listbox')).toBeVisible()
    await expectAccessible(page, 'settings › log level options', { include: '[role="listbox"]' })
    await page.keyboard.press('Escape')
    await page.route('**/api/v1/tenant-settings/audit', (route) => route.fulfill(SERVER_ERROR))
    await page.reload()
    await expect(page.getByText(PANELS.audit.loadFailed)).toBeVisible()
    await expectAccessible(page, 'settings › audit, load failed')
  })
})
