import { expectAccessible, settleAnimations } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { IDENTITY_API, login } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { confirmName, headerAction, openDetails, rowAction, typeConfirmName } from './users'

// Console › Users › delete (docs/qa/README.md, console/users C-USR-40…49).

const del = (id: string) => ({ method: 'DELETE', path: `/api/v1/users/${id}` }) as const

test.describe('delete user', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-40 from the details page: type-to-confirm, toast, back on the list, soft-deleted', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${user.username}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await confirm.click()
    await expect(toast(page, 'User deleted successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/users(\?|$)/)

    expect((await operator.raw('GET', `/api/v1/users/${user.id}`)).status()).toBe(404)
    expect(await operator.findUsers(user.username)).toHaveLength(0)
  })

  test('C-USR-41 from the list row; the deleted user is then listed under Show › deleted with erasure only', async ({ page, operator, seedUser }) => {
    knownBug('IDP-036', 'GET /users?deleted=true returns no rows, so a deleted account cannot be found for erasure')
    const user = await seedUser()
    await rowAction(page, user.username, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'User deleted successfully')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: user.username })).toHaveCount(0)

    // Still listed under Show › deleted until erased (UIX-021).
    const [deleted] = await operator.findUsers(user.username, { deleted: true })
    expect(deleted?.deleted_at).toBeTruthy()
    await page.goto(`/users?show=deleted&search=${user.username}`)
    const row = page.getByRole('row').filter({ hasText: user.username })
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Request Erasure'])
  })

  test('C-USR-42 double click on Delete: one DELETE', async ({ page, seedUser }) => {
    knownBug('UIX-219', 'the type-to-confirm Delete button accepts a second click while the first DELETE is in flight')
    const user = await seedUser()
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(
      page,
      del(user.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })),
      () => expect(toast(page, 'User deleted successfully')).toBeVisible(),
    )
  })

  test('C-USR-43 Cancel sends nothing; the user is still there', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    await typeConfirmName(dialog)
    await expectNoWrite(page, del(user.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await operator.getUser(user.id)).username).toBe(user.username)
  })

  test('C-USR-44 server error: the message is shown and the user stays', async ({ page, seedUser }) => {
    const user = await seedUser()
    await page.route(`**/api/v1/users/${user.id}`, (route) =>
      route.request().method() === 'DELETE' ? route.fulfill({ status: 500, json: { success: false, error: 'Internal server error' } }) : route.fallback(),
    )
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, /Internal server error|went wrong|try again/i)).toBeVisible()
    await expect(toast(page, 'User deleted successfully')).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/users/${user.id}$`))
  })

  test('C-USR-45 a deleted user can no longer sign in', async ({ page, readyUser, seed }) => {
    const user = await readyUser()
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    // A ready user has a profile: the dialog asks for the full name.
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, 'User deleted successfully')).toBeVisible()
    const ctx = await apiFromRandomIp(IDENTITY_API)
    await expect(login(ctx, seed.identityClientId, user.username, user.password)).rejects.toThrow(/-> 4\d\d/)
    await ctx.dispose()
  })

  test('C-USR-46 an admin cannot delete their own account from the console', async ({ page, admin, operator }) => {
    knownBug('IDP-037', 'the management API lets an admin delete their own account, ending their session and possibly the last super-admin')
    await openDetails(page, admin)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    await typeConfirmName(dialog)
    const answered = page.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().endsWith(`/api/v1/users/${admin.id}`))
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    expect((await answered).status()).toBe(400)
    await expect(toast(page, 'User deleted successfully')).toHaveCount(0)
    expect((await operator.raw('GET', `/api/v1/users/${admin.id}`)).status()).toBe(200)
  })

  test('C-USR-47 keyboard only: type the name and confirm with Enter on the button', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    const dialog = page.getByRole('dialog', { name: 'Delete User' })
    const name = await confirmName(dialog)
    // The closing menu and the opening dialog trade focus as their transitions
    // end; keys typed before that land nowhere.
    await settleAnimations(page)
    await expect(dialog.getByRole('textbox')).toBeFocused()
    await page.keyboard.type(name)
    await expect(dialog.getByRole('textbox')).toHaveValue(name)
    await page.keyboard.press('Tab') // Cancel
    await page.keyboard.press('Tab') // Delete
    await expect(dialog.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'User deleted successfully')).toBeVisible()
    expect((await operator.raw('GET', `/api/v1/users/${user.id}`)).status()).toBe(404)
  })

  test('C-USR-48 axe scan and raw-key check: delete dialog', async ({ page, seedUser }) => {
    const user = await seedUser()
    await openDetails(page, user)
    await headerAction(page, 'Delete User')
    await expect(page.getByRole('dialog', { name: 'Delete User' })).toBeVisible()
    await expectAccessible(page, 'delete dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'delete dialog')
  })
})
