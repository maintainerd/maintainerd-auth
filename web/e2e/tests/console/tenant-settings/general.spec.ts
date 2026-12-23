import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite } from '../../../lib/qa/writes'
import type { Operator } from '../../../lib/qa/operator'
import { addMember, invite, openAddMember, SERVER_ERROR, SERVER_ERROR_TEXT, type ApiTenant } from '../tenants/tenants'
import { PANELS, SettingsPage } from './settings'

// Console › Tenant settings › the General tab (URLs and members of the current
// tenant) and permission denied for a lesser role (docs/qa/README.md,
// console/tenant-settings C-TNS-50…). The stack's current tenant is the root
// tenant, and the QA admins are super-admins of it but not members of it: the
// API answers 403 "you do not have access to manage this tenant" to a member
// list or add on their own tenant (same-tenant rules need a membership). The
// member flows themselves (add, role, invite, transfer, remove) run on the
// same component in console/tenants (C-TEN-60…88).

test.describe.configure({ timeout: 90_000 })

async function rootTenant(operator: Operator): Promise<ApiTenant> {
  const rows = (await operator.api<{ rows: ApiTenant[] }>('GET', '/api/v1/tenants?page=1&limit=50&is_system=true')).rows
  return rows.find((t) => t.is_system)!
}

