import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { ConfigPage, HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT, SETTINGS, swallowWrites, withSetting, type NumberField, type Setting } from './security'

// Console › Security › the seven configure pages (docs/qa/README.md,
// console/security C-SEC-20…). One row per tenant each: no create, delete or
// id, so duplicates (E) and other tenants' ids (I) do not apply to them. Every
// write holds the setting's lock, changes only `benign`, and puts the row back.

test.describe.configure({ timeout: 120_000 })

/** The row without the columns a save changes by itself. */
function withoutTimestamps(row: Record<string, unknown>): Record<string, unknown> {
  return Object.fromEntries(Object.entries(row).filter(([key]) => key !== 'created_at' && key !== 'updated_at'))
}

const put = (s: Setting) => ({ method: 'PUT', path: s.api }) as const

/** The field's spinbutton, found by its label. */
function field(page: ConfigPage, f: NumberField) {
  return page.number(f.label)
}

/** A value just inside and just outside each client bound. */
function boundaries(f: NumberField) {
  const out: { value: number; ok: boolean }[] = []
  if (f.client.min !== undefined) out.push({ value: f.client.min - 1, ok: false }, { value: f.client.min, ok: true })
  if (f.client.max !== undefined) out.push({ value: f.client.max, ok: true }, { value: f.client.max + 1, ok: false })
  return out
}

