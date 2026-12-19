import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { getApi, headerAction, openDetails, openListingFor, rowAction, seedApi, SERVER_ERROR, SERVER_ERROR_TEXT } from './apis'

// Console › APIs › status (docs/qa/README.md, console/apis C-API-50…57).

test.describe.configure({ timeout: 90_000 })
const setStatus = (id: string) => ({ method: 'PUT', path: `/api/v1/apis/${id}/status` }) as const
const TOAST = /API status updated to/

test.describe('api status', () => {
  test.beforeEach(async ({ page, admin }) => { await signInToConsole(page, admin) })

  test('C-API-50 deactivate from the list row: dialog, toast, badge, saved; then activate from the details header', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await rowAction(page, api.name, 'Deactivate API')
    const dialog = page.getByRole('dialog', { name: 'Deactivate API' })
    await expect(dialog).toContainText('Its permissions will no longer be available')
    await dialog.getByRole('button', { name: 'Deactivate API' }).click()
    await expect(toast(page, TOAST)).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: api.name })).toContainText(/inactive/i)
    expect((await getApi(operator, api.id)).status).toBe('inactive')

    await openDetails(page, api)
    await headerAction(page, 'Activate API')
    const confirm = page.getByRole('dialog', { name: 'Activate API' })
    await confirm.getByRole('button', { name: 'Activate API' }).click()
    await expect(toast(page, TOAST).last()).toBeVisible()
    await expect.poll(async () => (await getApi(operator, api.id)).status).toBe('active')
  })

  test('C-API-51 menus offer only the valid transition; a system API offers none', async ({ page, operator }) => {
    const [active, inactive] = [await seedApi(operator), await seedApi(operator, { status: 'inactive' })]
    for (const [api, expected] of [[active, ['View Details', 'Edit API', 'Deactivate API', 'Delete API']], [inactive, ['View Details', 'Edit API', 'Activate API', 'Delete API']]] as const) {
      const row = await openListingFor(page, api.name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem')).toHaveText(expected)
      await page.keyboard.press('Escape')
    }
    await page.goto('/apis?is_system=system')
    await page.getByRole('row').filter({ hasText: 'Auth API' }).first().getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
  })

  test('C-API-52 double click on the confirm: one PUT', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    await headerAction(page, 'Deactivate API')
    const dialog = page.getByRole('dialog', { name: 'Deactivate API' })
    await expectExactlyOneWrite(page, setStatus(api.id), () => rapidClick(dialog.getByRole('button', { name: 'Deactivate API' })), () => expect(toast(page, TOAST)).toBeVisible())
  })

  test('C-API-53 Cancel and Escape send nothing and leave the status', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    await headerAction(page, 'Deactivate API')
    const dialog = page.getByRole('dialog', { name: 'Deactivate API' })
    await expectNoWrite(page, setStatus(api.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await headerAction(page, 'Deactivate API')
    await expectNoWrite(page, setStatus(api.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await getApi(operator, api.id)).status).toBe('active')
  })

  test('C-API-54 server error: error toast, no success toast, the status is unchanged', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await page.route(`**/api/v1/apis/${api.id}/status`, (route) => route.fulfill(SERVER_ERROR))
    await openDetails(page, api)
    await headerAction(page, 'Deactivate API')
    await page.getByRole('dialog', { name: 'Deactivate API' }).getByRole('button', { name: 'Deactivate API' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, TOAST)).toHaveCount(0)
    expect((await getApi(operator, api.id)).status).toBe('active')
  })

  test('C-API-55 keyboard only: row menu, Deactivate API, confirm with Enter', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const row = await openListingFor(page, api.name)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Deactivate API' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Deactivate API' })
    const confirm = dialog.getByRole('button', { name: 'Deactivate API' })
    for (let i = 0; i < 3 && !(await confirm.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(confirm).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, TOAST)).toBeVisible()
    await expect.poll(async () => (await getApi(operator, api.id)).status).toBe('inactive')
  })

  test('C-API-56 axe scan and raw-key check: the status dialog and the toast', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    await headerAction(page, 'Deactivate API')
    const dialog = page.getByRole('dialog', { name: 'Deactivate API' })
    await expectAccessible(page, 'status dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'status dialog')
    await dialog.getByRole('button', { name: 'Deactivate API' }).click()
    await expect(toast(page, TOAST)).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
    await expect(toast(page, TOAST)).not.toContainText(/[{}]|apis\./)
  })

  test('C-API-57 the server refuses an unknown status and a system API status change', async ({ operator }) => {
    const api = await seedApi(operator)
    expect((await operator.raw('PUT', `/api/v1/apis/${api.id}/status`, { status: 'maintenance' })).status()).toBe(400)
    const auth = (await operator.api<{ rows: { api_id: string; name: string }[] }>('GET', '/api/v1/apis?page=1&limit=10&name=auth&is_system=true')).rows.find((a) => a.name === 'auth')!
    expect((await operator.raw('PUT', `/api/v1/apis/${auth.api_id}/status`, { status: 'inactive' })).status()).toBeGreaterThanOrEqual(400)
    expect((await getApi(operator, auth.api_id)).status).toBe('active')
  })
})
