import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { confirmName, headerAction, openDetails, openListingFor, rowAction, seedApi, seedPermission, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName } from './apis'

// Console › APIs › delete (docs/qa/README.md, console/apis C-API-60…67).

test.describe.configure({ timeout: 90_000 })
const del = (id: string) => ({ method: 'DELETE', path: `/api/v1/apis/${id}` }) as const

test.describe('delete api', () => {
  test.beforeEach(async ({ page, admin }) => { await signInToConsole(page, admin) })

  test('C-API-60 from the details page: type-to-confirm (wrong name keeps Delete disabled), toast, list, 404; its permissions go with it', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const permission = await seedPermission(operator, api.id)
    await openDetails(page, api)
    await headerAction(page, 'Delete API')
    const dialog = page.getByRole('dialog', { name: 'Delete API' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${api.name}x`)
    await expect(confirm).toBeDisabled()
    expect(await confirmName(dialog)).toBe(api.name)
    await typeConfirmName(dialog)
    await confirm.click()
    await expect(toast(page, 'API deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/apis(\?|$)/)
    expect((await operator.raw('GET', `/api/v1/apis/${api.id}`)).status()).toBe(404)
    expect((await operator.raw('GET', `/api/v1/permissions/${permission.permission_id}`)).status()).toBe(404)
  })

  test('C-API-61 from the list row; the API is gone from the list', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await rowAction(page, api.name, 'Delete API')
    const dialog = page.getByRole('dialog', { name: 'Delete API' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'API deleted successfully')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: api.name })).toHaveCount(0)
  })

  test('C-API-62 double click on Delete: one DELETE', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    await headerAction(page, 'Delete API')
    const dialog = page.getByRole('dialog', { name: 'Delete API' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, del(api.id), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () => expect(toast(page, 'API deleted successfully')).toBeVisible())
  })

  test('C-API-63 Cancel after typing the name sends nothing', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    await headerAction(page, 'Delete API')
    const dialog = page.getByRole('dialog', { name: 'Delete API' })
    await typeConfirmName(dialog)
    await expectNoWrite(page, del(api.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await operator.raw('GET', `/api/v1/apis/${api.id}`)).status()).toBe(200)
  })

  test('C-API-64 server error: error toast, still on the details page', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await page.route(`**/api/v1/apis/${api.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, api)
    await headerAction(page, 'Delete API')
    const dialog = page.getByRole('dialog', { name: 'Delete API' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'API deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/apis/${api.id}$`))
  })

  test('C-API-65 keyboard only: type the name, Tab to Delete, Enter', async ({ page, operator }) => {
    const api = await seedApi(operator)
    await openDetails(page, api)
    await headerAction(page, 'Delete API')
    const dialog = page.getByRole('dialog', { name: 'Delete API' })
    await expect(dialog.getByRole('textbox')).toBeFocused()
    await page.keyboard.type(api.name)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'API deleted successfully')).toBeVisible()
  })

  test('C-API-66 axe scan and raw-key check: the delete dialog', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const row = await openListingFor(page, api.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete API' }).click()
    await expect(page.getByRole('dialog', { name: 'Delete API' })).toBeVisible()
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })

  test('C-API-67 the server refuses to delete a system API', async ({ operator }) => {
    const auth = (await operator.api<{ rows: { api_id: string; name: string }[] }>('GET', '/api/v1/apis?page=1&limit=10&name=auth&is_system=true')).rows.find((a) => a.name === 'auth')!
    expect((await operator.raw('DELETE', `/api/v1/apis/${auth.api_id}`)).status()).toBeGreaterThanOrEqual(400)
    expect((await operator.raw('GET', `/api/v1/apis/${auth.api_id}`)).status()).toBe(200)
  })
})
