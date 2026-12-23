import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { linkIn, mailsFor, nextMail } from '../../../lib/qa/inviteMail'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { pickHeaderAction, pickRowAction } from '../../../lib/qa/authSeed'
import { HEADER_KBD, invitesFor, openDetails, openListingFor, SERVER_ERROR, SERVER_ERROR_TEXT, seedInvite } from './invites'

// Console › Invites › listing, details, resend and revoke
// (docs/qa/README.md, console/invites C-INV-20…).

const resend = (id: string) => ({ method: 'POST', path: `/api/v1/invite/${id}/resend` }) as const
const revoke = (id: string) => ({ method: 'DELETE', path: `/api/v1/invite/${id}` }) as const

test.describe.configure({ timeout: 90_000 })

test.describe('invitations listing', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-INV-20 search finds an invitation by address; a miss shows the empty state', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await page.goto('/invites')
    const search = page.getByRole('textbox', { name: /Search invitations/ })
    await search.fill(invite.email)
    await expect(page.getByRole('row').filter({ hasText: invite.email })).toHaveCount(1)
    await search.fill(`nobody-${Date.now()}@e2e.test`)
    await expect(page.getByRole('row').filter({ hasText: invite.email })).toHaveCount(0)
    await expect(page.getByText(/No (invitations|results)/).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'invitations, no results')
  })

  test('C-INV-21 the status filter narrows the list and survives a reload', async ({ page, operator }) => {
    const [pending, revoked] = [await seedInvite(operator), await seedInvite(operator)]
    await operator.api('DELETE', `/api/v1/invite/${revoked.invite_id}`)
    await page.goto('/invites')
    await expect(page.getByRole('row').filter({ hasText: revoked.email })).toHaveCount(1)
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.getByRole('checkbox', { name: 'revoked', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('row').filter({ hasText: pending.email })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: revoked.email })).toHaveCount(1)
    await page.reload()
    await expect(page.getByRole('row').filter({ hasText: pending.email })).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: revoked.email })).toContainText('Revoked')
  })

  test('C-INV-22 the empty list says "No invitations yet"', async ({ page }) => {
    await page.route('**/api/v1/invite', (route) =>
      route.request().method() === 'GET' ? route.fulfill({ status: 200, json: { success: true, data: [], message: 'ok' } }) : route.fallback(),
    )
    await page.goto('/invites')
    await expect(page.getByText('No invitations yet')).toBeVisible()
    await expectAccessible(page, '/invites empty', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/invites empty')
  })

  test('C-INV-23 every status is a translated label and only a pending invitation offers Resend and Revoke', async ({ page }) => {
    const base = {
      expires_at: '2027-01-01T00:00:00Z',
      created_at: '2026-12-01T00:00:00Z',
      used_at: null,
    }
    const rows = ['pending', 'accepted', 'expired', 'revoked'].map((status, i) => ({
      invite_id: `00000000-0000-4000-8000-00000000000${i + 1}`,
      invited_email: `status-${status}@e2e.test`,
      status,
      ...base,
    }))
    await page.route('**/api/v1/invite', (route) =>
      route.request().method() === 'GET' ? route.fulfill({ status: 200, json: { success: true, data: rows, message: 'ok' } }) : route.fallback(),
    )
    await page.goto('/invites')
    const expected: Record<string, [string, string[]]> = {
      pending: ['Pending', ['View Details', 'Resend Invitation', 'Revoke Invitation']],
      accepted: ['Accepted', ['View Details']],
      expired: ['Expired', ['View Details']],
      revoked: ['Revoked', ['View Details']],
    }
    for (const [status, [label, items]] of Object.entries(expected)) {
      const row = page.getByRole('row').filter({ hasText: `status-${status}@e2e.test` })
      await expect(row).toContainText(label)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem'), status).toHaveText(items)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
    }
    await expectNoRawTranslationKeys(page, 'invitations, all statuses')
  })

  test('C-INV-24 a row opens the details page; back returns to the same filtered list', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    const row = await openListingFor(page, invite.email)
    const listUrl = page.url()
    await row.getByRole('cell').first().click()
    await expect(page).toHaveURL(new RegExp(`/invites/${invite.invite_id}$`))
    await page.goBack()
    await expect(page).toHaveURL(listUrl)
    await expect(page.getByRole('row').filter({ hasText: invite.email })).toHaveCount(1)
  })

  test('C-INV-25 keyboard only: Tab reaches search, then Invite User; Enter opens /invites/create', async ({ page }) => {
    await page.goto('/invites')
    await page.getByRole('textbox', { name: /Search invitations/ }).focus()
    const invite = page.getByRole('button', { name: 'Invite User' })
    for (let i = 0; i < 6 && !(await invite.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(invite).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/invites\/create$/)
  })
})

