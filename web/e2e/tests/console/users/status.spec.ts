import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { IDENTITY_API, login } from '../../../lib/stack'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { headerAction, openDetails, openListingFor, rowAction } from './users'

// Console › Users › status (docs/qa/README.md, console/users C-USR-30…39).

const setStatus = (id: string) => ({ method: 'PATCH', path: `/api/v1/users/${id}/status` }) as const

/** Whether the hosted login still accepts the user's password. */
async function canSignIn(clientId: string, username: string, password: string): Promise<boolean> {
  const ctx = await apiFromRandomIp(IDENTITY_API)
  try {
    await login(ctx, clientId, username, password)
    return true
  } catch {
    return false
  } finally {
    await ctx.dispose()
  }
}

test.describe('user status', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-30 deactivate from the list row: confirm, toast, badge, saved', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    await rowAction(page, user.username, 'Deactivate User')
    const dialog = page.getByRole('dialog', { name: 'Deactivate User' })
    await expect(dialog).toContainText('They will no longer be able to sign in.')
    await dialog.getByRole('button', { name: 'Deactivate User' }).click()
    await expect(toast(page, 'User status updated to inactive')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: user.username })).toContainText(/inactive/i)
    expect((await operator.getUser(user.id)).status).toBe('inactive')
  })

  test('C-USR-31 the row menu offers only the transitions valid for each status', async ({ page, seedUser }) => {
    const expected: Record<string, string[]> = {
      active: ['Deactivate User', 'Suspend User'],
      inactive: ['Activate User'],
      suspended: ['Activate User'],
      pending: ['Activate User'],
    }
    for (const [status, items] of Object.entries(expected)) {
      const user = await seedUser({ status: status as 'active' })
      const row = await openListingFor(page, user.username)
      await row.getByRole('button', { name: 'Open menu' }).click()
      const menu = page.getByRole('menu')
      await expect(menu.getByRole('menuitem', { name: 'View Details' })).toBeVisible()
      for (const item of ['Activate User', 'Deactivate User', 'Suspend User']) {
        await expect(menu.getByRole('menuitem', { name: item, exact: true }), `${status}: ${item}`).toHaveCount(items.includes(item) ? 1 : 0)
      }
      await page.keyboard.press('Escape')
      await expect(menu).toBeHidden()
    }
  })

  test('C-USR-32 suspend from the details page signs the user out of the hosted login; activate restores it', async ({ page, operator, readyUser, seed }) => {
    const user = await readyUser()
    expect(await canSignIn(seed.identityClientId, user.username, user.password)).toBe(true)
    await openDetails(page, user)
    await headerAction(page, 'Suspend User')
    const dialog = page.getByRole('dialog', { name: 'Suspend User' })
    await dialog.getByRole('button', { name: 'Suspend' }).click()
    await expect(toast(page, 'User status updated to suspended')).toBeVisible()
    expect((await operator.getUser(user.id)).status).toBe('suspended')
    expect(await canSignIn(seed.identityClientId, user.username, user.password)).toBe(false)

    await headerAction(page, 'Activate User')
    await page.getByRole('dialog', { name: 'Activate User' }).getByRole('button', { name: 'Activate' }).click()
    await expect(toast(page, 'User status updated to active')).toBeVisible()
    expect(await canSignIn(seed.identityClientId, user.username, user.password)).toBe(true)
  })

  test('C-USR-33 activating a suspended user explains that case, not the inactive one', async ({ page, seedUser }) => {
    knownBug('UIX-216', 'the details page always shows the "inactive" activation copy, also for suspended and pending users')
    const user = await seedUser({ status: 'suspended' })
    await openDetails(page, user)
    await headerAction(page, 'Activate User')
    await expect(page.getByRole('dialog', { name: 'Activate User' })).toContainText('Are you sure you want to activate this suspended user?')
  })

  test('C-USR-34 double click on confirm: one PATCH', async ({ page, seedUser }) => {
    const user = await seedUser()
    await rowAction(page, user.username, 'Suspend User')
    const confirm = page.getByRole('dialog', { name: 'Suspend User' }).getByRole('button', { name: 'Suspend User' })
    await expectExactlyOneWrite(page, setStatus(user.id), () => rapidClick(confirm), () => expect(toast(page, 'User status updated to suspended')).toBeVisible())
  })

  test('C-USR-35 Cancel and Escape send nothing and leave the status', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    await rowAction(page, user.username, 'Deactivate User')
    const dialog = page.getByRole('dialog', { name: 'Deactivate User' })
    await expectNoWrite(page, setStatus(user.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, user.username, 'Deactivate User')
    await expectNoWrite(page, setStatus(user.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await operator.getUser(user.id)).status).toBe('active')
  })

  test('C-USR-36 server error: the message is shown, the status is unchanged on screen', async ({ page, seedUser }) => {
    const user = await seedUser()
    await page.route(`**/api/v1/users/${user.id}/status`, (route) => route.fulfill({ status: 500, json: { success: false, error: 'Internal server error' } }))
    await openDetails(page, user)
    await headerAction(page, 'Deactivate User')
    await page.getByRole('dialog', { name: 'Deactivate User' }).getByRole('button', { name: 'Deactivate' }).click()
    await expect(toast(page, /Internal server error|went wrong|try again/i)).toBeVisible()
    await expect(toast(page, /status updated/)).toHaveCount(0)
    await expect(page.getByRole('main').last().getByText('active', { exact: true })).toBeVisible()
  })

  test('C-USR-37 keyboard only: open the row menu, pick Suspend, confirm', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    const row = await openListingFor(page, user.username)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    // Menu typeahead: "S" moves to the first item starting with it.
    await page.keyboard.press('s')
    await expect(page.getByRole('menuitem', { name: 'Suspend User' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Suspend User' })
    const confirm = dialog.getByRole('button', { name: 'Suspend User' })
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(confirm).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'User status updated to suspended')).toBeVisible()
    expect((await operator.getUser(user.id)).status).toBe('suspended')
  })

  test('C-USR-38 axe scan and raw-key check: status confirm dialog and the toast', async ({ page, seedUser }) => {
    const user = await seedUser()
    await rowAction(page, user.username, 'Suspend User')
    const dialog = page.getByRole('dialog', { name: 'Suspend User' })
    await expectAccessible(page, 'suspend dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'suspend dialog')
    await dialog.getByRole('button', { name: 'Suspend User' }).click()
    await expect(toast(page, 'User status updated to suspended')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'status toast')
  })
})
