import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { brandingByName, cardOf, dialogOf, HEADER_KBD, openDetails, openListingFor, pickCardAction, pickHeaderAction, remove, seedBranding, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName } from './branding'

// Console › Branding › the Themes grid, the details page and delete
// (docs/qa/README.md, console/branding C-BRD-30…). Activation and restore live
// in activate.spec.ts: there is one active theme, so those cases run in turn.

test.describe.configure({ timeout: 120_000 })

test.describe('themes grid', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-BRD-30 search finds a template by name and by company; a miss shows "No matching templates"', async ({ page, operator }) => {
    const brand = await seedBranding(operator, { company_name: `Findable ${Date.now()}` })
    await page.goto('/branding')
    const search = page.getByRole('textbox', { name: /Search templates/ })
    await search.fill(brand.name)
    await expect(cardOf(page, brand.name)).toHaveCount(1)
    await search.fill('Findable')
    await expect(cardOf(page, brand.name)).toHaveCount(1)
    await search.fill(`nobody-${Date.now()}`)
    await expect(cardOf(page, brand.name)).toHaveCount(0)
    await expect(page.getByText('No matching templates')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'themes, no matches')
  })

  test('C-BRD-31 the empty grid says "No branding templates"', async ({ page }) => {
    await page.route('**/api/v1/branding', (route) =>
      route.request().method() === 'GET' ? route.fulfill({ status: 200, json: { success: true, data: [], message: 'ok' } }) : route.fallback(),
    )
    await page.goto('/branding')
    await expect(page.getByText('No branding templates')).toBeVisible()
    await expectAccessible(page, '/branding empty', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/branding empty')
  })

  test('C-BRD-32 a card shows the name, the company, the layout and an Active or Inactive badge; system templates are marked', async ({ page, operator }) => {
    const brand = await seedBranding(operator, { company_name: 'Card Co' })
    const card = await openListingFor(page, brand.name)
    await expect(card).toContainText('Card Co')
    await expect(card).toContainText('Centered Card')
    await expect(card).toContainText('Inactive')
    await expect(card).not.toContainText('System')
    const system = await openListingFor(page, 'light')
    await expect(system).toContainText('System')
  })

  test('C-BRD-33 the card menu offers only what is valid for the template (custom, system)', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const custom = await openListingFor(page, brand.name)
    await custom.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details', 'Edit Branding', 'Set as Active', 'Delete Branding'])
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toBeHidden()
    const system = await openListingFor(page, 'dark')
    await system.getByRole('button', { name: 'Open menu' }).click()
    const items = await page.getByRole('menuitem').allInnerTexts()
    expect(items).toContain('Restore Defaults')
    expect(items).not.toContain('Delete Branding')
  })

  test('C-BRD-34 the server refuses what the menu hides: a system template cannot be deleted', async ({ operator }) => {
    const system = (await operator.api<{ branding_id: string; name: string }[]>('GET', '/api/v1/branding')).find((b) => b.name === 'dark')!
    const res = await operator.raw('DELETE', `/api/v1/branding/${system.branding_id}`)
    expect(res.status()).toBeGreaterThanOrEqual(400)
    expect(res.status()).toBeLessThan(500)
    expect(await brandingByName(operator, 'dark')).toBeTruthy()
  })

  test('C-BRD-35 a card opens the details page; back returns to the same filtered grid', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const card = await openListingFor(page, brand.name)
    const listUrl = page.url()
    await card.click()
    await expect(page).toHaveURL(new RegExp(`/branding/templates/${brand.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(cardOf(page, brand.name)).toHaveCount(1)
  })

  test('C-BRD-36 keyboard only: Tab reaches the search, then New Template; Enter opens the form', async ({ page }) => {
    await page.goto('/branding')
    await page.getByRole('textbox', { name: /Search templates/ }).focus()
    const create = page.getByRole('button', { name: 'New Template' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/branding\/templates\/create$/)
  })

  test('C-BRD-37 axe scan and raw-key check: the grid and a card menu', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const card = await openListingFor(page, brand.name)
    await expectAccessible(page, '/branding', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/branding')
    await card.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'card menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'card menu')
  })
})

test.describe('template details and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-BRD-40 the header and tabs show the type, status, assets, login template and theme tokens', async ({ page, operator }) => {
    const brand = await seedBranding(operator, { company_name: 'Details Co', support_url: 'https://example.com/help' })
    await openDetails(page, brand)
    const main = page.getByRole('main').last()
    await expect(main).toContainText('Custom Template')
    await expect(main).toContainText('Inactive')
    await expect(main).toContainText('Details Co')
    await expect(main).toContainText('https://example.com/help')
    await expect(main).toContainText('Centered Card')
    await expectAccessible(page, '/branding/templates/:id', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/branding/templates/:id')
    await page.getByRole('tab', { name: 'Theme' }).click()
    await expect(main).toContainText('Nothing was changed. This theme has the default look.')
    await expect(main).toContainText('Main color')
    await expectNoRawTranslationKeys(page, 'details › Theme')
    await page.getByRole('tab', { name: 'Clients' }).click()
    await expect(main).toContainText(/No clients are explicitly using this branding template|Loading clients/)
    await expectNoRawTranslationKeys(page, 'details › Clients')
  })

  test('C-BRD-41 the details of a system template say so and offer Restore, not Delete', async ({ page, operator }) => {
    const system = (await operator.api<{ branding_id: string; name: string }[]>('GET', '/api/v1/branding')).find((b) => b.name === 'light')!
    await openDetails(page, { id: system.branding_id, name: 'light' })
    await expect(page.getByRole('main').last()).toContainText('System Template')
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menuitem', { name: 'Restore', exact: true })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Delete Branding' })).toHaveCount(0)
  })

  test('C-BRD-49 on a phone the details page is as wide as the screen, with both pictures', async ({ page, operator }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    const brand = await seedBranding(operator, {})
    await openDetails(page, brand)
    await expect(page.getByRole('figure')).toHaveCount(2)
    for (const picture of await page.getByRole('figure').all()) expect((await picture.boundingBox())!.width).toBeLessThanOrEqual(390)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  })

  test('C-BRD-42 delete from the card: the button waits for the exact name; toast, gone from the grid and the API', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const card = await openListingFor(page, brand.name)
    await pickCardAction(page, card, 'Delete Branding')
    const dialog = dialogOf(page, 'Delete Branding')
    await expect(dialog).toContainText('This will permanently delete this branding template. This action cannot be undone.')
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${brand.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(brand.id), () => rapidClick(confirm), () => expect(toast(page, 'Branding deleted successfully')).toBeVisible())
    expect(await brandingByName(operator, brand.name)).toBeUndefined()
    await expect(cardOf(page, brand.name)).toHaveCount(0)
  })

  test('C-BRD-43 delete from the details header lands on the themes grid', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await pickHeaderAction(page, 'Delete Branding')
    const dialog = dialogOf(page, 'Delete Branding')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Branding deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/branding(\?|$)/)
    expect(await brandingByName(operator, brand.name)).toBeUndefined()
  })

  test('C-BRD-44 deleting a template a client uses returns the client to the tenant\'s active branding', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await pickHeaderAction(page, 'Delete Branding')
    await expect(dialogOf(page, 'Delete Branding')).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    await page.getByRole('tab', { name: 'Clients' }).click()
    await expect(page.getByRole('main').last()).toContainText(/Deleting this branding template will return/)
  })

  test('C-BRD-45 server error on delete: shown, nothing claims success, the template is kept', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await page.route(`**/api/v1/branding/${brand.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, brand)
    await pickHeaderAction(page, 'Delete Branding')
    const dialog = dialogOf(page, 'Delete Branding')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /deleted successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/branding/templates/${brand.id}$`))
    expect(await brandingByName(operator, brand.name)).toBeTruthy()
    await expectNoRawTranslationKeys(page, 'branding details after a 500')
  })

  test('C-BRD-46 a real 4xx on delete (template deleted elsewhere) is shown to the user', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await operator.api('DELETE', `/api/v1/branding/${brand.id}`)
    await pickHeaderAction(page, 'Delete Branding')
    const dialog = dialogOf(page, 'Delete Branding')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, /not found/i)).toBeVisible()
    await expect(toast(page, /deleted successfully/)).toHaveCount(0)
  })

  test('C-BRD-47 reload with the delete dialog open closes it and writes nothing; back after deleting sends no second DELETE', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await pickHeaderAction(page, 'Delete Branding')
    await expect(dialogOf(page, 'Delete Branding')).toBeVisible()
    await expectNoWrite(page, remove(brand.id), () => page.reload(), () => expect(page.getByRole('heading', { name: brand.name })).toBeVisible())
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect(await brandingByName(operator, brand.name)).toBeTruthy()
    await pickHeaderAction(page, 'Delete Branding')
    const dialog = dialogOf(page, 'Delete Branding')
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'Branding deleted successfully')).toBeVisible()
    await expectNoWrite(page, remove(brand.id), () => page.goBack(), () => expect(page).toHaveURL(new RegExp(`/branding/templates/${brand.id}$`)))
  })

  test('C-BRD-48 axe scan and raw-key check: the delete dialog and the header menu', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
    await page.getByRole('menuitem', { name: 'Delete Branding' }).click()
    await expect(dialogOf(page, 'Delete Branding')).toBeVisible()
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })
})
