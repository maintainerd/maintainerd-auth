import type { Locator } from '@playwright/test'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { IDENTITY_API } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { brandingByName, BrandingForm, CREATE, getBranding, HEADER_KBD, PNG_1X1, seedBranding, SERVER_ERROR, SERVER_ERROR_TEXT, slug, update } from './branding'

// Console › Branding › the template form (docs/qa/README.md, console/branding C-BRD-01…).

test.describe.configure({ timeout: 120_000 })

test.describe('create branding template', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-BRD-01 happy path: every text field, saved as entered; the template starts inactive', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-full', 40)
    await form.name.fill(name)
    await form.company.fill('QA Company')
    await form.useLink('Logo', 'Browser tab icon')
    await form.logoUrl.fill('https://example.com/logo.svg')
    await form.favicon.fill('https://example.com/favicon.ico')
    await form.open('Console app')
    await form.consoleLabel.fill('QA Console')
    await form.consoleDetail.fill('QA detail')
    await form.open('Links')
    await form.support.fill('https://example.com/support')
    await form.privacy.fill('https://example.com/privacy')
    await form.terms.fill('https://example.com/terms')
    await form.create.click()
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    const saved = await brandingByName(operator, name)
    expect(saved).toMatchObject({
      name,
      company_name: 'QA Company',
      logo_url: 'https://example.com/logo.svg',
      logo_label: 'QA Console',
      logo_detail: 'QA detail',
      favicon_url: 'https://example.com/favicon.ico',
      support_url: 'https://example.com/support',
      privacy_policy_url: 'https://example.com/privacy',
      terms_of_service_url: 'https://example.com/terms',
      is_system: false,
      is_active: false,
      layout: 'centered',
    })
    await expect(page).not.toHaveURL(/\/create$/)
  })

  test('C-BRD-02 happy path with defaults: only a name; the console label defaults, nothing else is invented', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-min', 40)
    await form.name.fill(name)
    await form.create.click()
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    const saved = (await brandingByName(operator, name))!
    expect(saved).toMatchObject({ company_name: '', logo_url: '', favicon_url: '', is_active: false })
    expect(saved.show_logo_label).toBe(true)
  })

  test('C-BRD-03 required: an empty name shows its error and the summary, sends nothing', async ({ page }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.errorOf(form.name)).toHaveText('Name is required')
    await expect(form.summary).toContainText(/1 field needs attention/)
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
    await form.name.fill('   ')
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.errorOf(form.name)).toBeVisible())
  })

  test('C-BRD-04 invalid formats: every address field refuses a non-http(s) address on the field, no request; the section with the mistake opens', async ({ page }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-urls', 40))
    const refuses = async (field: Locator, section: 'Images' | 'Links') => {
      for (const bad of ['ftp://example.com/x', 'javascript:alert(1)', 'example.com/logo.png']) {
        await field.fill(bad)
        await field.blur()
        await expect(form.errorOf(field), `${bad}`).toBeVisible()
      }
      await form.open('Console app')
      await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
      await expect(form.section(section)).toHaveAttribute('aria-expanded', 'true')
      await field.fill('https://example.com/ok')
      await field.blur()
      await expect(form.errorOf(field)).toHaveCount(0)
    }
    for (const image of ['Logo', 'Logo on dark backgrounds', 'Browser tab icon', 'User card picture'] as const) {
      await form.useLink(image)
      await refuses(form.link(image), 'Images')
    }
    await form.open('Links')
    for (const field of [form.support, form.privacy, form.terms]) await refuses(field, 'Links')
  })

  test('C-BRD-05 pictures: only PNG, JPG, WebP or GIF up to 2 MB; an uploaded one is saved, shown and served to everyone', async ({ page, browser, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    await form.open('Images')
    const logo = form.image('Logo')
    await logo.getByRole('button', { name: 'Change' }).click()
    const file = logo.locator('input[type="file"]')
    await file.setInputFiles({ name: 'logo.txt', mimeType: 'text/plain', buffer: Buffer.from('not an image') })
    await expect(logo.getByRole('alert')).toHaveText('Use a PNG, JPG, WebP or GIF picture.')
    await file.setInputFiles({ name: 'big.png', mimeType: 'image/png', buffer: Buffer.alloc(2 * 1024 * 1024 + 1, 1) })
    await expect(logo.getByRole('alert')).toHaveText('The picture is larger than 2 MB.')
    // The name says PNG, the content does not: the server looks inside.
    await file.setInputFiles({ name: 'fake.png', mimeType: 'image/png', buffer: Buffer.from('<svg onload="alert(1)"/>') })
    await expect(toast(page, /.+/)).toBeVisible()
    await file.setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG_1X1 })
    await expect(logo.locator('img[src*="/public/branding/images/"]')).toBeVisible()
    const name = slug('qa-logo', 40)
    await form.open('Basic information')
    await form.name.fill(name)
    await form.create.click()
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    const saved = (await brandingByName(operator, name))!
    expect(saved.logo_url).toMatch(/^\/public\/branding\/images\//)
    const visitor = await browser.newContext({ ignoreHTTPSErrors: true })
    const res = await visitor.request.get(`${IDENTITY_API}/api/v1${saved.logo_url}`)
    expect(res.status()).toBe(200)
    expect(res.headers()['content-type']).toBe('image/png')
    expect(res.headers()['x-content-type-options']).toBe('nosniff')
    await visitor.close()
    await expectNoRawTranslationKeys(page, 'branding after an upload')
  })

  test('C-BRD-06 boundaries: name 1/2/100/101 characters; company, labels and detail 255/256; URLs 2048/2049', async ({ page }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const names: [string, boolean][] = [['a', false], ['ab', true], ['a'.repeat(100), true], ['a'.repeat(101), false]]
    for (const [value, ok] of names) {
      await form.name.fill(value)
      await form.name.blur()
      await expect(form.errorOf(form.name), `name of ${value.length}`).toHaveCount(ok ? 0 : 1)
    }
    const limit = async (field: Locator, fits: string, tooLong: string) => {
      await field.fill(fits)
      await field.blur()
      await expect(form.errorOf(field)).toHaveCount(0)
      await field.fill(tooLong)
      await field.blur()
      await expect(form.errorOf(field)).toBeVisible()
      await field.fill('')
    }
    const texts = ['c'.repeat(255), 'c'.repeat(256)] as const
    await limit(form.company, ...texts)
    await form.open('Console app')
    await limit(form.consoleLabel, ...texts)
    await limit(form.consoleDetail, ...texts)
    const url = (n: number) => `https://example.com/${'p'.repeat(n - 'https://example.com/'.length)}`
    await form.useLink('Logo', 'Browser tab icon')
    await limit(form.logoUrl, url(2048), url(2049))
    await limit(form.favicon, url(2048), url(2049))
    await form.open('Links')
    for (const field of [form.support, form.privacy, form.terms]) await limit(field, url(2048), url(2049))
  })

  test('C-BRD-07 boundaries saved by the server: a 2 and a 100 character name, 255 character company, a 2048 character URL', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    const long = slug('qa-', 12).padEnd(100, 'x')
    await form.openCreate()
    await form.name.fill(long)
    await form.company.fill('c'.repeat(255))
    await form.useLink('Logo')
    await form.logoUrl.fill(`https://example.com/${'p'.repeat(2048 - 'https://example.com/'.length)}`)
    await form.create.click()
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    const saved = (await brandingByName(operator, long))!
    expect(saved.company_name).toHaveLength(255)
    expect(saved.logo_url).toHaveLength(2048)
    const short = await operator.raw('POST', '/api/v1/branding', { name: 'ab' })
    expect(short.status()).toBe(200)
  })

  test('C-BRD-08 255 multi-byte characters in the company name are accepted, as the form accepts them', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-utf', 40)
    await form.name.fill(name)
    await form.company.fill('д'.repeat(255))
    await expect(form.errorOf(form.company)).toHaveCount(0)
    await form.create.click()
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    expect([...(await brandingByName(operator, name))!.company_name]).toHaveLength(255)
  })

  test('C-BRD-09 the server enforces the same limits (crafted requests): lengths, URL schemes, layout', async ({ operator }) => {
    const long = (n: number) => 'x'.repeat(n)
    const bad: Record<string, unknown>[] = [
      { name: long(101) },
      { name: 'ok', company_name: long(256) },
      { name: 'ok', logo_label: long(256) },
      { name: 'ok', logo_detail: long(256) },
      { name: 'ok', identity_logo_label: long(256) },
      { name: 'ok', logo_url: `https://example.com/${long(2040)}` },
      { name: 'ok', logo_url: 'javascript:alert(1)' },
      { name: 'ok', logo_url: 'ftp://example.com/x' },
      { name: 'ok', logo_url: 'example.com/x' },
      { name: 'ok', favicon_url: 'javascript:alert(1)' },
      { name: 'ok', support_url: 'data:text/html,x' },
      { name: 'ok', privacy_policy_url: 'ftp://x.example.com' },
      { name: 'ok', terms_of_service_url: 'not a url' },
      { name: 'ok', layout: 'sideways' },
    ]
    for (const body of bad) {
      expect((await operator.raw('POST', '/api/v1/branding', body)).status(), JSON.stringify(body).slice(0, 90)).toBe(400)
    }
  })

  test('C-BRD-10 the server requires a name, as the form does', async ({ operator }) => {
    for (const body of [{}, { name: '' }, { name: '   ' }, { company_name: 'No name' }]) {
      const res = await operator.raw('POST', '/api/v1/branding', body)
      expect(res.status(), JSON.stringify(body)).toBe(400)
    }
  })

  test('C-BRD-11 duplicate name: a second template with the same name is refused on the field, case included', async ({ page, operator }) => {
    const existing = await seedBranding(operator)
    const form = new BrandingForm(page)
    await form.openCreate()
    await form.name.fill(existing.name)
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(page.getByRole('alert').or(toast(page, /.+/)).first()).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.errorOf(form.name)).toBeVisible()
    const same = (await operator.api<{ name: string }[]>('GET', '/api/v1/branding')).filter((b) => b.name.toLowerCase() === existing.name.toLowerCase())
    expect(same).toHaveLength(1)
  })

  test('C-BRD-12 double submit: one POST, one template', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-dbl', 40)
    await form.name.fill(name)
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'Branding created successfully')).toBeVisible())
    expect((await operator.api<{ name: string }[]>('GET', '/api/v1/branding')).filter((b) => b.name === name)).toHaveLength(1)
  })

  test('C-BRD-13 server error: the message is shown, the form keeps its values, the button is usable again', async ({ page }) => {
    await page.route('**/api/v1/branding', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-500', 40)
    await form.name.fill(name)
    await form.company.fill('kept')
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /created successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(/\/branding\/templates\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.company).toHaveValue('kept')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'branding form after a 500')
  })

  test('C-BRD-14 refresh mid-form: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-reload', 40)
    await form.name.fill(name)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
    expect(await brandingByName(operator, name)).toBeUndefined()
  })

  test('C-BRD-15 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-back', 40)
    await form.name.fill(name)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await page.getByRole('button', { name: 'Back to Themes' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/branding(\?|$)/)

    await form.openCreate()
    await form.name.fill(name)
    await form.create.click()
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/branding\/templates\/create$/))
    expect((await operator.api<{ name: string }[]>('GET', '/api/v1/branding')).filter((b) => b.name === name)).toHaveLength(1)
  })

  test('C-BRD-16 keyboard only: type the name, Tab to Company name, submit with Enter on Create Template', async ({ page, operator }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const name = slug('qa-kbd', 40)
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.company).toBeFocused()
    await page.keyboard.type('Typed by keyboard')
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Branding created successfully')).toBeVisible()
    expect((await brandingByName(operator, name))?.company_name).toBe('Typed by keyboard')
  })

  test('C-BRD-17 axe scan and raw-key check: the empty form, with the error shown, and every section open', async ({ page }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    await expectAccessible(page, '/branding/templates/create', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/branding/templates/create')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/branding/templates/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/branding/templates/create with errors')
    await form.useLink('Logo', 'User card picture')
    for (const section of ['Images', 'Console app', 'Identity app', 'Links', 'Login template', 'Buttons'] as const) {
      await form.open(section)
      await expectAccessible(page, `create form, ${section} open`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `create form, ${section} open`)
    }
  })

  test('C-BRD-18 the preview shows a change before it is saved: the company name on the sign-in page, the label on the console', async ({ page }) => {
    const form = new BrandingForm(page)
    await form.openCreate()
    const preview = page.getByRole('region', { name: /preview/i })
    await form.company.fill('Acme Preview')
    await expect(preview.getByText('Acme Preview').filter({ visible: true }).first()).toBeVisible()
    await form.open('Console app')
    await form.consoleLabel.fill('Acme Console')
    await expect(preview.getByText('Acme Console').filter({ visible: true }).first()).toBeVisible()
  })
})

