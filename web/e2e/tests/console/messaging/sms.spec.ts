import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { ConfigForm, HEADER_KBD, NO_SMS_CONFIG, pageText, secretValue, SERVER_ERROR, SERVER_ERROR_TEXT, SMS_API, stubGet, withSmsConfig, type SmsConfig } from './messaging'

// Console › Messaging › SMS delivery configure form
// (docs/qa/README.md, console/messaging C-MSG-31…). One row per tenant: no
// create, delete or id, so duplicates (E) and other tenants' ids (I) do not
// apply to it.

test.describe.configure({ timeout: 180_000 })

const SAVE = { method: 'PUT', path: SMS_API } as const
const SAVED = 'SMS delivery settings saved'

test.describe('SMS delivery form', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-MSG-31 A happy path (Twilio): every field saved as entered, shown on the delivery tab, returned by the API', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.text('Account SID').fill('ACqa0123456789')
      await form.text('Auth Token').fill(secretValue('sms'))
      await form.text('From Number').fill('2025550143')
      await form.number('Daily Send Limit').fill('250')
      await form.testMode.click()
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      await expect(page).toHaveURL(/\/messaging\?tab=sms$/)
      const saved = await operator.api<SmsConfig>('GET', SMS_API)
      expect(saved).toMatchObject({ provider: 'twilio', account_sid: 'ACqa0123456789', daily_send_limit: 250, test_mode: true })
      expect(saved.from_number.replace(/\D/g, '')).toBe('12025550143')
      await expect(page.getByText('ACqa0123456789').first()).toBeVisible()
      await expect(page.getByText('250').first()).toBeVisible()
    })
  })

  test('C-MSG-32 A the From Number is stored in E.164 whatever way it is typed', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.text('From Number').fill('(202) 555-0143')
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      expect((await operator.api<SmsConfig>('GET', SMS_API)).from_number).toBe('+12025550143')
    })
  })

  test('C-MSG-33 A each provider shows its own credential labels and only the sender fields it uses; Log (testing) takes no credentials', async ({ page, operator }) => {
    const config = await operator.api<SmsConfig>('GET', SMS_API)
    expect(config.allowed_providers, 'the development stack lists the log provider').toContain('log')
    const form = new ConfigForm(page, 'sms')
    await form.open()
    const expected = [
      ['AWS SNS', 'Access Key ID', 'Secret Access Key', false, true],
      ['Vonage', 'API Key', 'API Secret', true, true],
      ['Twilio', 'Account SID', 'Auth Token', true, false],
    ] as const
    for (const [provider, sid, token, fromNumber, senderId] of expected) {
      await form.choose(form.select('SMS Provider *'), provider)
      await expect(form.text(sid)).toBeVisible()
      await expect(form.text(token)).toBeVisible()
      await expect(form.text('From Number')).toHaveCount(fromNumber ? 1 : 0)
      await expect(form.text('Sender ID')).toHaveCount(senderId ? 1 : 0)
    }
    await form.choose(form.select('SMS Provider *'), 'Log (testing)')
    await expect(form.text('Account SID')).toHaveCount(0)
    await expect(form.text('Auth Token')).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'sms provider variants')
  })

  test('C-MSG-34 A the auth token is write-only: never in the API, the delivery tab or the form after saving; blank keeps it and is not sent', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      const secret = secretValue('sms')
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.text('Account SID').fill('ACsecret0001')
      await expect(form.text('Auth Token')).toHaveAttribute('type', 'password')
      await form.text('Auth Token').fill(secret)
      const sent = page.waitForRequest((r) => r.method() === 'PUT' && new URL(r.url()).pathname === SMS_API)
      await form.save.click()
      expect((await sent).postDataJSON().auth_token, 'the typed token is what is sent').toBe(secret)
      await expect(toast(page, SAVED)).toBeVisible()

      const text = await (await operator.raw('GET', SMS_API)).text()
      expect(text).not.toContain(secret)
      expect(Object.keys(JSON.parse(text).data).filter((k) => /pass|secret|token|credential/i.test(k)), 'no secret-looking field in the response').toEqual([])
      expect(await pageText(page)).not.toContain(secret)

      await form.open()
      await expect(form.text('Auth Token')).toHaveValue('')
      await expect(form.text('Auth Token')).toHaveAttribute('placeholder', /unchanged/)
      await expect(page.getByText(/Leave blank to keep the stored value/)).toBeVisible()
      await form.number('Daily Send Limit').fill('321')
      const second = page.waitForRequest((r) => r.method() === 'PUT' && new URL(r.url()).pathname === SMS_API)
      await form.save.click()
      expect((await second).postDataJSON(), 'a blank token is not sent').not.toHaveProperty('auth_token')
      await expect(toast(page, SAVED)).toBeVisible()
      expect(await pageText(page)).not.toContain(secret)
    })
  })

  test('C-MSG-35 B switching provider needs the new provider\'s secret: its own message on the field, no PUT', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      await operator.api('PUT', SMS_API, { provider: 'twilio', account_sid: 'ACswitch', auth_token: secretValue('sms') })
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.choose(form.select('SMS Provider *'), 'Vonage')
      await expectNoWrite(page, SAVE, () => form.save.click(), () => expect(form.error('API Secret')).toBeVisible())
      await expect(form.error('API Secret')).toContainText(/Enter the API secret for Vonage/)
      await expect(form.text('API Secret')).toHaveAttribute('aria-invalid', 'true')
    })
  })

  test('C-MSG-36 B the form shows an error summary that counts the invalid fields', async ({ page }) => {
    knownBug('UIX-286', 'the messaging configure forms show no error summary and show a server refusal only as a toast')
    const form = new ConfigForm(page, 'sms')
    await form.open()
    await form.number('Daily Send Limit').fill('-1')
    await form.text('Account SID').fill('a'.repeat(256))
    await form.save.click()
    await expect(form.summary).toContainText(/2 fields need attention/)
  })

  test('C-MSG-37 C format rules: a From Number that is not a phone number, a negative daily limit', async ({ page }) => {
    const form = new ConfigForm(page, 'sms')
    await form.open()
    await form.text('From Number').fill('12')
    await form.number('Daily Send Limit').fill('-1')
    await expectNoWrite(page, SAVE, () => form.save.click(), () => expect(form.error('Daily Send Limit')).toBeVisible())
    await expect(form.error('Daily Send Limit')).toHaveText('Must be zero or greater')
    await expect(form.error('From Number')).toHaveText('Invalid phone number format')
  })

  test('C-MSG-38 D Account SID 255/256, Sender ID 50/51 (Vonage), daily limit 0 and -1', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.text('Account SID').fill('a'.repeat(256))
      await form.text('Account SID').blur()
      await expect(form.error('Account SID')).toHaveText('Must not exceed 255 characters')
      await form.text('Account SID').fill('a'.repeat(255))
      await expect(form.error('Account SID')).toHaveCount(0)
      await form.choose(form.select('SMS Provider *'), 'Vonage')
      await form.text('API Secret').fill(secretValue('sms'))
      await form.text('Sender ID').fill('s'.repeat(51))
      await form.text('Sender ID').blur()
      await expect(form.error('Sender ID')).toHaveText('Must not exceed 50 characters')
      await form.text('Sender ID').fill('s'.repeat(50))
      await expect(form.error('Sender ID')).toHaveCount(0)
      await form.number('Daily Send Limit').fill('0')
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      const saved = await operator.api<SmsConfig>('GET', SMS_API)
      expect(saved).toMatchObject({ provider: 'vonage', daily_send_limit: 0 })
      expect(saved.account_sid).toHaveLength(255)
      expect(saved.sender_id).toHaveLength(50)
    })
  })

  test('C-MSG-47 D a Sender ID of 40 accented letters (80 bytes, 40 characters) is saved as typed; the limit is 50 characters', async ({ page, operator }) => {
    knownBug('IAM-040', 'server length limits count bytes, not characters')
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.choose(form.select('SMS Provider *'), 'Vonage')
      await form.text('API Secret').fill(secretValue('sms'))
      await form.text('Sender ID').fill('é'.repeat(40))
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      expect((await operator.api<SmsConfig>('GET', SMS_API)).sender_id).toBe('é'.repeat(40))
    })
  })

  test('C-MSG-39 D the server refuses what it can check: unknown provider, SID or number past the limits', async ({ operator }) => {
    const bad: Record<string, unknown>[] = [
      { provider: 'bogus' },
      { provider: '' },
      { provider: 'twilio', account_sid: 'a'.repeat(256) },
      { provider: 'twilio', from_number: '1'.repeat(51) },
      { provider: 'vonage', sender_id: 's'.repeat(51) },
    ]
    for (const body of bad) expect((await operator.raw('PUT', SMS_API, body)).status(), JSON.stringify(body).slice(0, 60)).toBe(400)
  })

  test('C-MSG-40 D the server refuses a negative daily send limit, a From Number that is not a phone number and a provider switch without the new secret', async ({ operator }) => {
    knownBug('PLT-047', 'the email and SMS config APIs store values the forms refuse or the server should clean: a padded host, a javascript: logo URL, a negative daily limit, a malformed From Number')
    await withSmsConfig(operator, async () => {
      await operator.api('PUT', SMS_API, { provider: 'twilio', account_sid: 'ACa', auth_token: secretValue('sms') })
      const statuses = [
        (await operator.raw('PUT', SMS_API, { provider: 'twilio', daily_send_limit: -5 })).status(),
        (await operator.raw('PUT', SMS_API, { provider: 'twilio', from_number: 'abc' })).status(),
        (await operator.raw('PUT', SMS_API, { provider: 'vonage', account_sid: 'k' })).status(),
      ]
      expect(statuses).toEqual([400, 400, 400])
    })
  })

  test('C-MSG-41 F double click Save Changes sends exactly one PUT', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.number('Daily Send Limit').fill('777')
      await expectExactlyOneWrite(page, SAVE, () => rapidClick(form.save), () => expect(toast(page, SAVED)).toBeVisible())
    })
  })

  test('C-MSG-42 G a 500 on save: the message is shown, the form keeps its values and is usable, nothing claims success', async ({ page }) => {
    await page.route(`**${SMS_API}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ConfigForm(page, 'sms')
    await form.open()
    await form.number('Daily Send Limit').fill('4242')
    await form.text('Auth Token').fill('kept-secret')
    await form.save.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, SAVED)).toHaveCount(0)
    await expect(page).toHaveURL(/\/messaging\/sms\/configure$/)
    await expect(form.number('Daily Send Limit')).toHaveValue('4242')
    await expect(form.text('Auth Token')).toHaveValue('kept-secret')
    await expect(form.save).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'sms form after a 500')
  })

  test('C-MSG-43 G a real 400 from the server: its reason is shown on the form', async ({ page, operator }) => {
    knownBug('UIX-286', 'the messaging configure forms show no error summary and show a server refusal only as a toast')
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      // The form checks 255 characters; 50 for the number. A 255-character value
      // is fine, so reach the server's rule with a Sender ID on a provider that hides it.
      await form.choose(form.select('SMS Provider *'), 'Vonage')
      await form.text('API Secret').fill(secretValue('sms'))
      await page.route(`**${SMS_API}`, async (route) => {
        if (route.request().method() !== 'PUT') return route.fallback()
        return route.continue({ postData: JSON.stringify({ ...route.request().postDataJSON(), provider: 'bogus' }) })
      })
      const res = await expectExactlyOneWrite(page, SAVE, () => form.save.click(), () => expect(toast(page, /one of: twilio/i)).toBeVisible())
      expect(res.status()).toBe(400)
      await expect(form.error('SMS Provider *')).toContainText(/one of/)
    })
  })

  test('C-MSG-44 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT', async ({ page, operator }) => {
    await withSmsConfig(operator, async (original) => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.number('Daily Send Limit').fill('9')
      await expectNoWrite(
        page,
        SAVE,
        async () => {
          const prompted = page.waitForEvent('dialog').then(async (d) => {
            expect(d.type()).toBe('beforeunload')
            await d.accept()
          })
          await page.reload()
          await prompted
        },
        () => expect(form.cancel).toBeVisible(),
      )
      await expect(form.number('Daily Send Limit')).toHaveValue(String(original.daily_send_limit))
      await form.number('Daily Send Limit').fill('10')
      await form.cancel.click()
      const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
      await dialog.getByRole('button', { name: 'Keep editing' }).click()
      await expect(form.number('Daily Send Limit')).toHaveValue('10')
      await page.getByRole('button', { name: 'Back to SMS Delivery' }).click()
      await dialog.getByRole('button', { name: 'Discard changes' }).click()
      await expect(page).toHaveURL(/\/messaging\?tab=sms$/)
      expect((await operator.api<SmsConfig>('GET', SMS_API)).daily_send_limit).toBe(original.daily_send_limit)

      await form.open()
      await form.number('Daily Send Limit').fill('11')
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      await expectNoWrite(page, SAVE, () => page.evaluate(() => history.back()), () => expect(page).toHaveURL(/\/messaging\/sms\/configure$/))
    })
  })

  test('C-MSG-45 K keyboard only: the provider select opens, moves and chooses with the keys and keeps focus; Enter saves', async ({ page, operator }) => {
    await withSmsConfig(operator, async () => {
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await form.select('SMS Provider *').focus()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('option', { name: 'Twilio', exact: true })).toBeFocused()
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('option', { name: 'AWS SNS', exact: true })).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('listbox')).toBeHidden()
      await expect(form.select('SMS Provider *')).toHaveText('AWS SNS')
      await expect(form.select('SMS Provider *')).toBeFocused()
      await form.text('Secret Access Key').fill(secretValue('sms'))
      await form.number('Daily Send Limit').fill('12')
      await form.number('Daily Send Limit').press('Enter')
      await expect(toast(page, SAVED)).toBeVisible()
      expect(await operator.api<SmsConfig>('GET', SMS_API)).toMatchObject({ provider: 'sns', daily_send_limit: 12 })
    })
  })

  test('C-MSG-46 K and L axe and raw-key scan: the delivery tab (empty and configured), the form, the form with errors, the discard dialog', async ({ page, operator }) => {
    await stubGet(page, SMS_API, NO_SMS_CONFIG)
    await page.goto('/messaging?tab=sms')
    await expect(page.getByRole('heading', { name: 'SMS delivery is not configured' })).toBeVisible()
    await expectAccessible(page, 'sms delivery, not configured', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'sms delivery, not configured')
    await page.unroute(`**${SMS_API}`)
    await withSmsConfig(operator, async () => {
      await operator.api('PUT', SMS_API, { provider: 'twilio', account_sid: 'ACscan', auth_token: secretValue('sms'), daily_send_limit: 100 })
      await page.goto('/messaging?tab=sms')
      await expect(page.getByText('ACscan').first()).toBeVisible()
      await expectAccessible(page, 'sms delivery tab', HEADER_KBD)
      await expectNoRawTranslationKeys(page, 'sms delivery tab')
      const form = new ConfigForm(page, 'sms')
      await form.open()
      await expectAccessible(page, 'sms configure form', HEADER_KBD)
      await expectNoRawTranslationKeys(page, 'sms configure form')
      await form.number('Daily Send Limit').fill('-1')
      await form.text('From Number').fill('12')
      await form.save.click()
      await expect(form.error('Daily Send Limit')).toBeVisible()
      await expectAccessible(page, 'sms configure form with errors', HEADER_KBD)
      await expectNoRawTranslationKeys(page, 'sms configure form with errors')
      await form.cancel.click()
      await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
      await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
      await expectNoRawTranslationKeys(page, 'discard dialog')
    })
  })
})
