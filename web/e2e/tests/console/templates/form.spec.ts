import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { EMAIL, HEADER_KBD, idOf, SERVER_ERROR, SERVER_ERROR_TEXT, SMS, TemplateForm, getTemplate, withTemplate, type Kind } from './templates'

// Console › Email and SMS templates › the edit form
// (docs/qa/README.md, console/templates C-TPL-01…). Templates are seeded per
// tenant: there is no create and no delete, and the name is read-only, so the
// duplicate case (E) does not apply.

test.describe.configure({ timeout: 180_000 })

const put = (kind: Kind, id: string) => ({ method: 'PUT', path: `${kind.api}/${id}` }) as const

/** Values that satisfy every client and server rule. */
const VALID: Record<Kind['key'], Record<string, string>> = {
  email: { subject: 'QA subject line', body_html: '<p>QA html body {{.LogoURL}}</p>', body_plain: 'QA plain body' },
  sms: { description: 'QA description', message: 'QA message' },
}

/** The text field every kind has with a plain single-line input. */
const SHORT: Record<Kind['key'], { label: string; key: string }> = {
  email: { label: 'Subject', key: 'subject' },
  sms: { label: 'Description', key: 'description' },
}

// Case ids: email 01–29, SMS 30–59.
const idFor = (kind: Kind, n: number) => `C-TPL-${String(kind.key === 'email' ? n : 30 + n).padStart(2, '0')}`

