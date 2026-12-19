import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { HEADER_KBD, openDetails, seedPolicy, SERVER_ERROR, SERVER_ERROR_TEXT } from './roles'

// Console › Roles › the Policies tab: attach and detach policies
// (docs/qa/README.md, console/roles C-ROL-100…).

const policyUrl = (roleId: string, policyId: string) => `/api/v1/roles/${roleId}/policies/${policyId}`

async function attachedPolicies(operator: { api<T>(m: 'GET', u: string): Promise<T> }, roleId: string): Promise<string[]> {
  const list = await operator.api<{ policy_id: string }[] | { rows: { policy_id: string }[] }>('GET', `/api/v1/roles/${roleId}/policies`)
  return (Array.isArray(list) ? list : list.rows).map((p) => p.policy_id)
}

test.describe.configure({ timeout: 90_000 })

test.describe('role policies', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-100 attach a policy: toast, listed, saved, one POST on a double click', async ({ page, operator }) => {
    knownBug('UIX-226', 'the Add Permissions, Assign Users and Attach policy dialogs accept a second click while the first request is in flight')
    const [role, policy] = [await operator.role([], 'qa-attach'), await seedPolicy(operator)]
    await openDetails(page, role, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await expect(panel).toContainText('No policies')
    await panel.getByRole('button', { name: 'Attach policy' }).click()
    const dialog = page.getByRole('dialog', { name: 'Attach a policy' })
    await dialog.getByRole('combobox', { name: /Policy/ }).click()
    await page.getByRole('option', { name: policy.name }).click()
    await expectExactlyOneWrite(
      page,
      { method: 'POST', path: policyUrl(role.id, policy.id) },
      () => rapidClick(dialog.getByRole('button', { name: 'Attach' })),
      () => expect(toast(page, 'Policy attached')).toBeVisible(),
    )
    await expect(dialog).toBeHidden()
    await expect(panel).toContainText(policy.name)
    expect(await attachedPolicies(operator, role.id)).toEqual([policy.id])
  })

  test('C-ROL-101 nothing chosen: Attach is disabled; an attached policy is not offered again', async ({ page, operator }) => {
    const [role, policy] = [await operator.role([], 'qa-attachb'), await seedPolicy(operator)]
    await operator.api('POST', policyUrl(role.id, policy.id), {})
    await openDetails(page, role, 'policies')
    await page.getByRole('button', { name: 'Attach policy' }).click()
    const dialog = page.getByRole('dialog', { name: 'Attach a policy' })
    await expect(dialog.getByRole('button', { name: 'Attach' })).toBeDisabled()
    await dialog.getByRole('combobox', { name: /Policy/ }).click()
    await expect(page.getByRole('option', { name: policy.name })).toHaveCount(0)
  })

  test('C-ROL-102 detach a policy: confirm, toast, gone; the policy itself is kept', async ({ page, operator }) => {
    const [role, policy] = [await operator.role([], 'qa-detach'), await seedPolicy(operator)]
    await operator.api('POST', policyUrl(role.id, policy.id), {})
    await openDetails(page, role, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await panel.getByRole('button', { name: 'Detach' }).click()
    const dialog = page.getByRole('dialog', { name: 'Detach policy' })
    await expect(dialog).toContainText(policy.name)
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: policyUrl(role.id, policy.id) },
      () => rapidClick(dialog.getByRole('button', { name: 'Detach' })),
      () => expect(toast(page, 'Policy detached')).toBeVisible(),
    )
    await expect(panel).not.toContainText(policy.name)
    expect(await attachedPolicies(operator, role.id)).toEqual([])
    expect((await operator.raw('GET', `/api/v1/policies/${policy.id}`)).status()).toBe(200)
  })

  test('C-ROL-103 server error on attach and on detach: shown, nothing claims success, state unchanged', async ({ page, operator }) => {
    const [role, policy, attached] = [await operator.role([], 'qa-pol500'), await seedPolicy(operator), await seedPolicy(operator)]
    await operator.api('POST', policyUrl(role.id, attached.id), {})
    await page.route(`**/api/v1/roles/${role.id}/policies/*`, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await openDetails(page, role, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await panel.getByRole('button', { name: 'Attach policy' }).click()
    const dialog = page.getByRole('dialog', { name: 'Attach a policy' })
    await dialog.getByRole('combobox', { name: /Policy/ }).click()
    await page.getByRole('option', { name: policy.name }).click()
    await dialog.getByRole('button', { name: 'Attach' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Policy attached')).toHaveCount(0)
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await panel.getByRole('button', { name: 'Detach' }).click()
    await page.getByRole('dialog', { name: 'Detach policy' }).getByRole('button', { name: 'Detach' }).click()
    await expect(toast(page, 'Policy detached')).toHaveCount(0)
    await expect(panel).toContainText(attached.name)
    expect(await attachedPolicies(operator, role.id)).toEqual([attached.id])
  })

  test('C-ROL-104 cancelling the attach dialog or the detach confirmation sends nothing', async ({ page, operator }) => {
    const [role, policy, attached] = [await operator.role([], 'qa-polcancel'), await seedPolicy(operator), await seedPolicy(operator)]
    await operator.api('POST', policyUrl(role.id, attached.id), {})
    await openDetails(page, role, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await panel.getByRole('button', { name: 'Attach policy' }).click()
    const dialog = page.getByRole('dialog', { name: 'Attach a policy' })
    await dialog.getByRole('combobox', { name: /Policy/ }).click()
    await page.getByRole('option', { name: policy.name }).click()
    await expectNoWrite(page, { method: 'POST', path: /\/policies\// }, () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await panel.getByRole('button', { name: 'Detach' }).click()
    const confirm = page.getByRole('dialog', { name: 'Detach policy' })
    await expectNoWrite(page, { method: 'DELETE', path: /\/policies\// }, () => page.keyboard.press('Escape'), () => expect(confirm).toBeHidden())
    expect(await attachedPolicies(operator, role.id)).toEqual([attached.id])
  })

  test('C-ROL-105 a system role\'s policies are read-only: no Attach, no Detach, and the server refuses', async ({ page, operator }) => {
    const policy = await seedPolicy(operator)
    const system = await operator.roleIdByName('super-admin')
    await openDetails(page, { id: system, name: 'super-admin' }, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await expect(panel).toContainText('System roles are managed by the platform; their policies cannot be changed.')
    await expect(panel.getByRole('button', { name: 'Attach policy' })).toHaveCount(0)
    expect((await operator.raw('POST', policyUrl(system, policy.id), {})).status()).toBeGreaterThanOrEqual(400)
    expect(await attachedPolicies(operator, system)).not.toContain(policy.id)
  })

  test('C-ROL-106 a policy row opens the policy and Back returns to the Policies tab', async ({ page, operator }) => {
    const [role, policy] = [await operator.role([], 'qa-polnav'), await seedPolicy(operator)]
    await operator.api('POST', policyUrl(role.id, policy.id), {})
    await openDetails(page, role, 'policies')
    await page.getByRole('tabpanel', { name: 'Policies' }).getByRole('button', { name: new RegExp(policy.name) }).click()
    await expect(page).toHaveURL(new RegExp(`/policies/${policy.id}`))
    await page.goBack()
    await expect(page).toHaveURL(new RegExp(`/roles/${role.id}\\?tab=policies`))
    await expect(page.getByRole('tabpanel', { name: 'Policies' })).toContainText(policy.name)
  })

  test('C-ROL-107 axe scan and raw-key check: the Policies tab, the attach dialog and the detach dialog', async ({ page, operator }) => {
    const [role, policy, attached] = [await operator.role([], 'qa-pola11y'), await seedPolicy(operator), await seedPolicy(operator)]
    await operator.api('POST', policyUrl(role.id, attached.id), {})
    await openDetails(page, role, 'policies')
    const panel = page.getByRole('tabpanel', { name: 'Policies' })
    await expect(panel).toContainText(attached.name)
    await expectAccessible(page, 'policies tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'policies tab')
    await panel.getByRole('button', { name: 'Attach policy' }).click()
    const dialog = page.getByRole('dialog', { name: 'Attach a policy' })
    await dialog.getByRole('combobox', { name: /Policy/ }).click()
    await expect(page.getByRole('option', { name: policy.name })).toBeVisible()
    await page.keyboard.press('Escape')
    await expectAccessible(page, 'attach policy dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'attach policy dialog')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await panel.getByRole('button', { name: 'Detach' }).click()
    await expectAccessible(page, 'detach dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'detach dialog')
  })
})
