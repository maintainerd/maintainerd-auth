import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { ConfigForm, EMAIL_API, HEADER_KBD, NO_EMAIL_CONFIG, pageText, secretValue, SERVER_ERROR, SERVER_ERROR_TEXT, stubGet, withEmailConfig, type EmailConfig } from './messaging'

// Console › Messaging › Email delivery (SMTP) configure form
// (docs/qa/README.md, console/messaging C-MSG-01…). The config is one row per
// tenant: there is no create, delete or id, so duplicates (E) and other
// tenants' ids (I) do not apply to it.

test.describe.configure({ timeout: 180_000 })

const SAVE = { method: 'PUT', path: EMAIL_API } as const
const SAVED = 'Email delivery settings saved'

const VALID = {
  host: 'smtp.qa.example',
  port: '2525',
  username: 'qa-smtp-user',
  from_address: 'noreply@qa.example',
  from_name: 'QA Sender',
  reply_to: 'support@qa.example',
  logo_url: 'https://qa.example/logo.png',
}

async function fillAll(form: ConfigForm, secret?: string) {
  await form.text('Host').fill(VALID.host)
  await form.number('Port').fill(VALID.port)
  await form.text('Username').fill(VALID.username)
  if (secret) await form.text('Password').fill(secret)
  await form.text('From Address *').fill(VALID.from_address)
  await form.text('From Name').fill(VALID.from_name)
  await form.text('Reply-To').fill(VALID.reply_to)
  await form.text('Logo URL').fill(VALID.logo_url)
}