test.describe('invitation details', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-INV-30 a pending invitation shows its address, status, flow, dates and the Resend action', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await openDetails(page, invite)
    const main = page.getByRole('main').last()
    await expect(main).toContainText('Pending')
    await expect(main).toContainText('Onboards via default registration')
    await expect(main).toContainText('Default registration')
    await expect(main).toContainText('Expires')
    await expect(page.getByRole('button', { name: 'Resend', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Open actions' })).toBeVisible()
    await expectAccessible(page, '/invites/:id', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/invites/:id')
  })

  test('C-INV-31 an unknown invitation id shows "Invitation not found", no crash, no raw keys', async ({ page }) => {
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/invites/${id}`)
      await expect(page.getByText('Invitation not found')).toBeVisible()
      await expectNoRawTranslationKeys(page, `/invites/${id}`)
    }
  })

  test('C-INV-32 a revoked invitation has no actions on its details page', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await operator.api('DELETE', `/api/v1/invite/${invite.invite_id}`)
    await openDetails(page, invite)
    await expect(page.getByRole('main').last()).toContainText('Revoked')
    await expect(page.getByRole('button', { name: 'Resend', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
  })
})

test.describe('resend and revoke', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-INV-40 resend from the row: no confirm, the toast, a second mail with a fresh link', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    const first = linkIn(await nextMail(invite.email, 0), 'invite_token')
    const row = await openListingFor(page, invite.email)
    await expectExactlyOneWrite(page, resend(invite.invite_id), () => pickRowAction(page, row, 'Resend Invitation'), () =>
      expect(toast(page, 'Invitation resent — a fresh link is on its way')).toBeVisible(),
    )
    const second = linkIn(await nextMail(invite.email, 1), 'invite_token')
    expect(second).not.toBe(first)
    expect(mailsFor(invite.email)).toHaveLength(2)
    const [saved] = await invitesFor(operator, invite.email)
    expect(saved.status).toBe('pending')
    expect(new Date(saved.expires_at).getTime()).toBeGreaterThanOrEqual(new Date(invite.expires_at).getTime())
  })

  test('C-INV-41 resend from the details header; a double click sends one POST and one mail', async ({ page, operator }) => {
    knownBug('UIX-254', 'the Resend button of the invitation details accepts a second click while the first request is in flight')
    const invite = await seedInvite(operator)
    await nextMail(invite.email, 0)
    await openDetails(page, invite)
    await expectExactlyOneWrite(page, resend(invite.invite_id), () => rapidClick(page.getByRole('button', { name: 'Resend', exact: true })), () =>
      expect(toast(page, 'Invitation resent')).toBeVisible(),
    )
    await nextMail(invite.email, 1)
    expect(mailsFor(invite.email)).toHaveLength(2)
  })

  test('C-INV-42 revoke from the row: the dialog names the address; Cancel writes nothing; Revoke answers with a toast, the badge and the API', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    const row = await openListingFor(page, invite.email)
    await pickRowAction(page, row, 'Revoke Invitation')
    const dialog = page.getByRole('dialog', { name: 'Revoke Invitation' })
    await expect(dialog).toContainText(`Revoke the invitation to ${invite.email}? Their sign-up link will stop working.`)
    await expectNoWrite(page, revoke(invite.invite_id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await invitesFor(operator, invite.email))[0].status).toBe('pending')
    await pickRowAction(page, row, 'Revoke Invitation')
    await expectExactlyOneWrite(page, revoke(invite.invite_id), () => dialog.getByRole('button', { name: 'Revoke', exact: true }).click(), () =>
      expect(toast(page, 'Invitation revoked')).toBeVisible(),
    )
    await expect(row).toContainText('Revoked')
    expect((await invitesFor(operator, invite.email))[0].status).toBe('revoked')
  })

  test('C-INV-43 revoke from the details header; a double click on Revoke sends one DELETE', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await openDetails(page, invite)
    await pickHeaderAction(page, 'Revoke Invitation')
    const dialog = page.getByRole('dialog', { name: 'Revoke Invitation' })
    await expectExactlyOneWrite(page, revoke(invite.invite_id), () => rapidClick(dialog.getByRole('button', { name: 'Revoke', exact: true })), () =>
      expect(toast(page, 'Invitation revoked')).toBeVisible(),
    )
    await expect(page.getByRole('main').last()).toContainText('Revoked')
    await expect(page.getByRole('button', { name: 'Resend', exact: true })).toHaveCount(0)
  })

  test('C-INV-44 a revoked invitation cannot be revoked or resent again: the API answers a 4xx', async ({ operator }) => {
    const invite = await seedInvite(operator)
    await operator.api('DELETE', `/api/v1/invite/${invite.invite_id}`)
    for (const [m, u] of [['POST', `/api/v1/invite/${invite.invite_id}/resend`], ['DELETE', `/api/v1/invite/${invite.invite_id}`]] as const) {
      const res = await operator.raw(m, u)
      expect(res.status(), `${m} ${u}`).toBeGreaterThanOrEqual(400)
      expect(res.status()).toBeLessThan(500)
    }
    expect((await invitesFor(operator, invite.email))[0].status).toBe('revoked')
  })

  test('C-INV-45 server error on resend and on revoke: shown, nothing claims success, the invitation stays pending', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await page.route(`**/api/v1/invite/${invite.invite_id}**`, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await openDetails(page, invite)
    await page.getByRole('button', { name: 'Resend', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /resent/)).toHaveCount(0)
    await pickHeaderAction(page, 'Revoke Invitation')
    const dialog = page.getByRole('dialog', { name: 'Revoke Invitation' })
    await dialog.getByRole('button', { name: 'Revoke', exact: true }).click()
    await expect(toast(page, /Invitation revoked/)).toHaveCount(0)
    await expect(page.getByRole('main').last()).not.toContainText('Revoked')
    expect((await invitesFor(operator, invite.email))[0].status).toBe('pending')
    await expectNoRawTranslationKeys(page, 'invitation details after a 500')
  })

  test('C-INV-46 a real 4xx on resend (already revoked elsewhere) is shown to the user', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await openDetails(page, invite)
    await operator.api('DELETE', `/api/v1/invite/${invite.invite_id}`)
    await page.getByRole('button', { name: 'Resend', exact: true }).click()
    await expect(toast(page, /cannot be resent/)).toBeVisible()
    await expect(toast(page, /Invitation resent/)).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Resend', exact: true })).toBeEnabled()
  })

  test('C-INV-47 reload with the revoke dialog open closes it and writes nothing; Back after revoking sends no second DELETE', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    await openDetails(page, invite)
    await pickHeaderAction(page, 'Revoke Invitation')
    await expect(page.getByRole('dialog', { name: 'Revoke Invitation' })).toBeVisible()
    await expectNoWrite(page, revoke(invite.invite_id), () => page.reload(), () => expect(page.getByRole('heading', { name: invite.email })).toBeVisible())
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect((await invitesFor(operator, invite.email))[0].status).toBe('pending')
    await pickHeaderAction(page, 'Revoke Invitation')
    await page.getByRole('dialog', { name: 'Revoke Invitation' }).getByRole('button', { name: 'Revoke', exact: true }).click()
    await expect(toast(page, 'Invitation revoked')).toBeVisible()
    await expectNoWrite(page, revoke(invite.invite_id), () => page.goBack(), () => expect(page).not.toHaveURL(new RegExp(`/invites/${invite.invite_id}$`)))
  })

  async function openRevokeByKeyboard(page: import('@playwright/test').Page, email: string) {
    const row = await openListingFor(page, email)
    await row.getByRole('button', { name: 'Open menu' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Resend Invitation' })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menuitem', { name: 'Revoke Invitation' })).toBeFocused()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Revoke Invitation' })
    await expect(dialog).toBeVisible()
    return dialog
  }

  test('C-INV-48 keyboard only: open the row menu, choose Revoke, scan the dialog, Escape cancels and writes nothing', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    const dialog = await openRevokeByKeyboard(page, invite.email)
    await expectAccessible(page, 'revoke dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'revoke dialog')
    await expectNoWrite(page, revoke(invite.invite_id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect((await invitesFor(operator, invite.email))[0].status).toBe('pending')
  })

  test('C-INV-50 keyboard only: after Escape on the revoke dialog focus stays on the page, not on the body', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    const dialog = await openRevokeByKeyboard(page, invite.email)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(page.locator('body')).not.toBeFocused()
  })

  test('C-INV-49 axe scan and raw-key check: the listing, the row menu and the details menu', async ({ page, operator }) => {
    const invite = await seedInvite(operator)
    const row = await openListingFor(page, invite.email)
    await expectAccessible(page, '/invites', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/invites')
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
    await page.keyboard.press('Escape')
    await openDetails(page, invite)
    await page.getByRole('button', { name: 'Open actions' }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page, 'details menu', { include: '[role="menu"]' })
  })
})
