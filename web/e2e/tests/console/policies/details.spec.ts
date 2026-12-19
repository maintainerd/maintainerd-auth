import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { HEADER_KBD, openDetails, openListingFor, policyName, seedPolicy, seedService, type PolicyDoc } from './policies'

// Console › Policies › listing and details (docs/qa/README.md, console/policies C-POL-80…99).

test.describe.configure({ timeout: 90_000 })

test.describe('policies listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-POL-80 search finds a policy by its name; a miss shows the empty state', async ({ page, operator }) => {
    knownBug('UIX-237', 'the term is sent as name, description and version filters that are ANDed, so a name alone finds nothing')
    const policy = await seedPolicy(operator, { description: 'Plain wording', version: 'v1' })
    await page.goto('/policies')
    const search = page.getByRole('textbox', { name: /Search policies/ })
    // Wait for the searched page: on a small database the row is already on the unfiltered first page.
    const answered = page.waitForResponse((r) => r.url().includes('/api/v1/policies?') && r.url().includes(`=${encodeURIComponent(policy.name)}`))
    await search.fill(policy.name)
    await answered
    await expect(page.getByRole('row').filter({ hasText: policy.name })).toHaveCount(1)
    await search.fill(policyName('nobody'))
    await expect(page.getByRole('row').filter({ hasText: policy.name })).toHaveCount(0)
    await expect(page.getByText('No results found')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'policies listing, no results')
  })

  test('C-POL-81 the status filter narrows the list and survives a reload', async ({ page, operator }) => {
    // One shared term: the search is ANDed over name, description and version.
    const term = 'flt' + policyName('').slice(1)
    const [a, i] = [
      await seedPolicy(operator, { name: `qa-${term}-a`, description: term, version: term }),
      await seedPolicy(operator, { name: `qa-${term}-i`, description: term, version: term, status: 'inactive' }),
    ]
    await page.goto(`/policies?search=${term}`)
    await expect(page.getByRole('row').filter({ hasText: i.name })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: a.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: i.name })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: a.name })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: i.name })).toHaveCount(1)
  })

  test('C-POL-82 the type filter splits system and custom policies', async ({ page, operator }) => {
    const term = 'typ' + policyName('').slice(1)
    const custom = await seedPolicy(operator, { name: `qa-${term}-c`, description: term, version: term })
    const sys = (await operator.api<{ rows: { name: string }[] }>('GET', '/api/v1/policies?page=1&limit=1&is_system=true')).rows[0]
    await page.goto('/policies')
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByRole('checkbox', { name: 'system', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: sys.name }).first()).toContainText('System')
    await page.getByRole('textbox', { name: /Search policies/ }).fill(term)
    await expect(page.getByText('No results found')).toBeVisible()
    await page.getByRole('button', { name: /^Filters/ }).first().click()
    await page.getByRole('checkbox', { name: 'system', exact: true }).click()
    await page.getByRole('checkbox', { name: 'regular', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: custom.name })).toHaveCount(1)
    await expect(page.getByRole('row').filter({ hasText: 'System' })).toHaveCount(0)
  })

  test('C-POL-83 a row opens the details page; Back returns to the same filtered list', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    const row = await openListingFor(page, policy.name)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/policies/${policy.id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: policy.name })).toHaveCount(1)
  })

  test('C-POL-84 the details header shows the type, policy version and document version', async ({ page, operator }) => {
    const policy = await seedPolicy(operator, { version: 'v7', description: 'Header check' })
    await openDetails(page, policy)
    await expect(page.getByText('Custom Policy')).toBeVisible()
    await expect(page.getByText('v7', { exact: true })).toBeVisible()
    await expect(page.getByText('v1', { exact: true })).toBeVisible()
    await expect(page.getByText('Header check')).toBeVisible()
  })

  test('C-POL-85 the Statements tab: summaries, deny overrides, wildcard counts; expand and collapse show the pattern annotations', async ({ page, operator }) => {
    const policy = await seedPolicy(operator, {
      document: {
        version: 'v1',
        statement: [
          { sid: 'ReadAll', effect: 'allow', action: ['user:read', 'user:*'], resource: ['auth:*', '*'] },
          { effect: 'deny', action: ['user:delete'], resource: ['auth:users'] },
        ],
      } as PolicyDoc,
    })
    await openDetails(page, policy)
    await expect(page.getByText('ReadAll')).toBeVisible()
    await expect(page.getByText('Grants 2 actions against 2 resource patterns.')).toBeVisible()
    await expect(page.getByText('Blocks 1 action against 1 resource pattern.')).toBeVisible()
    await expect(page.getByText('Overrides allows')).toBeVisible()
    await expect(page.getByText('1 wildcard actions')).toBeVisible()
    await expect(page.getByText('2 wildcard resources')).toBeVisible()
    const expand = page.getByRole('button', { name: 'Expand statement' })
    await expand.first().click()
    await expect(page.getByText('Global wildcard')).toBeVisible()
    await expect(page.getByText('Matches every resource.')).toBeVisible()
    await expect(page.getByText('Namespace user; operation read.')).toBeVisible()
    await page.getByRole('button', { name: 'Collapse statement' }).click()
    await expect(page.getByText('Matched Patterns')).toHaveCount(0)
  })

  test('C-POL-86 the Services tab lists the services the policy is applied to; a service opens; none shows the empty state', async ({ page, operator }) => {
    const [policy, service] = [await seedPolicy(operator), await seedService(operator)]
    await openDetails(page, policy, 'services')
    await expect(page.getByText('This policy is not applied to any services yet.')).toBeVisible()
    await operator.api('POST', `/api/v1/services/${service.id}/policies/${policy.id}`, {})
    await openDetails(page, policy, 'services')
    await expect(page.getByRole('tab', { name: 'Services (1)' })).toBeVisible()
    const panel = page.getByRole('tabpanel', { name: /Services/ })
    await expect(panel).toContainText(service.name)
    await panel.getByText(`QA ${service.name}`).click()
    await expect(page).toHaveURL(new RegExp(`/services/${service.id}$`))
  })

  test('C-POL-87 the Roles tab lists the roles the policy is attached to; a role opens on its Policies tab; none shows the empty state', async ({ page, operator }) => {
    const [policy, role] = [await seedPolicy(operator), await operator.role([], 'qa-pol-role')]
    await openDetails(page, policy, 'roles')
    await expect(page.getByText('Attach this policy from a role\'s Policies tab.')).toBeVisible()
    await operator.api('POST', `/api/v1/roles/${role.id}/policies/${policy.id}`, {})
    await openDetails(page, policy, 'roles')
    await page.getByRole('tabpanel', { name: 'Roles' }).getByRole('button', { name: new RegExp(role.name) }).click()
    await expect(page).toHaveURL(new RegExp(`/roles/${role.id}\\?tab=policies`))
  })

  test('C-POL-88 the selected tab is in the URL: a reload keeps it', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await openDetails(page, policy, 'history')
    await expect(page.getByText('No previous versions of this policy exist.')).toBeVisible()
    await page.reload()
    await expect(page.getByRole('tab', { name: 'History' })).toHaveAttribute('aria-selected', 'true')
    await page.getByRole('tab', { name: 'Roles' }).click()
    await expect(page).toHaveURL(/tab=roles/)
  })

  test('C-POL-89 axe scan and raw-key check: the listing, the row menu and every details tab', async ({ page, operator }) => {
    const [policy, service] = [await seedPolicy(operator), await seedService(operator)]
    await operator.api('POST', `/api/v1/services/${service.id}/policies/${policy.id}`, {})
    const row = await openListingFor(page, policy.name)
    await expectAccessible(page, '/policies', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/policies')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await expectNoRawTranslationKeys(page, 'row menu')
    await page.keyboard.press('Escape')
    await openDetails(page, policy)
    for (const tab of ['Statements', 'Roles', 'History']) {
      await page.getByRole('tab', { name: tab }).click()
      const panel = page.getByRole('tabpanel', { name: new RegExp(`^${tab.split(' ')[0]}`) })
      await expect(panel).toBeVisible()
      await expect(panel.getByText(/Loading/)).toHaveCount(0)
      await expectAccessible(page, `details › ${tab}`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `details › ${tab}`)
    }
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
  })

  test('C-POL-91 axe scan: the Services tab rows hold no interactive control inside another', async ({ page, operator }) => {
    knownBug('UIX-234', 'the Services tab row is a role=button that contains the row-menu button')
    const [policy, service] = [await seedPolicy(operator), await seedService(operator)]
    await operator.api('POST', `/api/v1/services/${service.id}/policies/${policy.id}`, {})
    await openDetails(page, policy, 'services')
    await expect(page.getByRole('tabpanel', { name: /Services/ })).toContainText(service.name)
    await expectAccessible(page, 'details › Services', HEADER_KBD)
  })

  test('C-POL-90 keyboard only: Tab reaches New Policy, Enter opens /policies/create; tabs switch with the arrow keys', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    await page.goto('/policies')
    const search = page.getByRole('textbox', { name: /Search policies/ })
    await search.focus()
    const newPolicy = page.getByRole('button', { name: 'New Policy' })
    for (let i = 0; i < 6 && !(await newPolicy.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(newPolicy).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/policies\/create$/)
    await openDetails(page, policy)
    await page.getByRole('tab', { name: 'Statements' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(page.getByRole('tab', { name: 'Services' })).toHaveAttribute('aria-selected', 'true')
  })
})
