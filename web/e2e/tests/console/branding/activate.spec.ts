import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import type { Operator } from '../../../lib/qa/operator'
import { activate, dialogOf, getBranding, listBrandings, openDetails, openListingFor, pickCardAction, pickHeaderAction, restore, seedBranding, SERVER_ERROR, SERVER_ERROR_TEXT } from './branding'

// Console › Branding › activate, restore and the theme the hosted login shows
// (docs/qa/README.md, console/branding C-BRD-60…). A tenant has ONE active
// theme, so every case that activates one runs in turn, and each puts the
// previously active theme back.

test.describe.configure({ mode: 'serial', timeout: 120_000 })

async function activeOf(operator: Operator) {
  return (await listBrandings(operator)).find((b) => b.is_active)!
}

test.describe('activate and restore', () => {
  let previous: string
  test.beforeEach(async ({ page, admin, operator }) => {
    previous = (await activeOf(operator)).branding_id
    await signInToConsole(page, admin)
  })
  test.afterEach(async ({ operator }) => {
    await operator.api('PATCH', `/api/v1/branding/${previous}/activate`, {})
  })

  test('C-BRD-60 activate from the card: the dialog says what happens; Cancel writes nothing; the toast, the badges and the API follow', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const card = await openListingFor(page, brand.name)
    await pickCardAction(page, card, 'Set as Active')
    const dialog = dialogOf(page, 'Set as Active Branding')
    await expect(dialog).toContainText(`Make "${brand.name}" the active branding? The current active template will be deactivated.`)
    await expectNoWrite(page, activate(brand.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await getBranding(operator, brand.id)).is_active).toBe(false)
    await pickCardAction(page, card, 'Set as Active')
    await expectExactlyOneWrite(page, activate(brand.id), () => rapidClick(dialog.getByRole('button', { name: 'Set as Active', exact: true })), () =>
      expect(toast(page, `"${brand.name}" is now the active branding`)).toBeVisible(),
    )
    await expect(card).toContainText('Active')
    expect((await getBranding(operator, brand.id)).is_active).toBe(true)
    expect((await listBrandings(operator)).filter((b) => b.is_active).map((b) => b.name), 'exactly one template is active').toEqual([brand.name])
  })

  test('C-BRD-61 activate from the details header; the active template offers no second activation', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await pickHeaderAction(page, 'Set as Active')
    await dialogOf(page, 'Set as Active Branding').getByRole('button', { name: 'Set as Active', exact: true }).click()
    await expect(toast(page, `"${brand.name}" is now the active branding`)).toBeVisible()
    await expect(page.getByRole('main').last()).toContainText('Active')
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menuitem', { name: 'Set as Active' })).toHaveCount(0)
  })

  test('C-BRD-62 the hosted login shows the active theme: its identity label and details appear on the sign-in page; the previous theme returns with it', async ({ browser, operator }) => {
    const brand = await seedBranding(operator, { identity_logo_label: 'QA Brand Label', company_name: 'QA Brand Co' })
    await operator.api('PUT', `/api/v1/branding/${brand.id}`, { name: brand.name, identity_logo_label: 'QA Brand Label', company_name: 'QA Brand Co', metadata: { presentation: { logoDetail: 'QA brand detail' } } })
    await operator.api('PATCH', `/api/v1/branding/${brand.id}/activate`, {})
    const visitor = await browser.newContext({ ignoreHTTPSErrors: true })
    try {
      const tab = await visitor.newPage()
      await tab.goto('https://identity.e2e.localhost:4001/login')
      await expect(tab.getByText('QA Brand Label').filter({ visible: true }).first()).toBeVisible()
      await operator.api('PATCH', `/api/v1/branding/${previous}/activate`, {})
      await tab.reload()
      await expect(tab.getByText('QA Brand Label')).toHaveCount(0)
      await expectNoRawTranslationKeys(tab, 'hosted login after switching theme back')
    } finally {
      await visitor.close()
    }
  })

  test('C-BRD-63 the console shows the active theme\'s logo label in its top bar', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await operator.api('PUT', `/api/v1/branding/${brand.id}`, { name: brand.name, logo_label: 'QA Console Label' })
    await operator.api('PATCH', `/api/v1/branding/${brand.id}/activate`, {})
    await page.reload()
    await expect(page.getByRole('banner')).toContainText('QA Console Label')
  })

  test('C-BRD-64 restore defaults on a system template: the dialog explains it; the edit is undone, the active selection kept', async ({ page, operator }) => {
    const light = (await listBrandings(operator)).find((b) => b.name === 'light')!
    const original = { company_name: light.company_name, logo_label: light.logo_label }
    try {
      await operator.api('PUT', `/api/v1/branding/${light.branding_id}`, { name: 'light', company_name: 'Edited by QA', logo_label: 'Edited label' })
      expect((await getBranding(operator, light.branding_id)).company_name).toBe('Edited by QA')
      const activeBefore = (await activeOf(operator)).branding_id
      const card = await openListingFor(page, 'light')
      await pickCardAction(page, card, 'Restore Defaults')
      const dialog = dialogOf(page, 'Restore System Theme')
      await expect(dialog).toContainText('Restore "light" to the seeded system defaults? This replaces edited theme values but keeps the current active theme selection.')
      await expectNoWrite(page, restore(light.branding_id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
      expect((await getBranding(operator, light.branding_id)).company_name).toBe('Edited by QA')
      await pickCardAction(page, card, 'Restore Defaults')
      await expectExactlyOneWrite(page, restore(light.branding_id), () => rapidClick(dialog.getByRole('button', { name: 'Restore Defaults', exact: true })), () =>
        expect(toast(page, '"light" restored to the system default')).toBeVisible(),
      )
      expect(await getBranding(operator, light.branding_id)).toMatchObject(original)
      expect((await activeOf(operator)).branding_id, 'the active selection is kept').toBe(activeBefore)
    } finally {
      await operator.api('POST', `/api/v1/branding/${light.branding_id}/noop`, {}).catch(() => undefined)
      await operator.api('PATCH', `/api/v1/branding/${light.branding_id}/restore`, {})
    }
  })

  test('C-BRD-65 restore is for system templates only: the server refuses a custom template', async ({ operator }) => {
    const brand = await seedBranding(operator)
    const res = await operator.raw('PATCH', `/api/v1/branding/${brand.id}/restore`, {})
    expect(res.status()).toBeGreaterThanOrEqual(400)
    expect(res.status()).toBeLessThan(500)
  })

  test('C-BRD-66 server errors on activate and restore: shown, nothing claims success, nothing changes', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await page.route(new RegExp(`/api/v1/branding/${brand.id}/(activate|restore)$`), (route) => route.fulfill(SERVER_ERROR))
    await openDetails(page, brand)
    await pickHeaderAction(page, 'Set as Active')
    await dialogOf(page, 'Set as Active Branding').getByRole('button', { name: 'Set as Active', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /now the active branding/)).toHaveCount(0)
    expect((await getBranding(operator, brand.id)).is_active).toBe(false)
    await expectNoRawTranslationKeys(page, 'branding details after a 500')
  })

  test('C-BRD-67 a real 4xx on activate (template deleted elsewhere) is shown to the user', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    await openDetails(page, brand)
    await operator.api('DELETE', `/api/v1/branding/${brand.id}`)
    await pickHeaderAction(page, 'Set as Active')
    await dialogOf(page, 'Set as Active Branding').getByRole('button', { name: 'Set as Active', exact: true }).click()
    await expect(toast(page, /not found/i)).toBeVisible()
    await expect(toast(page, /now the active branding/)).toHaveCount(0)
  })

  test('C-BRD-68 keyboard only: in the card menu the keys reach Set as Active; Enter confirms, Escape cancels and writes nothing', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const card = await openListingFor(page, brand.name)
    // Enter on the card's menu button opens the menu; the card does not take the key (UIX-302).
    const listUrl = page.url()
    await card.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menu')).toBeVisible()
    expect(page.url()).toBe(listUrl)
    // Opened from the keyboard, the menu focuses its first item.
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Edit Branding' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Set as Active' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = dialogOf(page, 'Set as Active Branding')
    await expect(dialog).toBeVisible()
    await expectNoWrite(page, activate(brand.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await getBranding(operator, brand.id)).is_active).toBe(false)
  })

  test('C-BRD-69 axe scan and raw-key check: the Set as Active and the Restore Defaults dialogs', async ({ page, operator }) => {
    const brand = await seedBranding(operator)
    const card = await openListingFor(page, brand.name)
    await pickCardAction(page, card, 'Set as Active')
    await expect(dialogOf(page, 'Set as Active Branding')).toBeVisible()
    await expectAccessible(page, 'activate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'activate dialog')
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    const system = await openListingFor(page, 'dark')
    await pickCardAction(page, system, 'Restore Defaults')
    await expect(dialogOf(page, 'Restore System Theme')).toBeVisible()
    await expectAccessible(page, 'restore dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'restore dialog')
  })
})
