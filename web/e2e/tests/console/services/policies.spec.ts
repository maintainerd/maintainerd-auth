import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { HEADER_KBD, openDetails, policyUrl, seedPolicy, seedService, servicePolicyNames, SERVER_ERROR, SERVER_ERROR_TEXT } from './services'
import { randomBytes } from 'node:crypto'

// Console › Services › policy assignment and removal (docs/qa/README.md, console/services C-SVC-60…79).

test.describe.configure({ timeout: 90_000 })

type Operator = import('../../../lib/qa/operator').Operator
const assign = (serviceId: string) => ({ method: 'POST', path: new RegExp(`^/api/v1/services/${serviceId}/policies/[0-9a-f-]+$`) }) as const
const remove = (serviceId: string) => ({ method: 'DELETE', path: new RegExp(`^/api/v1/services/${serviceId}/policies/[0-9a-f-]+$`) }) as const

/** Opens the Policies tab and the Assign dialog, with the list narrowed to `search`. */
async function openAssign(page: import('@playwright/test').Page, svc: { id: string }, search: string) {
  await openDetails(page, svc, 'policies')
  await page.getByRole('button', { name: 'Add Policy' }).click()
  const dialog = page.getByRole('dialog', { name: 'Assign Policies to Service' })
  await expect(dialog).toBeVisible()
  await dialog.getByPlaceholder('Search policies…').fill(search)
  return dialog
}

async function seedPolicies(operator: Operator, n: number) {
  const label = `qa-sp${randomBytes(3).toString('hex')}`
  const out = []
  for (let i = 0; i < n; i++) out.push(await seedPolicy(operator, `${label}-${i}`))
  return { label, policies: out }
}