SETTINGS.forEach((setting, index) => {
  const base = 20 + index * 10
  const id = (n: number) => `C-SEC-${base + n}`

  test.describe(`${setting.tabLabel} configure page`, () => {
    test.beforeEach(async ({ page, admin }) => {
      await signInToConsole(page, admin)
    })

    test(`${id(1)} A happy path: change ${setting.benign.label}, saved, shown on the view tab, nothing else changes`, async ({ page, operator }) => {
      await withSetting(operator, setting, async (original) => {
        const form = new ConfigPage(page, setting)
        await form.open()
        await form.number(setting.benign.label).fill(String(setting.benign.value))
        await form.save.click()
        await expect(toast(page, setting.saved)).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/security\\?tab=${setting.tab}$`))
        const saved = await operator.api<Record<string, unknown>>('GET', setting.api)
        expect(saved[setting.benign.key]).toBe(setting.benign.value)
        const before = withoutTimestamps(original)
        const after = withoutTimestamps(saved)
        expect({ ...after, [setting.benign.key]: before[setting.benign.key] }, 'only the edited field changed').toEqual(before)
        await expect(page.getByRole('tabpanel')).toContainText(String(setting.benign.value))
      })
    })

    test(`${id(2)} B a cleared number field is refused with its own message: summary, aria-invalid, no PUT`, async ({ page, operator }) => {
      knownBug('UIX-263', 'a cleared number field on the security forms is turned into a number (0 or 1) and saved, instead of being refused as required')
      await withSetting(operator, setting, async () => {
        await swallowWrites(page, setting)
        const form = new ConfigPage(page, setting)
        await form.open()
        await form.number(setting.benign.label).fill('')
        await expectNoWrite(page, put(setting), () => form.save.click(), () => expect(form.summary).toBeVisible())
        await expect(form.error(setting.benign.label)).toBeVisible()
        await expect(form.number(setting.benign.label)).toHaveAttribute('aria-invalid', 'true')
        await expect(form.summary).toContainText(/1 field needs attention/)
      })
    })

    test(`${id(3)} C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT)`, async ({ page, operator }) => {
      if (setting.id !== 'token') knownBug('UIX-263', 'the security forms coerce or ignore number input: a cleared or below-minimum value becomes 0 or 1 and is saved, and an error does not clear when the value is fixed')
      await withSetting(operator, setting, async () => {
        await swallowWrites(page, setting)
        const form = new ConfigPage(page, setting)
        await form.open()
        for (const f of setting.numbers) {
          for (const { value } of boundaries(f).filter((b) => !b.ok)) {
            await field(form, f).fill(String(value))
            await expectNoWrite(page, put(setting), () => form.save.click(), () => expect(form.error(f.label), `${f.label} = ${value}`).toBeVisible())
            await expect(field(form, f)).toHaveAttribute('aria-invalid', 'true')
            await field(form, f).fill(String(f.client.min ?? 1))
          }
        }
      })
    })

    test(`${id(4)} F double click Save Changes sends exactly one PUT`, async ({ page, operator }) => {
      await withSetting(operator, setting, async () => {
        const form = new ConfigPage(page, setting)
        await form.open()
        await form.number(setting.benign.label).fill(String(setting.benign.value))
        await expectExactlyOneWrite(page, put(setting), () => rapidClick(form.save), () => expect(toast(page, setting.saved)).toBeVisible())
      })
    })

    test(`${id(5)} G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success`, async ({ page }) => {
      await page.route(`**${setting.api}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
      const form = new ConfigPage(page, setting)
      await form.open()
      await form.number(setting.benign.label).fill(String(setting.benign.value))
      await form.save.click()
      await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
      await expect(toast(page, setting.saved)).toHaveCount(0)
      await expect(page).toHaveURL(new RegExp(`/security/${setting.id}/configure$`))
      await expect(form.number(setting.benign.label)).toHaveValue(String(setting.benign.value))
      await expect(form.save).toBeEnabled()
      await expectNoRawTranslationKeys(page, `${setting.tabLabel} after a 500`)
    })

    test(`${id(6)} J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT`, async ({ page, operator }) => {
      await withSetting(operator, setting, async (original) => {
        const form = new ConfigPage(page, setting)
        await form.open()
        await form.number(setting.benign.label).fill(String(setting.benign.value))
        await expectNoWrite(
          page,
          put(setting),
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
        await expect(form.number(setting.benign.label)).toHaveValue(String(original[setting.benign.key]))
        await form.number(setting.benign.label).fill(String(setting.benign.value))
        await form.cancel.click()
        const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
        await dialog.getByRole('button', { name: 'Keep editing' }).click()
        await expect(form.number(setting.benign.label)).toHaveValue(String(setting.benign.value))
        await page.getByRole('button', { name: new RegExp(`^Back to `) }).first().click()
        await dialog.getByRole('button', { name: 'Discard changes' }).click()
        await expect(page).toHaveURL(new RegExp(`/security\\?tab=${setting.tab}$`))
        expect((await operator.api<Record<string, unknown>>('GET', setting.api))[setting.benign.key]).toBe(original[setting.benign.key])

        await form.open()
        await form.number(setting.benign.label).fill(String(setting.benign.value))
        await form.save.click()
        await expect(toast(page, setting.saved)).toBeVisible()
        await expectNoWrite(page, put(setting), () => page.evaluate(() => history.back()), () => expect(page).toHaveURL(new RegExp(`/security/${setting.id}/configure$`)))
      })
    })

    test(`${id(7)} K keyboard only: reach the field with Tab, type, Enter saves`, async ({ page, operator }) => {
      await withSetting(operator, setting, async () => {
        const form = new ConfigPage(page, setting)
        await form.open()
        const target = form.number(setting.benign.label)
        await page.getByRole('button', { name: new RegExp('^Back to ') }).first().focus()
        for (let i = 0; i < 40 && !(await target.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
        await expect(target).toBeFocused()
        await page.keyboard.press('ControlOrMeta+A')
        await page.keyboard.type(String(setting.benign.value))
        await page.keyboard.press('Enter')
        await expect(toast(page, setting.saved)).toBeVisible()
        expect((await operator.api<Record<string, unknown>>('GET', setting.api))[setting.benign.key]).toBe(setting.benign.value)
      })
    })

    test(`${id(8)} K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog`, async ({ page }) => {
      const form = new ConfigPage(page, setting)
      const opts = HEADER_KBD
      await page.goto(`/security?tab=${setting.tab}`)
      await expect(page.getByRole('tabpanel', { name: setting.tabLabel })).toBeVisible()
      await expect(page.getByText('Loading')).toHaveCount(0)
      await expectAccessible(page, `/security?tab=${setting.tab}`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `/security?tab=${setting.tab}`)
      await form.open()
      await expectAccessible(page, `/security/${setting.id}/configure`, opts)
      await expectNoRawTranslationKeys(page, `/security/${setting.id}/configure`)
      // The state with a refusal on screen: the server's 400 (stubbed) as a toast, the form still filled.
      await page.route(`**${setting.api}`, (route) =>
        route.request().method() === 'PUT'
          ? route.fulfill({ status: 400, json: { success: false, error: 'Validation failed', details: { [setting.benign.key]: 'must be within the allowed range' } } })
          : route.fallback(),
      )
      await form.number(setting.benign.label).fill(String(setting.benign.value))
      await form.save.click()
      await expect(toast(page, /Validation failed|allowed range/i).first()).toBeVisible()
      await expectNoRawTranslationKeys(page, `/security/${setting.id}/configure with the refusal toast`)
      await page.locator('.Toastify__close-button').first().click()
      await expect(page.locator('.Toastify__toast')).toHaveCount(0)
      await expectAccessible(page, `/security/${setting.id}/configure after a refusal`, opts)
      await expectNoRawTranslationKeys(page, `/security/${setting.id}/configure after a refusal`)
      await form.number(setting.benign.label).fill(String(setting.benign.value + 2))
      await form.cancel.click()
      await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
      await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
      await expectNoRawTranslationKeys(page, 'discard dialog')
    })

    test(`${id(9)} D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value`, async ({ operator }) => {
      await withSetting(operator, setting, async () => {
        for (const f of setting.numbers) {
          const refused: number[] = []
          if (f.server.min !== undefined) refused.push(f.server.min - 1)
          if (f.server.max !== undefined) refused.push(f.server.max + 1)
          for (const value of refused) {
            expect((await operator.raw('PUT', setting.api, { [f.key]: value })).status(), `${f.key} = ${value}`).toBe(400)
          }
        }
        for (const value of [-1, 1.5, 'x']) {
          expect((await operator.raw('PUT', setting.api, { [setting.benign.key]: value })).status(), `${setting.benign.key} = ${JSON.stringify(value)}`).toBe(400)
        }
        // Only fields that cannot disturb another spec have a limit written (NumberField.safe).
        // The minimums first, then the maximums in the opposite order: min_length may not pass
        // max_length, nor a step-up threshold the block threshold, on the way.
        for (const bound of ['min', 'max'] as const) {
          const fields = setting.numbers.filter((f) => f.safe)
          for (const f of bound === 'min' ? fields : [...fields].reverse()) {
            const value = f.server[bound]
            if (value === undefined) continue
            const res = await operator.raw('PUT', setting.api, { [f.key]: value })
            expect(res.status(), `${f.key} = ${value} → ${await res.text()}`).toBe(200)
            expect((await operator.api<Record<string, unknown>>('GET', setting.api))[f.key], f.key).toBe(value)
          }
        }
      })
    })

    test(`${id(0)} D a value that cannot be stored (2147483648) is refused on ${setting.benign.label}`, async ({ operator }) => {
      const f = setting.numbers.find((n) => n.key === setting.benign.key)!
      if (f.server.max === undefined) knownBug('PLT-048', 'security settings without a maximum accept any number, however large (2147483648 hours of lockout reset, 2147483648 sessions)')
      await withSetting(operator, setting, async () => {
        expect((await operator.raw('PUT', setting.api, { [setting.benign.key]: 2 ** 31 })).status()).toBe(400)
      })
    })
  })
})
