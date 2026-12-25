import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { HEADER_KBD, openDetails, openListingFor, seedFlow } from './flows'

// Console › Registration flows › the listing, the details page and the
// registration link (docs/qa/README.md, console/registration-flows C-REG-90…).

test.describe.configure({ timeout: 120_000 })

test.describe('registration flows listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-REG-90 search finds a flow by name and by description; a miss shows the empty state', async ({ page, operator }) => {
    const flow = await seedFlow(operator, { description: `findable ${Date.now()}` })
    await page.goto('/registration-flows')
    const search = page.getByRole('textbox', { name: /Search registration flows/ })
    await search.fill(flow.name)
    await expect(page.getByRole('row').filter({ hasText: flow.name })).toHaveCount(1)
    await search.fill('Owner invitation')
    await expect(page.getByRole('row').filter({ hasText: 'system-onboarding-owner' })).toHaveCount(1)
    await search.fill(`nobody-${Date.now()}`)
    await expect(page.getByRole('row').filter({ hasText: flow.name })).toHaveCount(0)
    await expect(page.getByText(/No (registration flows|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'flows listing, no results')
  })

  test('C-REG-91 the Status and Type filters narrow the list and survive a reload', async ({ page, operator }) => {
    const prefix = `qa-flt-${Date.now().toString(36)}`
    const [active, inactive] = [await seedFlow(operator, { name: `${prefix}-a` }), await seedFlow(operator, { name: `${prefix}-i`, status: 'inactive' })]
    await page.goto(`/registration-flows?search=${prefix}`)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: active.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: inactive.name })).toHaveCount(1)
    // Type: the system flow only.
    await page.goto('/registration-flows?search=system-onboarding-owner')
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'regular', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: 'system-onboarding-owner' })).toHaveCount(0)
  })

  test('C-REG-92 a row shows the name, a System badge for the system flow, the description and a copy button', async ({ page, operator }) => {
    const flow = await seedFlow(operator, { description: 'Shown in the row' })
    const row = await openListingFor(page, flow.name)
    await expect(row).toContainText('Shown in the row')
    await expect(row).toContainText('Active')
    await expect(row).not.toContainText('System')
    await expect(row.getByRole('button', { name: 'Copy flow name' })).toBeVisible()
    const system = await openListingFor(page, 'system-onboarding-owner')
    await expect(system).toContainText('System')
  })

  test('C-REG-93 a row opens the details page; back returns to the same filtered list', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const row = await openListingFor(page, flow.name)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/registration-flows/${flow.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: flow.name })).toHaveCount(1)
  })

  test('C-REG-94 keyboard only: Tab reaches search, then New Registration Flow; Enter opens the form', async ({ page }) => {
    await page.goto('/registration-flows')
    await page.getByRole('textbox', { name: /Search registration flows/ }).focus()
    const create = page.getByRole('button', { name: 'New Registration Flow' })
    for (let i = 0; i < 6 && !(await create.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(create).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/registration-flows\/create$/)
  })

  test('C-REG-95 axe scan and raw-key check: the listing and its row menu', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const row = await openListingFor(page, flow.name)
    await expectAccessible(page, '/registration-flows', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/registration-flows')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'row menu')
  })
})

test.describe('registration flow details and link', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-REG-100 the header and the Overview tab show the client, status, behaviour and the registration link', async ({ page, operator }) => {
    const flow = await seedFlow(operator, { verification: true, requiredFields: ['email', 'fullname'] })
    await openDetails(page, flow)
    const main = page.getByRole('main').last()
    await expect(main).toContainText('Active')
    await expect(main.getByRole('link', { name: flow.client.name }).or(main.getByRole('link', { name: new RegExp(flow.client.name) }))).toBeVisible()
    await expect(main).toContainText('Required')
    await expect(main).toContainText('Email')
    await expect(main).toContainText('Full name')
    const open = main.getByRole('link', { name: 'Open' })
    const href = await open.getAttribute('href')
    expect(href).toContain('/register?')
    expect(href).toContain(`registration_flow=${flow.name}`)
    expect(href).toContain(`client_id=${flow.client.identifier}`)
    await expect(main.getByRole('button', { name: 'Copy registration link' })).toBeVisible()
    await expectAccessible(page, '/registration-flows/:id', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/registration-flows/:id')
  })

  test('C-REG-102 a system flow has no registration link and says why', async ({ page, operator }) => {
    const system = (await operator.api<{ rows: { registration_flow_id: string; name: string }[] }>('GET', '/api/v1/registration_flows?page=1&limit=10&name=system-onboarding-owner')).rows[0]
    await openDetails(page, { id: system.registration_flow_id, name: system.name })
    const main = page.getByRole('main').last()
    await expect(main).toContainText('This is a system flow, so it has no registration link.')
    await expect(main.getByRole('link', { name: 'Open' })).toHaveCount(0)
  })

  test('C-REG-103 the Roles tab and the active tab survive a reload', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await openDetails(page, flow)
    await page.getByRole('tab', { name: 'Roles' }).click()
    await expect(page.getByRole('tabpanel', { name: 'Roles' })).toBeVisible()
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Roles', selected: true })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'flow roles tab')
  })
})