test.describe('assign policies to a service', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-SVC-60 happy path: search, tick, Assign Policies; listed on the tab and held by the API', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    const dialog = await openAssign(page, svc, pol.name)
    await dialog.getByRole('checkbox', { name: new RegExp(pol.name) }).check()
    await expect(dialog.getByText('1 policy selected')).toBeVisible()
    await dialog.getByRole('button', { name: 'Assign Policies' }).click()
    await expect(toast(page, '1 policy assigned successfully')).toBeVisible()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('tabpanel', { name: 'Policies' })).toContainText(pol.name)
    expect(await servicePolicyNames(operator, svc.id)).toEqual([pol.name])
  })

  test('C-SVC-61 nothing ticked: Assign is disabled; an already assigned policy is not offered; no match shows the empty copy', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const [held, free] = [await seedPolicy(operator, 'qa-held'), await seedPolicy(operator, 'qa-held')]
    await operator.api('POST', policyUrl(svc.id, held.id), {})
    await openDetails(page, svc, 'policies')
    await page.getByRole('button', { name: 'Add Policy' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Policies to Service' })
    await expect(dialog.getByRole('button', { name: 'Assign Policies' })).toBeDisabled()
    await dialog.getByPlaceholder('Search policies…').fill('qa-held')
    await expect(dialog.getByRole('checkbox', { name: new RegExp(free.name) })).toBeVisible()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(held.name) })).toHaveCount(0)
    await dialog.getByPlaceholder('Search policies…').fill(`nope-${randomBytes(4).toString('hex')}`)
    await expect(dialog.getByText('No policies found matching your search')).toBeVisible()
  })

  test('C-SVC-62 Select all ticks every listed policy; Assign Policies assigns them all; unticking all clears', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const { label, policies } = await seedPolicies(operator, 3)
    const dialog = await openAssign(page, svc, label)
    await expect(dialog.getByRole('checkbox')).toHaveCount(4) // the three policies and Select all, once the search has narrowed the list
    const all = dialog.getByRole('checkbox', { name: 'Select all' })
    await all.check()
    await expect(dialog.getByText('3 policies selected')).toBeVisible()
    await all.uncheck()
    await expect(dialog.getByRole('button', { name: 'Assign Policies' })).toBeDisabled()
    await all.check()
    await dialog.getByRole('button', { name: 'Assign Policies' }).click()
    await expect(toast(page, '3 policies assigned successfully')).toBeVisible()
    expect(await servicePolicyNames(operator, svc.id)).toEqual(policies.map((p) => p.name).sort())
  })

  test('C-SVC-63 assigning a policy the service already holds is idempotent at the API (no duplicate)', async ({ operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    expect((await operator.raw('POST', policyUrl(svc.id, pol.id), {})).ok()).toBe(true)
    expect((await operator.raw('POST', policyUrl(svc.id, pol.id), {})).ok()).toBe(true)
    expect(await servicePolicyNames(operator, svc.id)).toEqual([pol.name])
  })

  test('C-SVC-64 double click Assign Policies: exactly one POST per policy', async ({ page, operator }) => {
    knownBug('UIX-226', 'assign dialogs accept a second click while the request is in flight')
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    const dialog = await openAssign(page, svc, pol.name)
    await dialog.getByRole('checkbox', { name: new RegExp(pol.name) }).check()
    await expectExactlyOneWrite(page, assign(svc.id), () => rapidClick(dialog.getByRole('button', { name: 'Assign Policies' })), () => expect(dialog).toBeHidden())
  })

  test('C-SVC-65 POST answers 500: error toast, the dialog stays with the selection', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    const dialog = await openAssign(page, svc, pol.name)
    await dialog.getByRole('checkbox', { name: new RegExp(pol.name) }).check()
    await page.route(new RegExp(`/api/v1/services/${svc.id}/policies/`), (route) => route.fulfill(SERVER_ERROR))
    await dialog.getByRole('button', { name: 'Assign Policies' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'assigned successfully')).toHaveCount(0)
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('checkbox', { name: new RegExp(pol.name) })).toBeChecked()
    await expect(dialog.getByRole('button', { name: 'Assign Policies' })).toBeEnabled()
    expect(await servicePolicyNames(operator, svc.id)).toEqual([])
  })

  test('C-SVC-66 a real 4xx: the policy was deleted while the dialog was open; the refusal is shown, nothing assigned', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    const dialog = await openAssign(page, svc, pol.name)
    await dialog.getByRole('checkbox', { name: new RegExp(pol.name) }).check()
    await operator.api('DELETE', `/api/v1/policies/${pol.id}`)
    await dialog.getByRole('button', { name: 'Assign Policies' }).click()
    await expect(toast(page, /not found/i)).toBeVisible()
    await expect(dialog).toBeVisible()
    expect(await servicePolicyNames(operator, svc.id)).toEqual([])
  })

  test('C-SVC-67 Cancel after ticking sends nothing; reload keeps the Policies tab', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    const dialog = await openAssign(page, svc, pol.name)
    await dialog.getByRole('checkbox', { name: new RegExp(pol.name) }).check()
    await expectNoWrite(page, assign(svc.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Policies' })).toHaveAttribute('aria-selected', 'true')
    expect(await servicePolicyNames(operator, svc.id)).toEqual([])
  })

  test('C-SVC-68 keyboard only: open the dialog, type the search, Space on the checkbox, Enter on Assign', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    await openDetails(page, svc, 'policies')
    await page.getByRole('button', { name: 'Add Policy' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Assign Policies to Service' })
    await expect(dialog).toBeVisible()
    await dialog.getByPlaceholder('Search policies…').fill(pol.name)
    const box = dialog.getByRole('checkbox', { name: new RegExp(pol.name) })
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await dialog.getByRole('button', { name: 'Assign Policies' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, '1 policy assigned successfully')).toBeVisible()
    expect(await servicePolicyNames(operator, svc.id)).toEqual([pol.name])
  })

  test('C-SVC-69 axe and raw-key scan: the empty Policies tab and the assign dialog', async ({ page, operator }) => {
    const svc = await seedService(operator)
    const free = await seedPolicy(operator)
    await openDetails(page, svc, 'policies')
    await expect(page.getByText('No policies', { exact: true })).toBeVisible()
    await expectAccessible(page, 'policies tab, empty', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'policies tab, empty')
    const dialog = await openAssign(page, svc, free.name)
    await dialog.getByRole('checkbox', { name: new RegExp(free.name) }).check()
    await expectAccessible(page, 'assign policies dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'assign policies dialog')
  })

  test('C-SVC-69b axe scan: the Policies tab with an assigned policy (a row is a button that holds a menu button)', async ({ page, operator }) => {
    knownBug('UIX-234', 'a list row is role=button and nests the row-menu button (axe nested-interactive)')
    const svc = await seedService(operator)
    const held = await seedPolicy(operator)
    await operator.api('POST', policyUrl(svc.id, held.id), {})
    await openDetails(page, svc, 'policies')
    await expect(page.getByRole('tabpanel', { name: 'Policies' })).toContainText(held.name)
    await expectAccessible(page, 'policies tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'policies tab')
  })
})

test.describe('remove a policy from a service', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  async function withPolicy(operator: Operator) {
    const svc = await seedService(operator)
    const pol = await seedPolicy(operator)
    await operator.api('POST', policyUrl(svc.id, pol.id), {})
    return { svc, pol }
  }

  async function openRemove(page: import('@playwright/test').Page, svc: { id: string }) {
    await openDetails(page, svc, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await panel.getByRole('button', { name: 'Open menu', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Remove from Service' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove Policy from Service' })
    await expect(dialog).toBeVisible()
    return dialog
  }

  test('C-SVC-70 Remove from Service → Remove: toast, gone from the tab, API drops it, the policy itself survives', async ({ page, operator }) => {
    const { svc, pol } = await withPolicy(operator)
    const dialog = await openRemove(page, svc)
    await expect(dialog).toContainText('The policy itself will not be deleted.')
    await dialog.getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(toast(page, `Policy "${pol.name}" removed successfully`)).toBeVisible()
    await expect(page.getByRole('tabpanel', { name: 'Policies' })).not.toContainText(pol.name)
    expect(await servicePolicyNames(operator, svc.id)).toEqual([])
    expect((await operator.api<{ policy_id: string }>('GET', `/api/v1/policies/${pol.id}`)).policy_id).toBe(pol.id)
  })

  test('C-SVC-71 double click Remove: exactly one DELETE', async ({ page, operator }) => {
    const { svc } = await withPolicy(operator)
    const dialog = await openRemove(page, svc)
    await expectExactlyOneWrite(page, remove(svc.id), () => rapidClick(dialog.getByRole('button', { name: 'Remove', exact: true })), () => expect(dialog).toBeHidden())
  })

  test('C-SVC-72 Cancel and Escape send nothing; the policy stays assigned', async ({ page, operator }) => {
    const { svc, pol } = await withPolicy(operator)
    const dialog = await openRemove(page, svc)
    await expectNoWrite(page, remove(svc.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    const again = await openRemove(page, svc)
    await expectNoWrite(page, remove(svc.id), () => page.keyboard.press('Escape'), () => expect(again).toBeHidden())
    expect(await servicePolicyNames(operator, svc.id)).toEqual([pol.name])
  })

  test('C-SVC-73 DELETE answers 500: error toast, no success claimed, the policy is still listed', async ({ page, operator }) => {
    const { svc, pol } = await withPolicy(operator)
    await page.route(new RegExp(`/api/v1/services/${svc.id}/policies/`), (route) => route.fulfill(SERVER_ERROR))
    const dialog = await openRemove(page, svc)
    await dialog.getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'removed successfully')).toHaveCount(0)
    await expect(page.getByRole('tabpanel', { name: 'Policies' })).toContainText(pol.name)
    expect(await servicePolicyNames(operator, svc.id)).toEqual([pol.name])
  })

  test('C-SVC-75 keyboard only: open the row menu, Remove from Service, confirm with Enter', async ({ page, operator }) => {
    const { svc } = await withPolicy(operator)
    await openDetails(page, svc, 'policies')
    await page.getByRole('tabpanel', { name: 'Policies' }).getByRole('button', { name: 'Open menu', exact: true }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Remove from Service' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Remove Policy from Service' })
    await dialog.getByRole('button', { name: 'Remove', exact: true }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'removed successfully')).toBeVisible()
    expect(await servicePolicyNames(operator, svc.id)).toEqual([])
  })

  test('C-SVC-76 axe and raw-key scan: the row menu and the remove dialog', async ({ page, operator }) => {
    const { svc } = await withPolicy(operator)
    await openDetails(page, svc, 'policies')
    await page.getByRole('tabpanel', { name: 'Policies' }).getByRole('button', { name: 'Open menu', exact: true }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'policy row menu', { include: '[role="menu"]' })
    await page.getByRole('menuitem', { name: 'Remove from Service' }).click()
    await expect(page.getByRole('dialog', { name: 'Remove Policy from Service' })).toBeVisible()
    await expectAccessible(page, 'remove policy dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'remove policy dialog')
  })
})