test.describe('general tab', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TNS-50 General is the default tab: the tenant\'s console and login URLs and the members card, beside the three panel tabs', async ({ page, operator }) => {
    const root = await rootTenant(operator)
    await page.goto('/settings')
    await expect(page.getByRole('tab')).toHaveText(['General', 'Rate Limits', 'Audit', 'Maintenance'])
    await expect(page.getByRole('tab', { name: 'General' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText(root.console_url!)).toBeVisible()
    await expect(page.getByText(root.identity_url!)).toBeVisible()
    await expect(page.getByText('Tenant Members')).toBeVisible()
  })

  test('C-TNS-51 the members card lists the current tenant\'s members for an admin who holds tenant:read', async ({ page }) => {
    knownBug('UIX-257', 'Settings › General fails to load the members for an admin who is not a member of the tenant (403), yet offers Add Member and Invite')
    await page.goto('/settings')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    await expect(page.getByText('Failed to load members')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open menu' }).first()).toBeVisible()
  })

  test('C-TNS-52 a real 4xx on Add Member: the server refuses a non-member admin; the message is shown, the dialog and the ticked user stay, nothing is added', async ({ page, operator, seedUser }) => {
    const root = await rootTenant(operator)
    const user = await seedUser({ label: 'qa-tnsmem' })
    await page.goto('/settings')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    const dialog = await openAddMember(page, user.username)
    await dialog.getByRole('checkbox').check()
    const res = await expectExactlyOneWrite(page, addMember(root.tenant_id), () => dialog.getByRole('button', { name: 'Add Member', exact: true }).click(), () =>
      expect(toast(page, /do not have access to manage this tenant/)).toBeVisible(),
    )
    expect(res.status()).toBe(403)
    await expect(toast(page, 'Member added successfully')).toHaveCount(0)
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('checkbox')).toBeChecked()
    await expectNoRawTranslationKeys(page, 'add member, 403')
  })

  test('C-TNS-53 invite a member from the settings page (the send is stubbed: the stack has no email provider): payload and toast', async ({ page, operator }) => {
    const root = await rootTenant(operator)
    await page.goto('/settings')
    await page.getByRole('button', { name: 'Invite', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Invite member' })
    await dialog.getByRole('textbox', { name: /Email/ }).fill('invitee@e2e.test')
    await page.route(`**/api/v1/tenants/${root.tenant_id}/members/invites`, (route) => route.fulfill({ status: 201, json: { success: true, data: {}, message: 'Invitation sent' } }))
    const res = await expectExactlyOneWrite(page, invite(root.tenant_id), () => dialog.getByRole('button', { name: 'Send invitation' }).click(), () =>
      expect(toast(page, 'Invitation sent to invitee@e2e.test')).toBeVisible(),
    )
    expect(res.request().postDataJSON()).toEqual({ email: 'invitee@e2e.test', role: 'member' })
  })

  test('C-TNS-54 POST members answers 500 (stubbed) from the settings page: error toast, the dialog stays, nothing added', async ({ page, operator, seedUser }) => {
    const root = await rootTenant(operator)
    const user = await seedUser({ label: 'qa-tns500' })
    await page.goto('/settings')
    const dialog = await openAddMember(page, user.username)
    await dialog.getByRole('checkbox').check()
    await page.route(`**/api/v1/tenants/${root.tenant_id}/members`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await dialog.getByRole('button', { name: 'Add Member', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(dialog).toBeVisible()
    await expect(toast(page, 'Member added successfully')).toHaveCount(0)
  })

  test('C-TNS-55 the General tab survives a reload (the default tab has no ?tab=)', async ({ page }) => {
    await page.goto('/settings')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    await page.reload()
    await expect(page).toHaveURL(/\/settings$/)
    await expect(page.getByText('Tenant Members')).toBeVisible()
  })

  test('C-TNS-56 axe scan and raw-key check: the General tab and the add and invite dialogs', async ({ page, seedUser }) => {
    const user = await seedUser({ label: 'qa-tnsscan' })
    await page.goto('/settings')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    await expect(page.getByText(/Failed to load members|No members yet/).first()).toBeVisible()
    await expectAccessible(page, 'settings › General')
    await expectNoRawTranslationKeys(page, 'settings › General')
    const dialogs: [string, () => Promise<unknown>, string][] = [
      ['add member', () => openAddMember(page, user.username), 'Add Member to Tenant'],
      ['invite', () => page.getByRole('button', { name: 'Invite', exact: true }).click(), 'Invite member'],
    ]
    for (const [label, open, name] of dialogs) {
      await open()
      const dialog = page.getByRole('dialog', { name })
      await expect(dialog).toBeVisible()
      await expectAccessible(page, `${label} dialog`, { include: '[role="dialog"]' })
      await expectNoRawTranslationKeys(page, `${label} dialog`)
      await page.keyboard.press('Escape')
      await expect(dialog).toBeHidden()
    }
  })
})

test.describe('permission denied for a lesser role', () => {
  test('C-TNS-60 a tenant:read-only admin sees only the General tab; the panel URLs fall back to it', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['tenant:read'], 'qa-tns-reader')
    await signInToConsole(page, await readyUser({ roleIds: [role.id] }))
    await page.goto('/settings')
    await expect(page.getByRole('tab')).toHaveText(['General'])
    await page.goto('/settings?tab=audit')
    await expect(page.getByRole('tab', { name: 'General' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Save Changes' })).toHaveCount(0)
  })

  test('C-TNS-61 a tenant-setting:read-only admin sees the three panels but no General tab', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['tenant-setting:read'], 'qa-tns-set')
    await signInToConsole(page, await readyUser({ roleIds: [role.id] }))
    await page.goto('/settings')
    await expect(page.getByRole('tab')).toHaveText(['Rate Limits', 'Audit', 'Maintenance'])
    await expect(page.getByRole('tab', { name: 'Rate Limits' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText('Tenant Members')).toHaveCount(0)
  })

  test('C-TNS-62 a user with neither tenant-setting:read nor tenant:read is refused the page; the API answers 403', async ({ page, operator, readyUser }) => {
    const role = await operator.role(['user:read'], 'qa-tns-none')
    await signInToConsole(page, await readyUser({ roleIds: [role.id] }))
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    for (const panel of Object.values(PANELS)) expect((await pageFetch(page, 'GET', panel.path)).status).toBe(403)
    await expectNoRawTranslationKeys(page, 'settings, no access')
  })

  test('C-TNS-63 a read-only admin is not offered Save Changes (the panels are read-only for a role that cannot update)', async ({ page, operator, readyUser }) => {
    knownBug('UIX-251', 'the settings panels and the General tab offer Save Changes, Add Member and Invite to a role that cannot update (the UIX-233 class)')
    const role = await operator.role(['tenant-setting:read', 'tenant:read'], 'qa-tns-ro')
    await signInToConsole(page, await readyUser({ roleIds: [role.id] }))
    const s = new SettingsPage(page)
    await s.open('rate-limit')
    await expect(page.getByRole('button', { name: 'Save Changes' })).toHaveCount(0)
    await page.goto('/settings')
    await expect(page.getByText('Tenant Members')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Add Member', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Invite', exact: true })).toHaveCount(0)
  })

  test('C-TNS-64 writes from a read-only session are refused by the server (403, step-up held), nothing changes', async ({ page, operator, readyUser, seedUser }) => {
    const role = await operator.role(['tenant-setting:read', 'tenant:read'], 'qa-tns-403')
    const lesser = await readyUser({ roleIds: [role.id], totp: true })
    const root = await rootTenant(operator)
    const other = await seedUser({ label: 'qa-tns403' })
    const before = await Promise.all(Object.values(PANELS).map((p) => operator.api('GET', p.path)))
    await signInToConsole(page, lesser)
    const attempts = [
      await pageFetch(page, 'PUT', PANELS['rate-limit'].path, { enabled: true, requests_per_window: 1, window_duration_seconds: 1, per_ip: true }),
      await pageFetch(page, 'PUT', PANELS.audit.path, { enabled: false, retention_days: 1, pii_masking: false, log_level: 'debug' }),
      await pageFetch(page, 'PUT', PANELS.maintenance.path, { enabled: true, message: 'locked out', scheduled_start: null, scheduled_end: null }),
      await pageFetch(page, 'POST', `/api/v1/tenants/${root.tenant_id}/members`, { user_id: other.id, role: 'member' }),
      await pageFetch(page, 'POST', `/api/v1/tenants/${root.tenant_id}/members/invites`, { email: 'x@e2e.test', role: 'member' }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403])
    expect(await Promise.all(Object.values(PANELS).map((p) => operator.api('GET', p.path)))).toEqual(before)
  })
})