for (const kind of [EMAIL, SMS]) {
  test.describe(`${kind.label} form`, () => {
    test.beforeEach(async ({ page, admin }) => {
      await signInToConsole(page, admin)
    })

    test(`${idFor(kind, 1)} A happy path: every field saved as entered, the list shows the status`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        for (const f of kind.fields) await form.set(f.label, VALID[kind.key][f.key])
        await form.chooseStatus('Inactive')
        await form.update.click()
        await expect(toast(page, kind.updated)).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/branding\\?tab=${kind.tab}`))
        const saved = await getTemplate(operator, kind, original.name)
        expect(saved.status).toBe('inactive')
        for (const f of kind.fields) expect(saved[f.key], f.key).toBe(VALID[kind.key][f.key])
        await page.goto(`/branding?tab=${kind.tab}&search=${encodeURIComponent(original.name)}`)
        await expect(page.getByRole('row').filter({ hasText: original.name })).toContainText('Inactive')
      })
    })

    test(`${idFor(kind, 2)} A the name is read-only and the edit keeps what was not touched`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await expect(form.name).toBeDisabled()
        await expect(form.name).toHaveValue(original.name)
        const short = SHORT[kind.key]
        await form.set(short.label, 'only this changed')
        await form.update.click()
        await expect(toast(page, kind.updated)).toBeVisible()
        const saved = await getTemplate(operator, kind, original.name)
        expect(saved[short.key]).toBe('only this changed')
        for (const f of kind.fields.filter((x) => x.key !== short.key)) expect(saved[f.key], f.key).toBe(original[f.key])
        expect(saved.status).toBe(original.status)
      })
    })

    test(`${idFor(kind, 5)} B required fields empty: one error each, summary, aria-invalid, no PUT`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const form = new TemplateForm(page, kind)
      await form.open(idOf(kind, t))
      for (const f of kind.fields) await form.set(f.label, '')
      await expectNoWrite(page, put(kind, idOf(kind, t)), () => form.update.click(), () => expect(form.summary).toBeVisible())
      for (const f of kind.fields) {
        await expect(form.error(f.label), f.label).toHaveText(f.required)
        await expect(form.field(f.label)).toHaveAttribute('aria-invalid', 'true')
      }
      await expect(form.summary).toContainText(new RegExp(`${kind.fields.length} fields need attention`))
      await expectNoRawTranslationKeys(page, `${kind.key} template form with every error`)
    })

    test(`${idFor(kind, 6)} C the short field needs 3 characters; 2 is refused, 3 is accepted`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const form = new TemplateForm(page, kind)
      await form.open(idOf(kind, t))
      const short = SHORT[kind.key]
      await form.set(short.label, 'ab')
      await expectNoWrite(page, put(kind, idOf(kind, t)), () => form.update.click(), () => expect(form.error(short.label)).toBeVisible())
      await expect(form.error(short.label)).toContainText(/at least 3 characters/)
      await form.set(short.label, 'abc')
      await expect(form.error(short.label)).toHaveCount(0)
    })

    test(`${idFor(kind, 7)} D unicode and emoji are saved as typed (counted in characters, not bytes)`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        const short = SHORT[kind.key]
        const text = 'Café ☕ 日本語 — 你好 😀 {{.OTP}}'
        await form.set(short.label, text)
        await form.update.click()
        await expect(toast(page, kind.updated)).toBeVisible()
        expect((await getTemplate(operator, kind, original.name))[short.key]).toBe(text)
        // And back out on the form: nothing is double-encoded.
        await form.open(idOf(kind, original))
        await expect(form.field(short.label)).toHaveValue(text)
      })
    })

    test(`${idFor(kind, 8)} D a whitespace-only body is refused on the form, nothing is sent`, async ({ page, operator }) => {
      knownBug('UIX-253', 'the template forms accept whitespace-only content and the email subject has no maximum')
      const body = kind.fields[kind.fields.length - 1]
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await form.set(body.label, '     ')
        await expectNoWrite(page, put(kind, idOf(kind, original)), () => form.update.click(), () => expect(form.summary).toBeVisible())
        await expect(form.error(body.label)).toBeVisible()
      })
    })

    test(`${idFor(kind, 10)} A one success toast per save (the hook and the page both announce it)`, async ({ page, operator }) => {
      knownBug('UIX-254', 'saving a template shows the success toast twice')
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await form.set(SHORT[kind.key].label, 'one toast')
        await form.update.click()
        await expect(toast(page, kind.updated)).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/branding\\?tab=${kind.tab}`))
        await expect(page.locator('.Toastify__toast').filter({ hasText: kind.updated })).toHaveCount(1)
      })
    })

    test(`${idFor(kind, 9)} D the server saves a very large body and returns it unchanged`, async ({ page, operator }) => {
      const big = kind.fields[kind.fields.length - 1]
      const body = `${'0123456789'.repeat(10_000)}`
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await form.set(big.label, body)
        await form.update.click()
        await expect(toast(page, kind.updated)).toBeVisible()
        expect((await getTemplate(operator, kind, original.name))[big.key]).toHaveLength(body.length)
      })
    })

    test(`${idFor(kind, 12)} F double click Update Template sends exactly one PUT`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await form.set(SHORT[kind.key].label, 'saved once')
        await expectExactlyOneWrite(page, put(kind, idOf(kind, original)), () => rapidClick(form.update), () => expect(toast(page, kind.updated)).toBeVisible())
      })
    })

    test(`${idFor(kind, 13)} G a 500 on save: the error is shown, the form keeps the edit and is usable again`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      await page.route(`**${kind.api}/${idOf(kind, t)}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
      const form = new TemplateForm(page, kind)
      await form.open(idOf(kind, t))
      await form.set(SHORT[kind.key].label, 'not saved')
      await form.update.click()
      await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
      await expect(toast(page, kind.updated)).toHaveCount(0)
      await expect(page).toHaveURL(/\/edit$/)
      await expect(form.field(SHORT[kind.key].label)).toHaveValue('not saved')
      await expect(form.update).toBeEnabled()
      await expectNoRawTranslationKeys(page, `${kind.key} template form after a 500`)
    })

    test(`${idFor(kind, 14)} G a real 400 from the server: its reason is shown, the form keeps the edit, nothing is saved`, async ({ page, operator }) => {
      // The server's own rule, reached with a body the client let through: the
      // required body field is blanked on its way out.
      const required = kind.serverRequired
      await withTemplate(operator, kind, async (original) => {
        await page.route(`**${kind.api}/${idOf(kind, original)}`, async (route) => {
          if (route.request().method() !== 'PUT') return route.fallback()
          const body = JSON.parse(route.request().postData() ?? '{}')
          body[required.key] = ''
          return route.continue({ postData: JSON.stringify(body) })
        })
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await form.set(SHORT[kind.key].label, 'will be refused')
        const res = await expectExactlyOneWrite(page, put(kind, idOf(kind, original)), () => form.update.click(), () => expect(toast(page, /is required/i)).toBeVisible())
        expect(res.status()).toBe(400)
        await expect(toast(page, kind.updated)).toHaveCount(0)
        await expect(page).toHaveURL(/\/edit$/)
        await expect(form.field(SHORT[kind.key].label)).toHaveValue('will be refused')
        expect((await getTemplate(operator, kind, original.name))[required.key]).toBe(original[required.key])
      })
    })

    test(`${idFor(kind, 15)} G an unknown template id shows the not-found state, no crash, no raw keys`, async ({ page }) => {
      for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
        await page.goto(`/branding/${kind.tab}/${id}/edit`)
        await expect(page.getByRole('heading', { name: /not found/i })).toBeVisible()
        await expect(page.getByRole('button', { name: 'Update Template' })).toHaveCount(0)
        await expectNoRawTranslationKeys(page, `${kind.key} template edit of ${id}`)
        await page.goto(`/branding/${kind.tab}/${id}`)
        await expect(page.getByRole('heading', { name: /not found/i })).toBeVisible()
      }
    })

    test(`${idFor(kind, 16)} J reload mid-edit asks first and drops the edit; Back asks Keep editing or Discard`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const form = new TemplateForm(page, kind)
      await form.open(idOf(kind, t))
      const short = SHORT[kind.key]
      await form.set(short.label, 'half typed')
      await expectNoWrite(
        page,
        put(kind, idOf(kind, t)),
        async () => {
          const prompted = page.waitForEvent('dialog').then(async (d) => {
            expect(d.type()).toBe('beforeunload')
            await d.accept()
          })
          await page.reload()
          await prompted
        },
        () => expect(form.update).toBeEnabled(),
      )
      await expect(form.field(short.label)).toHaveValue(t[short.key])
      await form.set(short.label, 'half typed again')
      await form.cancel.click()
      const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
      await dialog.getByRole('button', { name: 'Keep editing' }).click()
      await expect(form.field(short.label)).toHaveValue('half typed again')
      await page.getByRole('button', { name: `Back to ${kind.key === 'email' ? 'Email' : 'SMS'} Templates` }).click()
      await dialog.getByRole('button', { name: 'Discard changes' }).click()
      await expect(page).toHaveURL(new RegExp(`/branding\\?tab=${kind.tab}`))
      expect((await getTemplate(operator, kind, t.name))[short.key]).toBe(t[short.key])
    })

    test(`${idFor(kind, 17)} J after saving, browser Back sends no second PUT and a clean Cancel leaves without a prompt`, async ({ page, operator }) => {
      knownBug('UIX-258', 'the edit form reopened by the browser Back after a save is dirty: Cancel asks to discard changes that were never made')
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        await form.set(SHORT[kind.key].label, 'saved then back')
        await form.update.click()
        await expect(toast(page, kind.updated)).toBeVisible()
        await expectNoWrite(page, put(kind, idOf(kind, original)), () => page.evaluate(() => history.back()), () => expect(page).toHaveURL(/\/edit$/))
        await expect(form.update).toBeEnabled()
        await expect(form.field(SHORT[kind.key].label)).toHaveValue('saved then back')
        // The success toasts of the save sit over the buttons until they close.
        await page.mouse.move(0, 0) // a pointer over a toast keeps it open
        await expect(page.locator('.Toastify__toast')).toHaveCount(0, { timeout: 20_000 })
        await form.cancel.click()
        await expect(page).toHaveURL(new RegExp(`/branding\\?tab=${kind.tab}`))
      })
    })

    test(`${idFor(kind, 18)} K keyboard only: Tab through the fields, change one, Enter on Update Template`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        const form = new TemplateForm(page, kind)
        await form.open(idOf(kind, original))
        const short = SHORT[kind.key]
        await form.field(short.label).focus()
        await page.keyboard.press('ControlOrMeta+A')
        await page.keyboard.type('typed by keyboard')
        await page.keyboard.press('Tab')
        await expect(form.status).toBeFocused()
        for (const f of kind.fields.filter((x) => x.key !== short.key)) {
          await page.keyboard.press('Tab')
          await expect(form.field(f.label)).toBeFocused()
        }
        await form.update.focus()
        await page.keyboard.press('Enter')
        await expect(toast(page, kind.updated)).toBeVisible()
        expect((await getTemplate(operator, kind, original.name))[short.key]).toBe('typed by keyboard')
      })
    })

    test(`${idFor(kind, 19)} K keyboard only: the status select opens, moves and chooses with the keys and keeps focus`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const form = new TemplateForm(page, kind)
      await form.open(idOf(kind, t))
      await form.status.focus()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('listbox')).toBeHidden()
      await expect(form.status).toHaveText('Inactive')
      await expect(form.status).toBeFocused()
    })

    test(`${idFor(kind, 20)} K and L axe scan and raw-key scan: the form, with every error shown, and the discard dialog`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const form = new TemplateForm(page, kind)
      await form.open(idOf(kind, t))
      await expectAccessible(page, `${kind.key} template form`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `${kind.key} template form`)
      for (const f of kind.fields) await form.set(f.label, '')
      await form.update.click()
      await expect(form.summary).toBeVisible()
      await expectAccessible(page, `${kind.key} template form with errors`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `${kind.key} template form with errors`)
      await form.cancel.click()
      await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
      await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
      await expectNoRawTranslationKeys(page, 'discard dialog')
    })
  })
}

// --- email-only rules ---------------------------------------------------------

test.describe('email template subject', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TPL-03 D a subject of 255 characters is saved (the server limit)', async ({ page, operator }) => {
    await withTemplate(operator, EMAIL, async (original) => {
      const form = new TemplateForm(page, EMAIL)
      await form.open(idOf(EMAIL, original))
      await form.set('Subject', 'a'.repeat(255))
      await form.update.click()
      await expect(toast(page, EMAIL.updated)).toBeVisible()
      expect((await getTemplate(operator, EMAIL, original.name)).subject).toHaveLength(255)
    })
  })

  test('C-TPL-21 D a subject of 256 characters is refused on the field before any request', async ({ page, operator }) => {
    knownBug('UIX-253', 'the template forms accept whitespace-only content and the email subject has no maximum')
    const t = await getTemplate(operator, EMAIL, EMAIL.reader)
    const form = new TemplateForm(page, EMAIL)
    await form.open(idOf(EMAIL, t))
    await form.set('Subject', 'b'.repeat(256))
    await expectNoWrite(page, put(EMAIL, idOf(EMAIL, t)), () => form.update.click(), () => expect(form.error('Subject')).toBeVisible())
    await expect(form.error('Subject')).toContainText(/255/)
  })

  test('C-TPL-04 D 255 emoji (four bytes each) are 255 characters: saved; 256 refused by the server with its own message', async ({ page, operator }) => {
    knownBug('IAM-040', 'server length limits count bytes, not characters')
    await withTemplate(operator, EMAIL, async (original) => {
      const form = new TemplateForm(page, EMAIL)
      await form.open(idOf(EMAIL, original))
      await form.set('Subject', '😀'.repeat(255))
      await form.update.click()
      await expect(toast(page, EMAIL.updated)).toBeVisible()
      expect([...(await getTemplate(operator, EMAIL, original.name)).subject]).toHaveLength(255)
      const res = await operator.raw('PUT', `${EMAIL.api}/${idOf(EMAIL, original)}`, { subject: '😀'.repeat(256), body_html: '<p>x</p>', body_plain: 'x', status: 'active' })
      expect(res.status()).toBe(400)
      expect(await res.text()).toContain('between 1 and 255')
    })
  })

  test('C-TPL-22 C the server refuses a body that is not a valid template (an unclosed action would break every send)', async ({ page, operator }) => {
    knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
    await withTemplate(operator, EMAIL, async (original) => {
      const form = new TemplateForm(page, EMAIL)
      await form.open(idOf(EMAIL, original))
      await form.set('HTML Content', '<p>Hello {{.Unclosed</p>')
      await form.update.click()
      await expect(toast(page, /invalid|syntax|template/i).first()).toBeVisible()
      await expect(toast(page, EMAIL.updated)).toHaveCount(0)
      expect((await getTemplate(operator, EMAIL, original.name)).body_html).toBe(original.body_html)
    })
  })

  test('C-TPL-23 D a whitespace-only subject is refused (it would send mail with a blank subject line)', async ({ page, operator }) => {
    knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
    await withTemplate(operator, EMAIL, async (original) => {
      const form = new TemplateForm(page, EMAIL)
      await form.open(idOf(EMAIL, original))
      await form.set('Subject', '     ')
      await expectNoWrite(page, put(EMAIL, idOf(EMAIL, original)), () => form.update.click(), () => expect(form.error('Subject')).toBeVisible())
    })
  })
})

test.describe('SMS template message', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TPL-51 C the server refuses a message that is not a valid template ({{.OTP is stored today)', async ({ page, operator }) => {
    knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
    await withTemplate(operator, SMS, async (original) => {
      const form = new TemplateForm(page, SMS)
      await form.open(idOf(SMS, original))
      await form.set('Message', 'Your code is {{.OTP')
      await form.update.click()
      await expect(toast(page, /invalid|syntax|template/i).first()).toBeVisible()
      expect((await getTemplate(operator, SMS, original.name)).message).toBe(original.message)
    })
  })

  test('C-TPL-52 D the message field counts characters, not bytes, and the server keeps them all', async ({ page, operator }) => {
    await withTemplate(operator, SMS, async (original) => {
      const form = new TemplateForm(page, SMS)
      await form.open(idOf(SMS, original))
      await form.set('Message', '日本語😀'.repeat(10))
      await form.update.click()
      await expect(toast(page, SMS.updated)).toBeVisible()
      expect([...(await getTemplate(operator, SMS, original.name)).message]).toHaveLength(40)
      // The counter is the UTF-16 length, which is what a carrier's UCS-2 segment limit counts.
      await page.goto(`/branding/sms-templates/${idOf(SMS, original)}`)
      await expect(page.getByText(`${'日本語😀'.repeat(10).length} characters`)).toBeVisible()
    })
  })

  test('C-TPL-53 D the server bounds an SMS message (a text over the carrier limit is refused, not stored)', async ({ operator }) => {
    knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
    await withTemplate(operator, SMS, async (original) => {
      const res = await operator.raw('PUT', `${SMS.api}/${idOf(SMS, original)}`, { description: 'long', message: 'm'.repeat(5000), status: 'active' })
      expect(res.status()).toBe(400)
    })
  })
})
