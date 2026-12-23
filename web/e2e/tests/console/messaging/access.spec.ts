import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { EMAIL_API, HEADER_KBD, SMS_API, withEmailConfig, withSmsConfig, type EmailConfig, type SmsConfig } from './messaging'

// Console › Messaging › the tabs, permission denied for a lesser role and the
// page-level state that survives a reload (docs/qa/README.md, console/messaging C-MSG-100…).

test.describe.configure({ timeout: 180_000 })

test.describe('messaging tabs', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-MSG-105 J the selected tab is part of the URL and survives a reload', async ({ page }) => {
    await page.goto('/messaging')
    await expect(page.getByRole('tab', { name: 'Email Delivery' })).toHaveAttribute('aria-selected', 'true')
    await page.getByRole('tab', { name: 'SMS Delivery' }).click()
    await expect(page).toHaveURL(/\/messaging\?tab=sms$/)
    await page.reload()
    await expect(page.getByRole('tab', { name: 'SMS Delivery' })).toHaveAttribute('aria-selected', 'true')
  })

  test('C-MSG-106 K keyboard only: the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form', async ({ page }) => {
    await page.goto('/messaging?tab=email')
    const email = page.getByRole('tab', { name: 'Email Delivery' })
    await email.focus()
    await page.keyboard.press('ArrowRight')
    await expect(page.getByRole('tab', { name: 'SMS Delivery' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('tab', { name: 'SMS Delivery' })).toHaveAttribute('aria-selected', 'true')
    const configure = page.getByRole('button', { name: 'Configure' })
    for (let i = 0; i < 6 && !(await configure.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(configure).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/messaging\/sms\/configure$/)
  })

  test('C-MSG-107 K and L axe and raw-key scan of the page with each tab open', async ({ page }) => {
    for (const tab of ['email', 'sms']) {
      await page.goto(`/messaging?tab=${tab}`)
      await expect(page.getByRole('tabpanel')).toBeVisible()
      await expect(page.getByText('Loading')).toHaveCount(0)
      await expectAccessible(page, `/messaging?tab=${tab}`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `/messaging?tab=${tab}`)
    }
  })
})

test.describe('messaging: permission denied for a lesser role', () => {
  test('C-MSG-100 H an admin with only the read permissions sees both tabs, no Configure button; the configure routes are refused', async ({ page, operator, readyUser }) => {
    knownBug('UIX-290', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security rules)')
    const reader = await operator.role(['email-config:read', 'sms-config:read', 'user:read'], 'qa-msg-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    await signInToConsole(page, lesser)
    for (const tab of ['email', 'sms']) {
      await page.goto(`/messaging?tab=${tab}`)
      await expect(page.getByRole('tabpanel')).toBeVisible()
      await expect(page.getByText('Loading')).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'Configure' }), `Configure on ${tab}`).toHaveCount(0)
      await page.goto(`/messaging/${tab}/configure`)
      await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    }
  })

  test('C-MSG-101 H the same admin\'s browser reads the configs (200) and is answered 403 to a save; nothing changes', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(['email-config:read', 'sms-config:read', 'user:read'], 'qa-msg-reader')
    const lesser = await readyUser({ roleIds: [reader.id], totp: true })
    let emailBefore: EmailConfig | undefined
    let smsBefore: SmsConfig | undefined
    await withEmailConfig(operator, async (email) => {
      await withSmsConfig(operator, async (sms) => {
        emailBefore = email
        smsBefore = sms
        await signInToConsole(page, lesser)
        expect((await pageFetch(page, 'GET', EMAIL_API)).status).toBe(200)
        expect((await pageFetch(page, 'GET', SMS_API)).status).toBe(200)
        expect((await pageFetch(page, 'PUT', EMAIL_API, { provider: 'smtp', from_address: 'hijack@qa.example', host: 'evil.example' })).status).toBe(403)
        expect((await pageFetch(page, 'PUT', SMS_API, { provider: 'twilio', account_sid: 'hijack' })).status).toBe(403)
        const after = await operator.api<EmailConfig>('GET', EMAIL_API)
        expect(after.host).toBe(emailBefore.host)
        expect(after.from_address).toBe(emailBefore.from_address)
        expect((await operator.api<SmsConfig>('GET', SMS_API)).account_sid).toBe(smsBefore.account_sid)
      })
    })
  })

  test('C-MSG-102 H an admin with no messaging permission gets "You don\'t have access" on /messaging and 403 from the API', async ({ page, operator, readyUser }) => {
    const none = await operator.role(['user:read'], 'qa-msg-none')
    const lesser = await readyUser({ roleIds: [none.id], totp: true })
    await signInToConsole(page, lesser)
    await page.goto('/messaging')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    expect((await pageFetch(page, 'GET', EMAIL_API)).status).toBe(403)
    expect((await pageFetch(page, 'GET', SMS_API)).status).toBe(403)
    expect((await pageFetch(page, 'GET', `${EMAIL_API}/status`)).status).toBe(403)
  })
})
