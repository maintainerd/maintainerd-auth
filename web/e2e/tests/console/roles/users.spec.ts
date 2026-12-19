import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { PASSWORD } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { FIRST_USERS_LABEL, HEADER_KBD, openDetails, SERVER_ERROR, SERVER_ERROR_TEXT } from './roles'

// Console › Roles › the Users tab: assign users to a role and remove them
// (docs/qa/README.md, console/roles C-ROL-80…).

const assign = (userId: string) => ({ method: 'POST', path: `/api/v1/users/${userId}/roles` }) as const

test.describe.configure({ timeout: 90_000 })

test.describe('role users', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-ROL-80 assign a user: toast, listed on the tab, the user holds the role', async ({ page, operator, seedUser }) => {
    const [role, user] = [await operator.role([], 'qa-assignu'), await seedUser({ label: FIRST_USERS_LABEL })]
    await openDetails(page, role, 'users')
    const panel = page.getByRole('tabpanel', { name: 'Users' })
    await expect(panel).toContainText('No users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(user.username)
    await dialog.getByRole('checkbox', { name: new RegExp(user.username) }).check()
    await expect(dialog).toContainText('1 user selected')
    await dialog.getByRole('button', { name: 'Assign' }).click()
    await expect(toast(page, '1 user assigned to role')).toBeVisible()
    await expect(dialog).toBeHidden()
    await expect(panel).toContainText(user.username)
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).toContain(role.id)
  })

  test('C-ROL-81 nothing ticked: Assign is disabled; users already in the role are not offered', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-heldu')
    const user = await seedUser({ label: FIRST_USERS_LABEL, roleIds: [role.id] })
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await expect(dialog.getByRole('button', { name: 'Assign' })).toBeDisabled()
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(user.username)
    await expect(dialog.getByRole('checkbox')).toHaveCount(0)
    await expect(dialog).toContainText('No users found matching your search')
  })

  test('C-ROL-82 assign two users at once with the keyboard-free path: one POST per user, both hold the role', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-two')
    const label = `${FIRST_USERS_LABEL}-two${randomBytes(2).toString('hex').slice(0, 4)}`
    const [a, b] = [await seedUser({ label }), await seedUser({ label })]
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(label)
    await expect(dialog.getByRole('checkbox')).toHaveCount(2)
    await dialog.getByRole('button', { name: 'Select All' }).click()
    await expect(dialog).toContainText('2 users selected')
    await dialog.getByRole('button', { name: 'Assign' }).click()
    await expect(toast(page, '2 users assigned to role')).toBeVisible()
    for (const u of [a, b]) expect((await operator.userRoles(u.id)).map((r) => r.role_id)).toContain(role.id)
  })

  test('C-ROL-83 double click on Assign: one POST per user', async ({ page, operator, seedUser }) => {
    knownBug('UIX-226', 'the Add Permissions, Assign Users and Attach policy dialogs accept a second click while the first request is in flight')
    const [role, user] = [await operator.role([], 'qa-dblassign'), await seedUser({ label: FIRST_USERS_LABEL })]
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(user.username)
    await dialog.getByRole('checkbox', { name: new RegExp(user.username) }).check()
    await expectExactlyOneWrite(page, assign(user.id), () => rapidClick(dialog.getByRole('button', { name: 'Assign' })), () =>
      expect(toast(page, '1 user assigned to role')).toBeVisible(),
    )
  })

  test('C-ROL-84 server error on assign: shown, the dialog keeps the selection', async ({ page, operator, seedUser }) => {
    const [role, user] = [await operator.role([], 'qa-assign500'), await seedUser({ label: FIRST_USERS_LABEL })]
    await page.route(`**/api/v1/users/${user.id}/roles`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(user.username)
    await dialog.getByRole('checkbox', { name: new RegExp(user.username) }).check()
    await dialog.getByRole('button', { name: 'Assign' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /assigned to role/)).toHaveCount(0)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(user.username) })).toBeChecked()
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(role.id)
  })

  test('C-ROL-85 closing the dialog sends nothing', async ({ page, operator, seedUser }) => {
    const [role, user] = [await operator.role([], 'qa-closeu'), await seedUser({ label: FIRST_USERS_LABEL })]
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(user.username)
    await dialog.getByRole('checkbox', { name: new RegExp(user.username) }).check()
    await expectNoWrite(page, assign(user.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
  })

  test('C-ROL-86 remove a user from the role: confirm, toast, gone; the user and the role are kept', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-rmuser')
    const user = await seedUser({ roleIds: [role.id] })
    await openDetails(page, role, 'users')
    const panel = page.getByRole('tabpanel', { name: 'Users' })
    await expect(panel).toContainText(user.username)
    await panel.getByRole('button', { name: 'Open menu', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Remove from Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove from Role' })
    await expect(dialog).toContainText('They will lose all permissions granted by it.')
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: `/api/v1/users/${user.id}/roles/${role.id}` },
      () => rapidClick(dialog.getByRole('button', { name: 'Remove' })),
      () => expect(toast(page, /Removed .* from role/)).toBeVisible(),
    )
    await expect(panel).not.toContainText(user.username)
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).not.toContain(role.id)
    expect((await operator.getUser(user.id)).status).toBe('active')
    expect((await operator.raw('GET', `/api/v1/roles/${role.id}`)).status()).toBe(200)
  })

  test('C-ROL-87 server error on remove: shown, the user stays listed', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-rmuser500')
    const user = await seedUser({ roleIds: [role.id] })
    await page.route(`**/api/v1/users/${user.id}/roles/${role.id}`, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await openDetails(page, role, 'users')
    const panel = page.getByRole('tabpanel', { name: 'Users' })
    await panel.getByRole('button', { name: 'Open menu', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Remove from Role' }).click()
    await page.getByRole('dialog', { name: 'Remove from Role' }).getByRole('button', { name: 'Remove' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /Removed .* from role/)).toHaveCount(0)
    await expect(panel).toContainText(user.username)
  })

  test('C-ROL-88 Escape on the remove confirmation sends nothing', async ({ page, operator, seedUser }) => {
    const role = await operator.role([], 'qa-rmuesc')
    const user = await seedUser({ roleIds: [role.id] })
    await openDetails(page, role, 'users')
    await page.getByRole('tabpanel', { name: 'Users' }).getByRole('button', { name: 'Open menu', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Remove from Role' }).click()
    const dialog = page.getByRole('dialog', { name: 'Remove from Role' })
    await expectNoWrite(page, { method: 'DELETE', path: /\/users\/.*\/roles\// }, () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).toContain(role.id)
  })

  test('C-ROL-89 the Users tab only lists holders of this role, and the tab survives a reload', async ({ page, operator, seedUser }) => {
    const [role, other] = [await operator.role([], 'qa-holders'), await operator.role([], 'qa-others')]
    const [holder, stranger] = [await seedUser({ roleIds: [role.id] }), await seedUser({ roleIds: [other.id] })]
    await openDetails(page, role, 'users')
    const panel = page.getByRole('tabpanel', { name: 'Users' })
    await expect(panel).toContainText(holder.username)
    await expect(panel).not.toContainText(stranger.username)
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Users' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tabpanel', { name: 'Users' })).toContainText(holder.username)
  })

  test('C-ROL-92 a user beyond the first 100 can be found and assigned', async ({ page, operator, seedUser }) => {
    knownBug('UIX-225', 'the assign-users dialog loads the first 100 users and filters them in the browser, so user 101 and later can never be found')
    test.setTimeout(240_000) // seeding 100 users hashes 100 passwords
    const role = await operator.role([], 'qa-many')
    // Users sort by username: 100 fillers that sort before the target push it past the first page.
    const tag = randomBytes(3).toString('hex').slice(0, 6)
    const fill = Array.from({ length: 100 }, (_, i) => `zy-fill-${tag}-${String(i).padStart(3, '0')}`)
    for (let i = 0; i < fill.length; i += 20) {
      await Promise.all(
        fill.slice(i, i + 20).map((username) =>
          operator.api('POST', '/api/v1/users', { username, email: `${username}@e2e.test`, password: PASSWORD, status: 'active' }),
        ),
      )
    }
    const user = await seedUser({ label: 'zz-last' })
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).fill(user.username)
    await expect(dialog.getByRole('checkbox', { name: new RegExp(user.username) })).toBeVisible()
    await dialog.getByRole('checkbox', { name: new RegExp(user.username) }).check()
    await dialog.getByRole('button', { name: 'Assign' }).click()
    await expect(toast(page, '1 user assigned to role')).toBeVisible()
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).toContain(role.id)
  })

  test('C-ROL-90 keyboard only: open the dialog, search, tick, assign', async ({ page, operator, seedUser }) => {
    const [role, user] = [await operator.role([], 'qa-kbdu'), await seedUser({ label: FIRST_USERS_LABEL })]
    await openDetails(page, role, 'users')
    await page.getByRole('button', { name: 'Add Users' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Assign Users to Role' })
    await dialog.getByRole('textbox', { name: 'Search users…' }).focus()
    await page.keyboard.type(user.username)
    const box = dialog.getByRole('checkbox', { name: new RegExp(user.username) })
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await dialog.getByRole('button', { name: 'Assign' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, '1 user assigned to role')).toBeVisible()
    expect((await operator.userRoles(user.id)).map((r) => r.role_id)).toContain(role.id)
  })

  test('C-ROL-91 axe scan and raw-key check: the Users tab and the assign dialog', async ({ page, operator, seedUser }) => {
    knownBug('UIX-234', 'each user row on the Users tab is a role=button that contains the "Open menu" button (axe nested-interactive)')
    const role = await operator.role([], 'qa-usera11y')
    await seedUser({ roleIds: [role.id] })
    await openDetails(page, role, 'users')
    await expect(page.getByRole('tabpanel', { name: 'Users' }).getByRole('button', { name: 'Open menu', exact: true })).toBeVisible()
    await expectAccessible(page, 'users tab', { ...HEADER_KBD, include: '[role="tabpanel"]' })
    await expectNoRawTranslationKeys(page, 'users tab')
    await page.getByRole('button', { name: 'Add Users' }).click()
    await expect(page.getByRole('dialog', { name: 'Assign Users to Role' })).toBeVisible()
    await expectAccessible(page, 'assign users dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'assign users dialog')
  })
})
