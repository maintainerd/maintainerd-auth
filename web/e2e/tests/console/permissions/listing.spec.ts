import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { HEADER_KBD, openListingFor, permissionName, searchFor, seedApi, seedPermission } from './permissions'

// Console › Permissions › the listing (docs/qa/README.md, console/permissions C-PRM-20…26).

test.describe.configure({ timeout: 90_000 })

test.describe('permissions listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-PRM-20 search finds a permission by its name alone; a miss shows the empty state', async ({ page, operator }) => {
    knownBug('UIX-237', 'the listing search sends the term as both name and description filters, which the server ANDs: a name alone finds nothing')
    const api = await seedApi(operator)
    const description = `finds-${uniqueName('d')}`
    const permission = await seedPermission(operator, api, { description })
    await page.goto('/permissions?limit=10')
    await searchFor(page, permission.name)
    await expect(page.getByRole('row').filter({ hasText: permission.name })).toHaveCount(1)
    await searchFor(page, description)
    await expect(page.getByRole('row').filter({ hasText: permission.name })).toHaveCount(1)
    await searchFor(page, uniqueName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: permission.name })).toHaveCount(0)
    await expect(page.getByText(/No (permissions|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'permissions listing, no results')
  })

  test('C-PRM-21 the status and type filters narrow the list and survive a reload', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const prefix = permissionName('x').split(':')[0]
    const active = await seedPermission(operator, api, { name: `${prefix}:read`, description: `${prefix} read` })
    const inactive = await seedPermission(operator, api, { name: `${prefix}:write`, description: `${prefix} write`, status: 'inactive' })
    await page.goto(`/permissions?search=${prefix}`)
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    // Type = system: a custom permission is not listed
    await page.goto(`/permissions?search=${prefix}`)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'system', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
  })

  test('C-PRM-22 the columns: description, API display name, status badge; system permissions are marked System', async ({ page, operator }) => {
    const api = await seedApi(operator)
    const custom = await seedPermission(operator, api)
    const row = await openListingFor(page, custom.name)
    await expect(row).toContainText(custom.description)
    await expect(row).toContainText(api.displayName)
    await expect(row).toContainText(/active/i)
    await expect(row).not.toContainText('System')
    await page.goto('/permissions?is_system=system')
    const systemRow = page.getByRole('row').nth(1)
    await expect(systemRow).toContainText('System')
    await expect(page.getByRole('row').filter({ hasText: custom.name })).toHaveCount(0)
  })

  test('C-PRM-23 a row is not a link: clicking it stays on the listing (there is no permission details page)', async ({ page, operator }) => {
    const permission = await seedPermission(operator, await seedApi(operator))
    const row = await openListingFor(page, permission.name)
    const url = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(url)
    await expect(row).toBeVisible()
    await page.goto(`/permissions/${permission.permission_id}`)
    await expect(page.getByRole('heading', { name: /not found|404/i })).toBeVisible()
  })

  test('C-PRM-24 axe scan and raw-key check: the listing, the filter menu and the empty state', async ({ page, operator }) => {
    const permission = await seedPermission(operator, await seedApi(operator))
    await openListingFor(page, permission.name)
    await expectAccessible(page, '/permissions', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/permissions')
    await page.getByRole('button', { name: 'Filters' }).click()
    await expect(page.getByRole('checkbox', { name: 'inactive', exact: true })).toBeVisible()
    await expectAccessible(page, 'permissions filter menu', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'permissions filter menu')
    await page.keyboard.press('Escape')
    await page.getByRole('textbox', { name: /Search permissions/ }).fill(uniqueName('nobody'))
    await expect(page.getByText(/No (permissions|results)/).first()).toBeVisible()
    await expectAccessible(page, '/permissions, empty', HEADER_KBD)
  })

  test('C-PRM-25 keyboard only: Tab from search reaches New Permission; Enter opens the dialog and Escape closes it, returning focus', async ({ page }) => {
    knownBug('UIX-236', 'closing the Add Permission dialog leaves focus on the body, not on New Permission')
    await page.goto('/permissions')
    const search = page.getByRole('textbox', { name: /Search permissions/ })
    await search.focus()
    const create = page.getByRole('button', { name: 'New Permission' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('dialog', { name: 'Add Permission' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(create).toBeFocused()
  })

  test('C-PRM-26 the sort and the search survive a reload and Back from another page', async ({ page, operator }) => {
    const permission = await seedPermission(operator, await seedApi(operator))
    await page.goto('/permissions')
    await searchFor(page, permission.name)
    await expect(page.getByRole('row').filter({ hasText: permission.name })).toHaveCount(1)
    await expect(page).toHaveURL(/search=/)
    const url = page.url()
    await page.reload()
    await expect(page.getByRole('textbox', { name: /Search permissions/ })).toHaveValue(permission.name)
    await page.goto('/roles')
    await page.goBack()
    await expect(page).toHaveURL(url)
    await expect(page.getByRole('row').filter({ hasText: permission.name })).toHaveCount(1)
  })
})