test.describe('edit branding template', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-BRD-20 happy path: change the name, company and links; the template stays inactive', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await expect(form.name).toHaveValue(brand.name)
    const next = slug('qa-renamed', 40)
    await form.name.fill(next)
    await form.company.fill('Edited Co')
    await form.open('Links')
    await form.support.fill('https://example.com/help')
    await form.update.click()
    await expect(toast(page, 'Branding updated successfully')).toBeVisible()
    expect(await getBranding(operator, brand.id)).toMatchObject({ name: next, company_name: 'Edited Co', support_url: 'https://example.com/help', is_active: false })
  })

  test('C-BRD-21 clearing a field saves it empty; a link can be removed', async ({ page, operator }) => {
    const brand = await seedBranding(operator, { support_url: 'https://example.com/help', company_name: 'To clear' })
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await form.company.fill('')
    await form.open('Links')
    await expect(form.support).toHaveValue('https://example.com/help')
    await form.support.fill('')
    await form.update.click()
    await expect(toast(page, 'Branding updated successfully')).toBeVisible()
    expect(await getBranding(operator, brand.id)).toMatchObject({ support_url: '', company_name: '' })
  })

  test('C-BRD-22 required and boundary rules on edit: empty name, 101 characters, a bad URL; no PUT', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await form.name.fill('')
    await form.open('Links')
    await form.privacy.fill('ftp://example.com')
    await expectNoWrite(page, update(brand.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    // The first section with a mistake opens; the other one keeps its error.
    await expect(form.errorOf(form.name)).toBeVisible()
    await form.open('Links')
    await expect(form.errorOf(form.privacy)).toBeVisible()
    await form.open('Basic information')
    await form.name.fill('a'.repeat(101))
    await expect(form.errorOf(form.name)).toBeVisible()
    expect((await getBranding(operator, brand.id)).name).toBe(brand.name)
  })

  test('C-BRD-23 renaming onto another template\'s name is refused on the field, the template unchanged', async ({ page, operator }) => {
    const [brand, other] = [await seedBranding(operator), await seedBranding(operator)]
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await form.name.fill(other.name)
    const res = await expectExactlyOneWrite(page, update(brand.id), () => form.update.click(), () => expect(page.getByRole('alert').or(toast(page, /.+/)).first()).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.errorOf(form.name)).toBeVisible()
    expect((await getBranding(operator, brand.id)).name).toBe(brand.name)
  })

  test('C-BRD-24 saving a template under its own name is fine; a double click sends one PUT', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await form.company.fill('same name')
    await expectExactlyOneWrite(page, update(brand.id), () => rapidClick(form.update), () => expect(toast(page, 'Branding updated successfully')).toBeVisible())
  })

  test('C-BRD-25 server error on update: shown, the edit stays in the form', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await page.route(`**/api/v1/branding/${brand.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await form.company.fill('not saved')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.company).toHaveValue('not saved')
    await expect(form.update).toBeEnabled()
  })

  test('C-BRD-26 an unknown template id shows "Branding not found", no crash, no raw keys', async ({ page }) => {
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/branding/templates/${id}/edit`)
      await expect(page.getByText('Branding not found').first()).toBeVisible()
      await expect(new BrandingForm(page).update).toHaveCount(0)
      await expectNoRawTranslationKeys(page, `/branding/templates/${id}/edit`)
      await page.goto(`/branding/templates/${id}`)
      await expect(page.getByText('Branding not found').first()).toBeVisible()
    }
  })

  test('C-BRD-27 back with an unsaved edit asks first; saving, then reloading shows the saved value', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await form.company.fill('draft')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.company).toHaveValue('draft')
    await form.update.click()
    await expect(toast(page, 'Branding updated successfully')).toBeVisible()
    await form.openEdit(brand.id)
    await expect(form.company).toHaveValue('draft')
  })

  test('C-BRD-28 a system template: the name is fixed and the form says the template cannot be deleted', async ({ page, operator }) => {
    const system = (await operator.api<{ branding_id: string; name: string }[]>('GET', '/api/v1/branding')).find((b) => b.name === 'light')!
    const form = new BrandingForm(page)
    await page.goto(`/branding/templates/${system.branding_id}/edit`)
    await expect(form.name).toBeDisabled()
    await expect(page.getByText("This is a system template. You can edit its values, but it can't be deleted.")).toBeVisible()
    await expectAccessible(page, 'system template edit form', HEADER_KBD)
  })

  test('C-BRD-29 axe scan and raw-key check: the edit form and the discard dialog', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const form = new BrandingForm(page)
    await form.openEdit(brand.id)
    await expectAccessible(page, '/branding/templates/:id/edit', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/branding/templates/:id/edit')
    await form.company.fill('dirty')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})