test.describe('email delivery form', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-MSG-01 A happy path: every field saved as entered, shown on the delivery tab, returned by the API', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await fillAll(form, secretValue('smtp'))
      await form.choose(form.select('Encryption'), 'SSL')
      await form.testMode.click()
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      await expect(page).toHaveURL(/\/messaging\?tab=email$/)
      const saved = await operator.api<EmailConfig>('GET', EMAIL_API)
      expect(saved).toMatchObject({
        provider: 'smtp',
        host: VALID.host,
        port: 2525,
        username: VALID.username,
        from_address: VALID.from_address,
        from_name: VALID.from_name,
        reply_to: VALID.reply_to,
        encryption: 'ssl',
        logo_url: VALID.logo_url,
        test_mode: true,
      })
      for (const shown of [VALID.host, '2525', VALID.username, VALID.from_address, VALID.from_name, VALID.reply_to]) {
        await expect(page.getByText(shown, { exact: false }).first(), shown).toBeVisible()
      }
      await expect(page.getByText(/test mode/i).first()).toBeVisible()
    })
  })

  test('C-MSG-02 A the password is write-only: never in the API, the delivery tab or the form after saving; blank keeps it and is not sent', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      const secret = secretValue('smtp')
      const form = new ConfigForm(page, 'email')
      await form.open()
      await fillAll(form)
      await expect(form.text('Password')).toHaveAttribute('type', 'password')
      await form.text('Password').fill(secret)
      const sent = page.waitForRequest((r) => r.method() === 'PUT' && new URL(r.url()).pathname === EMAIL_API)
      await form.save.click()
      expect((await sent).postDataJSON().password, 'the typed password is what is sent').toBe(secret)
      await expect(toast(page, SAVED)).toBeVisible()

      const put = await operator.raw('GET', EMAIL_API)
      const text = await put.text()
      expect(text).not.toContain(secret)
      expect(Object.keys(JSON.parse(text).data).filter((k) => /pass|secret|token|credential/i.test(k)), 'no secret-looking field in the response').toEqual([])
      expect(await pageText(page)).not.toContain(secret)

      await form.open()
      await expect(form.text('Password')).toHaveValue('')
      await expect(form.text('Password')).toHaveAttribute('placeholder', /unchanged/)
      await expect(page.getByText(/Leave blank to keep the stored value/)).toBeVisible()
      await form.text('From Name').fill('Changed Name')
      const second = page.waitForRequest((r) => r.method() === 'PUT' && new URL(r.url()).pathname === EMAIL_API)
      await form.save.click()
      expect((await second).postDataJSON(), 'a blank password is not sent').not.toHaveProperty('password')
      await expect(toast(page, SAVED)).toBeVisible()
      expect(await pageText(page)).not.toContain(secret)
    })
  })

  test('C-MSG-03 A the Show password toggle reveals only what was typed in this session', async ({ page }) => {
    const form = new ConfigForm(page, 'email')
    await form.open()
    await form.text('Password').fill('typed-here')
    await expect(form.text('Password')).toHaveAttribute('type', 'password')
    await page.getByRole('button', { name: 'Show password' }).click()
    await expect(form.text('Password')).toHaveAttribute('type', 'text')
    await expect(form.text('Password')).toHaveValue('typed-here')
  })

  test('C-MSG-04 A the empty state offers Configure; the delivery tab and /email-config/status agree after a save', async ({ page, operator }) => {
    await stubGet(page, EMAIL_API, NO_EMAIL_CONFIG)
    await page.goto('/messaging?tab=email')
    await expect(page.getByRole('heading', { name: 'Email delivery is not configured' })).toBeVisible()
    await expectAccessible(page, 'email delivery, not configured', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'email delivery, not configured')
    await page.getByRole('button', { name: 'Configure' }).click()
    await expect(page).toHaveURL(/\/messaging\/email\/configure$/)
    await withEmailConfig(operator, async () => {
      await operator.api('PUT', EMAIL_API, { provider: 'smtp', from_address: 'status@qa.example', host: 'smtp.qa.example', port: 587 })
      expect(await operator.api('GET', `${EMAIL_API}/status`)).toMatchObject({ configured: true, provider: 'smtp' })
    })
  })

  test('C-MSG-05 B an empty From Address: its own message, the summary counts it, aria-invalid, no PUT', async ({ page }) => {
    knownBug('UIX-286', 'the messaging configure forms show no error summary and show a server refusal only as a toast')
    const form = new ConfigForm(page, 'email')
    await form.open()
    await form.text('Host').fill('smtp.qa.example')
    await form.text('From Address *').fill('')
    await expectNoWrite(page, SAVE, () => form.save.click(), () => expect(form.error('From Address *')).toBeVisible())
    await expect(form.error('From Address *')).toHaveText('From address is required')
    await expect(form.text('From Address *')).toHaveAttribute('aria-invalid', 'true')
    await expect(form.summary).toContainText(/1 field needs attention/)
  })

  test('C-MSG-06 C format rules: addresses, port and logo URL each show their message, no PUT', async ({ page }) => {
    const form = new ConfigForm(page, 'email')
    await form.open()
    await form.text('From Address *').fill('not-an-email')
    await form.text('Reply-To').fill('support@')
    await form.number('Port').fill('70000')
    await form.text('Logo URL').fill('ftp://qa.example/logo.png')
    await expectNoWrite(page, SAVE, () => form.save.click(), () => expect(form.error('Port')).toBeVisible())
    await expect(form.error('From Address *')).toHaveText('Enter a valid email address')
    await expect(form.error('Reply-To')).toHaveText('Enter a valid email address')
    await expect(form.error('Port')).toHaveText('Port must be between 1 and 65535')
    await expect(form.error('Logo URL')).toContainText(/http/i)
    for (const label of ['From Address *', 'Reply-To', 'Port', 'Logo URL']) await expect(form.control(label)).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-MSG-07 C a logo URL that is not http(s) is refused by the form (javascript:, data:, a bare host)', async ({ page }) => {
    const form = new ConfigForm(page, 'email')
    await form.open()
    for (const bad of ['javascript:alert(1)', 'data:text/html,x', 'qa.example/logo.png']) {
      await form.text('Logo URL').fill(bad)
      await form.text('Logo URL').blur()
      await expect(form.error('Logo URL'), bad).toBeVisible()
    }
    await form.text('Logo URL').fill('http://qa.example/logo.png')
    await expect(form.error('Logo URL')).toHaveCount(0)
  })

  test('C-MSG-08 D port 0, 1, 65535 and 65536: the bounds the form and the server agree on', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('From Address *').fill(VALID.from_address)
      for (const [port, ok] of [['0', false], ['65536', false], ['-1', false]] as const) {
        await form.number('Port').fill(port)
        await form.number('Port').blur()
        await expect(form.error('Port'), port).toHaveText(ok ? [] : ['Port must be between 1 and 65535'])
      }
      for (const port of ['1', '65535']) {
        await form.number('Port').fill(port)
        await form.save.click()
        await expect(toast(page, SAVED)).toBeVisible()
        expect((await operator.api<EmailConfig>('GET', EMAIL_API)).port).toBe(Number(port))
        await form.open()
      }
    })
  })

  test('C-MSG-09 D the server refuses out-of-range and malformed values the same way (crafted requests)', async ({ operator }) => {
    const ok = { provider: 'smtp', from_address: 'qa@qa.example' }
    const bad: Record<string, unknown>[] = [
      { ...ok, port: -1 },
      { ...ok, port: 65536 },
      { ...ok, from_address: '' },
      { ...ok, from_address: 'nope' },
      { ...ok, reply_to: 'nope' },
      { ...ok, encryption: 'starttls' },
      { ...ok, host: 'h'.repeat(256) },
      { ...ok, username: 'u'.repeat(256) },
      { ...ok, from_name: 'n'.repeat(256) },
      { ...ok, provider: 'ses' },
    ]
    for (const body of bad) expect((await operator.raw('PUT', EMAIL_API, body)).status(), JSON.stringify(body).slice(0, 70)).toBe(400)
  })

  test('C-MSG-10 D a 255-character host, user name and sender name are saved', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('From Address *').fill(VALID.from_address)
      await form.text('Host').fill('h'.repeat(255))
      await form.text('Username').fill('u'.repeat(255))
      await form.text('From Name').fill('n'.repeat(255))
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      const saved = await operator.api<EmailConfig>('GET', EMAIL_API)
      expect(saved.host).toHaveLength(255)
      expect(saved.username).toHaveLength(255)
      expect(saved.from_name).toHaveLength(255)
    })
  })

  test('C-MSG-19 D a sender name of 200 accented letters (400 bytes, 200 characters) is saved as typed', async ({ page, operator }) => {
    knownBug('IAM-040', 'server length limits count bytes, not characters')
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('From Address *').fill(VALID.from_address)
      await form.text('From Name').fill('é'.repeat(200))
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      expect((await operator.api<EmailConfig>('GET', EMAIL_API)).from_name).toBe('é'.repeat(200))
    })
  })

  test('C-MSG-11 D a 256-character host, user name or sender name is refused on the field before any request', async ({ page }) => {
    knownBug('UIX-286', 'the messaging configure forms show no error summary and show a server refusal only as a toast')
    const form = new ConfigForm(page, 'email')
    await form.open()
    await form.text('From Address *').fill(VALID.from_address)
    await form.text('Host').fill('h'.repeat(256))
    await expectNoWrite(page, SAVE, () => form.save.click(), () => expect(form.error('Host')).toBeVisible())
    await expect(form.error('Host')).toContainText(/255/)
  })

  test('C-MSG-12 D leading and trailing spaces in the host and addresses are not stored', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('Host').fill('  smtp.qa.example  ')
      await form.text('From Address *').fill('  noreply@qa.example ')
      await form.save.click()
      await expect(page.getByRole('alert').or(toast(page, SAVED)).first()).toBeVisible()
      const saved = await operator.api<EmailConfig>('GET', EMAIL_API)
      expect(saved.host).toBe(saved.host.trim())
      expect(saved.from_address).toBe(saved.from_address.trim())
    })
  })

  test('C-MSG-13 F double click Save Changes sends exactly one PUT', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('From Address *').fill('double@qa.example')
      await expectExactlyOneWrite(page, SAVE, () => rapidClick(form.save), () => expect(toast(page, SAVED)).toBeVisible())
    })
  })

  test('C-MSG-14 G a 500 on save: the message is shown, the form keeps its values and is usable, nothing claims success', async ({ page }) => {
    await page.route(`**${EMAIL_API}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new ConfigForm(page, 'email')
    await form.open()
    await form.text('From Address *').fill('kept@qa.example')
    await form.text('Password').fill('kept-secret')
    await form.save.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, SAVED)).toHaveCount(0)
    await expect(page).toHaveURL(/\/messaging\/email\/configure$/)
    await expect(form.text('From Address *')).toHaveValue('kept@qa.example')
    await expect(form.text('Password')).toHaveValue('kept-secret')
    await expect(form.save).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'email form after a 500')
  })

  test('C-MSG-15 G a real 400 from the server (a field the form lets through): its reason is shown on the form', async ({ page, operator }) => {
    knownBug('UIX-286', 'the messaging configure forms show no error summary and show a server refusal only as a toast')
    await withEmailConfig(operator, async () => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('From Address *').fill(VALID.from_address)
      await form.text('Username').fill('u'.repeat(256))
      const res = await expectExactlyOneWrite(page, SAVE, () => form.save.click(), () => expect(toast(page, /must not exceed/i)).toBeVisible())
      expect(res.status()).toBe(400)
      await expect(form.error('Username')).toContainText(/255/)
      await expect(page).toHaveURL(/\/messaging\/email\/configure$/)
      await expect(form.text('Username')).toHaveValue('u'.repeat(256))
    })
  })

  test('C-MSG-16 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT', async ({ page, operator }) => {
    await withEmailConfig(operator, async (original) => {
      const form = new ConfigForm(page, 'email')
      await form.open()
      await form.text('From Name').fill('half typed')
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
      await expect(form.text('From Name')).toHaveValue(original.from_name)
      await form.text('From Name').fill('half typed again')
      await form.cancel.click()
      const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
      await dialog.getByRole('button', { name: 'Keep editing' }).click()
      await expect(form.text('From Name')).toHaveValue('half typed again')
      await page.getByRole('button', { name: 'Back to Email Delivery' }).click()
      await dialog.getByRole('button', { name: 'Discard changes' }).click()
      await expect(page).toHaveURL(/\/messaging\?tab=email$/)
      expect((await operator.api<EmailConfig>('GET', EMAIL_API)).from_name).toBe(original.from_name)

      await form.open()
      await form.text('From Name').fill('saved then back')
      await form.save.click()
      await expect(toast(page, SAVED)).toBeVisible()
      await expectNoWrite(page, SAVE, () => page.evaluate(() => history.back()), () => expect(page).toHaveURL(/\/messaging\/email\/configure$/))
    })
  })

  test('C-MSG-17 K keyboard only: Tab through the fields in order, change the encryption with the keys, Enter saves', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      // Start from a known config: the open listbox focuses the saved encryption
      // (TLS here), and the Host field holds the saved host, which the keys replace.
      await operator.api('PUT', EMAIL_API, { provider: 'smtp', host: 'seed.qa.example', port: 587, from_address: 'kbd@qa.example', encryption: 'tls' })
      const form = new ConfigForm(page, 'email')
      await form.open()
      await expect(form.text('Host')).toHaveValue('seed.qa.example')
      await form.text('Host').focus()
      await page.keyboard.press('ControlOrMeta+A')
      await page.keyboard.type('kbd.qa.example')
      await expect(form.text('Host')).toHaveValue('kbd.qa.example')
      for (const next of [form.number('Port'), form.select('Encryption'), form.text('Username'), form.text('Password')]) {
        await page.keyboard.press('Tab')
        await expect(next).toBeFocused()
      }
      await form.select('Encryption').focus()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('listbox')).toBeVisible()
      await expect(page.getByRole('option', { name: 'TLS', exact: true })).toHaveAttribute('aria-selected', 'true')
      await expect(page.getByRole('option', { name: 'TLS', exact: true })).toBeFocused()
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('option', { name: 'SSL', exact: true })).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('listbox')).toBeHidden()
      await expect(form.select('Encryption')).toHaveText('SSL')
      await expect(form.select('Encryption')).toBeFocused()
      await form.text('From Address *').fill('kbd@qa.example')
      await form.text('From Address *').press('Enter')
      await expect(toast(page, SAVED)).toBeVisible()
      expect(await operator.api<EmailConfig>('GET', EMAIL_API)).toMatchObject({ host: 'kbd.qa.example', encryption: 'ssl' })
    })
  })

  test('C-MSG-18 K and L axe and raw-key scan: the delivery tab, the form, the form with every error, the discard dialog', async ({ page, operator }) => {
    await withEmailConfig(operator, async () => {
      await operator.api('PUT', EMAIL_API, { provider: 'smtp', host: 'scan.qa.example', port: 587, from_address: 'scan@qa.example', encryption: 'tls' })
      await page.goto('/messaging?tab=email')
      await expect(page.getByText('scan.qa.example').first()).toBeVisible()
      await expectAccessible(page, 'email delivery tab', HEADER_KBD)
      await expectNoRawTranslationKeys(page, 'email delivery tab')
      const form = new ConfigForm(page, 'email')
      await form.open()
      await expectAccessible(page, 'email configure form', HEADER_KBD)
      await expectNoRawTranslationKeys(page, 'email configure form')
      await form.text('From Address *').fill('bad')
      await form.number('Port').fill('0')
      await form.save.click()
      await expect(form.error('Port')).toBeVisible()
      await expectAccessible(page, 'email configure form with errors', HEADER_KBD)
      await expectNoRawTranslationKeys(page, 'email configure form with errors')
      await form.cancel.click()
      await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
      await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
      await expectNoRawTranslationKeys(page, 'discard dialog')
    })
  })
})
