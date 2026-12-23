import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import {
  addMember,
  addMemberApi,
  getTenant,
  invite,
  listMembers,
  memberAction,
  memberCard,
  memberRole,
  narrowCandidates,
  openAddMember,
  openMembers,
  removeMember,
  SERVER_ERROR,
  SERVER_ERROR_TEXT,
} from './tenants'

// Console › Tenants › members tab: add, change role, invite, transfer ownership
// and remove (docs/qa/README.md, console/tenants C-TEN-60…).

test.describe.configure({ timeout: 90_000 })

test.describe('tenant members', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-TEN-60 add a member: search, tick, Add Member; toast, listed with the Member badge, the API has the row', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-mem')
    const user = await seedUser({ label: 'qa-mem' })
    await openMembers(page, tenant)
    await expect(page.getByText('No members yet')).toBeVisible()
    const dialog = await openAddMember(page, user.username)
    await expect(dialog.getByText(user.email)).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Add Member', exact: true })).toBeDisabled()
    await dialog.getByRole('checkbox').check()
    await expect(dialog.getByText('1 user selected')).toBeVisible()
    await expectExactlyOneWrite(page, addMember(tenant.id), () => dialog.getByRole('button', { name: 'Add Member', exact: true }).click(), () =>
      expect(toast(page, 'Member added successfully')).toBeVisible(),
    )
    await expect(dialog).toBeHidden()
    await expect(memberCard(page, user.email)).toContainText('member')
    const rows = await listMembers(operator, tenant.id)
    expect(rows.map((m) => [m.user.email, m.role])).toEqual([[user.email, 'member']])
  })

  test('C-TEN-61 adding the first member as Owner (root IT) makes a pending tenant active', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-first')
    const user = await seedUser({ label: 'qa-owner' })
    expect((await getTenant(operator, tenant.id)).status).toBe('pending')
    await openMembers(page, tenant)
    const dialog = await openAddMember(page, user.username)
    await dialog.getByRole('combobox', { name: /Member Role/ }).click()
    await page.getByRole('option', { name: 'Owner', exact: true }).click()
    await dialog.getByRole('checkbox').check()
    await dialog.getByRole('button', { name: 'Add Member', exact: true }).click()
    await expect(toast(page, 'Member added successfully')).toBeVisible()
    expect((await listMembers(operator, tenant.id))[0]).toMatchObject({ role: 'owner' })
    expect((await getTenant(operator, tenant.id)).status).toBe('active')
  })

  test('C-TEN-62 a user who is already a member is not offered again in Add Member', async ({ page, operator, seedUser }) => {
    knownBug('UIX-268', 'Add Member keeps offering users who are already members: it compares the pool user id with the tenant copy\'s id')
    const tenant = await operator.tenant('qa-dupmem')
    const user = await seedUser({ label: 'qa-dupmem' })
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await narrowCandidates(page, user.username)
    await page.getByRole('button', { name: 'Add Member', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Member to Tenant' })
    await expect(dialog.getByText('All active users have already been added as members')).toBeVisible()
    await expect(dialog.getByRole('checkbox')).toHaveCount(0)
  })

  test('C-TEN-89 adding a user who is already a member is refused by the API with 409; nothing is duplicated', async ({ operator, seedUser }) => {
    const tenant = await operator.tenant('qa-dupadd')
    const user = await seedUser({ label: 'qa-dupadd' })
    await addMemberApi(operator, tenant.id, user)
    expect((await operator.raw('POST', `/api/v1/tenants/${tenant.id}/members`, { user_id: user.id, role: 'member' })).status()).toBe(409)
    expect(await listMembers(operator, tenant.id)).toHaveLength(1)
  })

  test('C-TEN-63 Add Member sends exactly one POST and adds one member', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-mem2x')
    const user = await seedUser({ label: 'qa-mem2x' })
    await openMembers(page, tenant)
    const dialog = await openAddMember(page, user.username)
    await dialog.getByRole('checkbox').check()
    await expectExactlyOneWrite(page, addMember(tenant.id), () => dialog.getByRole('button', { name: 'Add Member', exact: true }).click(), () =>
      expect(toast(page, 'Member added successfully')).toBeVisible(),
    )
    expect(await listMembers(operator, tenant.id)).toHaveLength(1)
  })

  test('C-TEN-64 POST members answers 500 (stubbed): error toast, the dialog stays with the user ticked, nothing added', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-mem500')
    const user = await seedUser({ label: 'qa-mem500' })
    await openMembers(page, tenant)
    const dialog = await openAddMember(page, user.username)
    await dialog.getByRole('checkbox').check()
    await page.route(`**/api/v1/tenants/${tenant.id}/members`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await dialog.getByRole('button', { name: 'Add Member', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Member added successfully')).toHaveCount(0)
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('checkbox')).toBeChecked()
    await expect(dialog.getByRole('button', { name: 'Add Member', exact: true })).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'add member, server error')
    expect(await listMembers(operator, tenant.id)).toHaveLength(0)
  })

  test('C-TEN-65 Cancel and Escape on Add Member write nothing; reopening shows no leftover selection', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-memcancel')
    const user = await seedUser({ label: 'qa-memcancel' })
    await openMembers(page, tenant)
    let dialog = await openAddMember(page, user.username)
    await dialog.getByRole('checkbox').check()
    await expectNoWrite(page, addMember(tenant.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    dialog = await openAddMember(page, user.username)
    await expect(dialog.getByRole('checkbox')).not.toBeChecked()
    await expectNoWrite(page, addMember(tenant.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect(await listMembers(operator, tenant.id)).toHaveLength(0)
  })

  test('C-TEN-66 change a member\'s role: Save role waits for a change; toast "Role updated", the badge and the API agree', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-role')
    const user = await seedUser({ label: 'qa-role' })
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await memberAction(page, user.email, 'Update Role')
    const dialog = page.getByRole('dialog', { name: 'Change role' })
    await expect(dialog.getByRole('button', { name: 'Save role' })).toBeDisabled()
    await dialog.getByRole('combobox', { name: /Role/ }).click()
    await page.getByRole('option', { name: 'Admin', exact: true }).click()
    await expectExactlyOneWrite(page, memberRole(tenant.id), () => dialog.getByRole('button', { name: 'Save role' }).click(), () =>
      expect(toast(page, 'Role updated')).toBeVisible(),
    )
    await expect(memberCard(page, user.email)).toContainText('admin')
    expect((await listMembers(operator, tenant.id))[0].role).toBe('admin')
  })

  test('C-TEN-67 PATCH role answers 500 (stubbed): error toast, no success, the role stays', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-role500')
    const user = await seedUser({ label: 'qa-role500' })
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await memberAction(page, user.email, 'Update Role')
    const dialog = page.getByRole('dialog', { name: 'Change role' })
    await dialog.getByRole('combobox', { name: /Role/ }).click()
    await page.getByRole('option', { name: 'Admin', exact: true }).click()
    await page.route(/\/members\/[^/]+\/role$/, (route) => route.fulfill(SERVER_ERROR))
    await dialog.getByRole('button', { name: 'Save role' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Role updated')).toHaveCount(0)
    await expect(dialog).toBeVisible()
    expect((await listMembers(operator, tenant.id))[0].role).toBe('member')
  })

  test('C-TEN-68 the role endpoint refuses a role outside owner/admin/member, and a second owner (crafted requests)', async ({ operator, seedUser }) => {
    const tenant = await operator.tenant('qa-badrole')
    const [owner, other] = [await seedUser({ label: 'qa-ow' }), await seedUser({ label: 'qa-ot' })]
    await addMemberApi(operator, tenant.id, owner, 'owner')
    const member = await addMemberApi(operator, tenant.id, other)
    for (const role of ['superuser', '', 'OWNER']) {
      expect((await operator.raw('PATCH', `/api/v1/tenants/${tenant.id}/members/${member.tenant_member_id}/role`, { role })).status(), role).toBe(400)
    }
    expect((await operator.raw('POST', `/api/v1/tenants/${tenant.id}/members`, { user_id: other.id, role: 'boss' })).status()).toBe(400)
    expect((await listMembers(operator, tenant.id)).filter((m) => m.role === 'owner')).toHaveLength(1)
  })

  test('C-TEN-69 invite a member (the send is stubbed, the stack has no email provider): Send invitation waits for a valid email; toast names the address; one POST', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-inv')
    await openMembers(page, tenant)
    await page.getByRole('button', { name: 'Invite', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Invite member' })
    const send = dialog.getByRole('button', { name: 'Send invitation' })
    await expect(send).toBeDisabled()
    for (const bad of ['plain', 'no-domain@', '@no-local.test', 'two words@x.test', 'a@b']) {
      await dialog.getByRole('textbox', { name: /Email/ }).fill(bad)
      await expect(send, bad).toBeDisabled()
    }
    const email = `${uniqueName('qa-invitee')}@e2e.test`
    await dialog.getByRole('textbox', { name: /Email/ }).fill(`  ${email}  `)
    await expect(send).toBeEnabled()
    // The stack has no email provider, so the send itself cannot succeed here (C-TEN-84): the answer is stubbed.
    await page.route(`**/api/v1/tenants/${tenant.id}/members/invites`, (route) => route.fulfill({ status: 201, json: { success: true, data: {}, message: 'Invitation sent' } }))
    const res = await expectExactlyOneWrite(page, invite(tenant.id), () => send.click(), () => expect(toast(page, `Invitation sent to ${email}`)).toBeVisible())
    expect(res.status()).toBe(201)
    expect(JSON.parse(res.request().postData() ?? '{}')).toMatchObject({ email, role: 'member' })
    await expect(dialog).toBeHidden()
  })

  test('C-TEN-70 invite server rules: an email over 255 characters, a malformed email and an unknown role are refused (crafted requests)', async ({ operator }) => {
    const tenant = await operator.tenant('qa-invrules')
    const long = `${'a'.repeat(250)}@e2e.test`
    for (const body of [{ email: long, role: 'member' }, { email: 'not-an-email', role: 'member' }, { email: 'x@e2e.test', role: 'root' }, { email: '', role: 'member' }, { role: 'member' }]) {
      expect((await operator.raw('POST', `/api/v1/tenants/${tenant.id}/members/invites`, body)).status(), JSON.stringify(body).slice(0, 60)).toBe(400)
    }
  })

  test('C-TEN-71 POST invites answers 500 (stubbed): error toast, the dialog keeps the address, no success', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-inv500')
    await openMembers(page, tenant)
    await page.getByRole('button', { name: 'Invite', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Invite member' })
    await dialog.getByRole('textbox', { name: /Email/ }).fill('keep@e2e.test')
    await page.route(`**/api/v1/tenants/${tenant.id}/members/invites`, (route) => route.fulfill(SERVER_ERROR))
    await dialog.getByRole('button', { name: 'Send invitation' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /Invitation sent/)).toHaveCount(0)
    await expect(dialog.getByRole('textbox', { name: /Email/ })).toHaveValue('keep@e2e.test')
    await expectNoRawTranslationKeys(page, 'invite, server error')
  })

  test('C-TEN-72 transfer ownership (root IT reassigning): Transfer needs a new owner and a reason; roles swap, the API agrees', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-xfer')
    const [oldOwner, next] = [await seedUser({ label: 'qa-old' }), await seedUser({ label: 'qa-new' })]
    await addMemberApi(operator, tenant.id, oldOwner, 'owner')
    await addMemberApi(operator, tenant.id, next)
    await openMembers(page, tenant)
    await memberAction(page, oldOwner.email, 'Transfer Ownership')
    const dialog = page.getByRole('dialog', { name: 'Transfer Ownership' })
    const transfer = dialog.getByRole('button', { name: 'Transfer Ownership' })
    await expect(transfer).toBeDisabled()
    await dialog.getByRole('checkbox').check()
    await expect(transfer, 'a member is picked but the reason is empty').toBeDisabled()
    await dialog.getByRole('textbox', { name: /Reason/ }).fill('   ')
    await expect(transfer, 'a blank reason').toBeDisabled()
    await dialog.getByRole('textbox', { name: /Reason/ }).fill('Owner left the company')
    await expectExactlyOneWrite(page, memberRole(tenant.id), () => transfer.click(), () => expect(toast(page, 'Ownership transferred successfully')).toBeVisible())
    const rows = await listMembers(operator, tenant.id)
    expect(rows.find((m) => m.user.email === next.email)?.role).toBe('owner')
    expect(rows.find((m) => m.user.email === oldOwner.email)?.role).toBe('member')
  })

  test('C-TEN-73 PATCH role answers 500 on a transfer (stubbed): error toast, the owner stays', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-xfer500')
    const [oldOwner, next] = [await seedUser({ label: 'qa-old' }), await seedUser({ label: 'qa-new' })]
    await addMemberApi(operator, tenant.id, oldOwner, 'owner')
    await addMemberApi(operator, tenant.id, next)
    await openMembers(page, tenant)
    await memberAction(page, oldOwner.email, 'Transfer Ownership')
    const dialog = page.getByRole('dialog', { name: 'Transfer Ownership' })
    await dialog.getByRole('checkbox').check()
    await dialog.getByRole('textbox', { name: /Reason/ }).fill('Stubbed failure')
    await page.route(/\/members\/[^/]+\/role$/, (route) => route.fulfill(SERVER_ERROR))
    await dialog.getByRole('button', { name: 'Transfer Ownership' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Ownership transferred successfully')).toHaveCount(0)
    await expect(dialog).toBeVisible()
    expect((await listMembers(operator, tenant.id)).find((m) => m.user.email === oldOwner.email)?.role).toBe('owner')
  })

  test('C-TEN-74 with no other active member the transfer dialog says so and offers nothing to pick', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-xfer0')
    const owner = await seedUser({ label: 'qa-solo' })
    await addMemberApi(operator, tenant.id, owner, 'owner')
    await openMembers(page, tenant)
    await memberAction(page, owner.email, 'Transfer Ownership')
    const dialog = page.getByRole('dialog', { name: 'Transfer Ownership' })
    await expect(dialog.getByText(/No other active members/)).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Transfer Ownership' })).toBeDisabled()
  })

  test('C-TEN-75 remove a member: type their username; toast, gone from the list and the API; the owner has no Remove', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-rm')
    const [owner, user] = [await seedUser({ label: 'qa-rmown' }), await seedUser({ label: 'qa-rmmem' })]
    await addMemberApi(operator, tenant.id, owner, 'owner')
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await memberCard(page, owner.email).getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Transfer Ownership'])
    await page.keyboard.press('Escape')
    await memberAction(page, user.email, 'Remove Member')
    const dialog = page.getByRole('dialog', { name: 'Remove Member' })
    await expect(dialog).toContainText('from the tenant?')
    await expect(dialog).toContainText('every session it holds is signed out')
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(user.username)
    await expectExactlyOneWrite(page, removeMember(tenant.id), () => rapidClick(confirm), () => expect(toast(page, 'Member removed successfully')).toBeVisible())
    await expect(page.getByText(user.email, { exact: true })).toHaveCount(0)
    expect((await listMembers(operator, tenant.id)).map((m) => m.user.email)).toEqual([owner.email])
  })

  test('C-TEN-76 Cancel on Remove sends no DELETE; DELETE answering 500 (stubbed) shows an error and keeps the member', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-rm500')
    const user = await seedUser({ label: 'qa-rm500' })
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await memberAction(page, user.email, 'Remove Member')
    const dialog = page.getByRole('dialog', { name: 'Remove Member' })
    await dialog.getByRole('textbox').fill(user.username)
    await expectNoWrite(page, removeMember(tenant.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await memberAction(page, user.email, 'Remove Member')
    await dialog.getByRole('textbox').fill(user.username)
    await page.route(/\/members\/[^/]+$/, (route) => (route.request().method() === 'DELETE' ? route.fulfill(SERVER_ERROR) : route.continue()))
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Member removed successfully')).toHaveCount(0)
    expect(await listMembers(operator, tenant.id)).toHaveLength(1)
  })

  test('C-TEN-77 a removed member\'s account in the tenant is deactivated: they are no longer listed as an active member', async ({ operator, seedUser }) => {
    const tenant = await operator.tenant('qa-rmfx')
    const user = await seedUser({ label: 'qa-rmfx' })
    const member = await addMemberApi(operator, tenant.id, user)
    expect((await operator.raw('DELETE', `/api/v1/tenants/${tenant.id}/members/${member.tenant_member_id}`)).status()).toBeLessThan(300)
    expect((await listMembers(operator, tenant.id)).filter((m) => m.user.email === user.email)).toHaveLength(0)
    // The user in the shared pool is untouched.
    expect((await operator.getUser(user.id)).status).toBe('active')
  })

  test('C-TEN-78 the members search filters by name, email and username; a miss shows "No members found"; the tab survives a reload', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-memsearch')
    const [a, b] = [await seedUser({ label: 'qa-sa' }), await seedUser({ label: 'qa-sb' })]
    await addMemberApi(operator, tenant.id, a)
    await addMemberApi(operator, tenant.id, b)
    await openMembers(page, tenant)
    await expect(page.getByText(a.email, { exact: true })).toBeVisible()
    const search = page.getByPlaceholder('Search members…')
    await search.fill(a.username)
    await expect(page.getByText(b.email, { exact: true })).toHaveCount(0)
    await search.fill(b.email)
    await expect(page.getByText(a.email, { exact: true })).toHaveCount(0)
    await search.fill(uniqueName('nobody'))
    await expect(page.getByText('No members found')).toBeVisible()
    await page.reload()
    await expect(page).toHaveURL(/tab=members/)
    await expect(page.getByText('Tenant Members')).toBeVisible()
  })

  test('C-TEN-79 a tenant\'s members cannot be reached through another tenant\'s URL (crafted requests answer 404)', async ({ operator, seedUser }) => {
    const [one, two] = [await operator.tenant('qa-iso1'), await operator.tenant('qa-iso2')]
    const user = await seedUser({ label: 'qa-iso' })
    const member = await addMemberApi(operator, one.id, user)
    const base = `/api/v1/tenants/${two.id}/members/${member.tenant_member_id}`
    expect((await operator.raw('PATCH', `${base}/role`, { role: 'admin' })).status()).toBe(404)
    expect((await operator.raw('DELETE', base)).status()).toBe(404)
    expect((await listMembers(operator, one.id))[0]).toMatchObject({ role: 'member' })
    expect(await listMembers(operator, two.id)).toHaveLength(0)
  })

  test('C-TEN-80 keyboard only: Enter opens Add Member, Space ticks the user, Enter on Add Member', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-memkbd')
    const user = await seedUser({ label: 'qa-memkbd' })
    await openMembers(page, tenant)
    await narrowCandidates(page, user.username)
    await page.getByRole('button', { name: 'Add Member', exact: true }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Add Member to Tenant' })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('checkbox')).toHaveCount(1)
    await dialog.getByRole('checkbox').focus()
    await page.keyboard.press('Space')
    await expect(dialog.getByRole('checkbox')).toBeChecked()
    await dialog.getByRole('button', { name: 'Add Member', exact: true }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Member added successfully')).toBeVisible()
    expect(await listMembers(operator, tenant.id)).toHaveLength(1)
  })

  test('C-TEN-81 axe scan and raw-key check: the members tab and the add, invite, role, transfer and remove dialogs', async ({ page, operator, seedUser }) => {
    const tenant = await operator.tenant('qa-memscan')
    const [owner, user] = [await seedUser({ label: 'qa-scown' }), await seedUser({ label: 'qa-scmem' })]
    await addMemberApi(operator, tenant.id, owner, 'owner')
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await expect(page.getByText(user.email, { exact: true })).toBeVisible()
    await expectAccessible(page, 'tenant members tab')
    await expectNoRawTranslationKeys(page, 'tenant members tab')
    const dialogs: [string, () => Promise<void>, string][] = [
      ['add member', async () => void (await openAddMember(page, user.username)), 'Add Member to Tenant'],
      ['invite', () => page.getByRole('button', { name: 'Invite', exact: true }).click(), 'Invite member'],
      ['change role', () => memberAction(page, user.email, 'Update Role'), 'Change role'],
      ['transfer ownership', () => memberAction(page, owner.email, 'Transfer Ownership'), 'Transfer Ownership'],
      ['remove member', () => memberAction(page, user.email, 'Remove Member'), 'Remove Member'],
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

  test('C-TEN-82 closing a dialog by Escape returns focus to the control that opened it', async ({ page, operator }) => {
    const tenant = await operator.tenant('qa-memfocus')
    await openMembers(page, tenant)
    const invite = page.getByRole('button', { name: 'Invite', exact: true })
    await invite.click()
    await expect(page.getByRole('dialog', { name: 'Invite member' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(invite).toBeFocused()
  })

  test('C-TEN-83 the Add Member search narrows the list of users to what was typed', async ({ page, operator, seedUser }) => {
    knownBug('UIX-266', 'the Add Member search is never sent: the list stays the first 20 users of the pool')
    const tenant = await operator.tenant('qa-memq')
    const user = await seedUser({ label: 'qa-memq' })
    await openMembers(page, tenant)
    await page.getByRole('button', { name: 'Add Member', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Add Member to Tenant' })
    await expect(dialog.getByRole('checkbox').first()).toBeVisible()
    const sent: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('membership-candidates')) sent.push(r.url())
    })
    await dialog.getByPlaceholder('Search users by name or email…').fill(user.username)
    await expect.poll(() => sent.some((url) => url.includes(`search=${user.username}`))).toBe(true)
    await expect(dialog.getByRole('checkbox')).toHaveCount(1)
  })

  test('C-TEN-84 inviting a member while no email delivery is configured is answered with a message the admin can act on, not a bare 500', async ({ page, operator }) => {
    knownBug('TEN-030', 'POST /tenants/{id}/members/invites answers 500 "Failed to invite member" when the tenant and the system tenant have no email config')
    const tenant = await operator.tenant('qa-invnomail')
    expect((await operator.raw('GET', '/api/v1/email-config/status')).status()).toBeLessThan(500)
    await openMembers(page, tenant)
    await page.getByRole('button', { name: 'Invite', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Invite member' })
    await dialog.getByRole('textbox', { name: /Email/ }).fill(`${uniqueName('qa-nomail')}@e2e.test`)
    const response = page.waitForResponse((r) => r.url().endsWith('/members/invites'))
    await dialog.getByRole('button', { name: 'Send invitation' }).click()
    expect((await response).status()).toBeLessThan(500)
    await expect(toast(page, /email/i)).toBeVisible()
  })

  // UIX-226 / UIX-219 put the submit-once guard on the role and client dialogs; the tenant member dialogs
  // still rely on isPending re-rendering the button.
  test('C-TEN-85 double click on Add Member in the dialog: exactly one POST', async ({ page, operator, seedUser }) => {
    knownBug('UIX-267', 'the tenant member dialogs accept a second click while the first request is in flight')
    const tenant = await operator.tenant('qa-mem2x')
    const user = await seedUser({ label: 'qa-mem2x' })
    await openMembers(page, tenant)
    const dialog = await openAddMember(page, user.username)
    await dialog.getByRole('checkbox').check()
    await expectExactlyOneWrite(page, addMember(tenant.id), () => rapidClick(dialog.getByRole('button', { name: 'Add Member', exact: true })), () =>
      expect(toast(page, 'Member added successfully')).toBeVisible(),
    )
  })

  test('C-TEN-86 double click on Save role: exactly one PATCH', async ({ page, operator, seedUser }) => {
    knownBug('UIX-267', 'the tenant member dialogs accept a second click while the first request is in flight')
    const tenant = await operator.tenant('qa-role2x')
    const user = await seedUser({ label: 'qa-role2x' })
    await addMemberApi(operator, tenant.id, user)
    await openMembers(page, tenant)
    await memberAction(page, user.email, 'Update Role')
    const dialog = page.getByRole('dialog', { name: 'Change role' })
    await dialog.getByRole('combobox', { name: /Role/ }).click()
    await page.getByRole('option', { name: 'Admin', exact: true }).click()
    await expectExactlyOneWrite(page, memberRole(tenant.id), () => rapidClick(dialog.getByRole('button', { name: 'Save role' })), () => expect(toast(page, 'Role updated')).toBeVisible())
  })

  test('C-TEN-87 double click on Send invitation: exactly one POST', async ({ page, operator }) => {
    knownBug('UIX-267', 'the tenant member dialogs accept a second click while the first request is in flight')
    const tenant = await operator.tenant('qa-inv2x')
    await openMembers(page, tenant)
    await page.getByRole('button', { name: 'Invite', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Invite member' })
    const email = `${uniqueName('qa-invitee')}@e2e.test`
    await dialog.getByRole('textbox', { name: /Email/ }).fill(email)
    await page.route(`**/api/v1/tenants/${tenant.id}/members/invites`, (route) => route.fulfill({ status: 201, json: { success: true, data: {}, message: 'Invitation sent' } }))
    await expectExactlyOneWrite(page, invite(tenant.id), () => rapidClick(dialog.getByRole('button', { name: 'Send invitation' })), () => expect(toast(page, `Invitation sent to ${email}`)).toBeVisible())
  })

  test('C-TEN-88 double click on Transfer Ownership: exactly one PATCH', async ({ page, operator, seedUser }) => {
    knownBug('UIX-267', 'the tenant member dialogs accept a second click while the first request is in flight')
    const tenant = await operator.tenant('qa-xfer2x')
    const [oldOwner, next] = [await seedUser({ label: 'qa-old' }), await seedUser({ label: 'qa-new' })]
    await addMemberApi(operator, tenant.id, oldOwner, 'owner')
    await addMemberApi(operator, tenant.id, next)
    await openMembers(page, tenant)
    await memberAction(page, oldOwner.email, 'Transfer Ownership')
    const dialog = page.getByRole('dialog', { name: 'Transfer Ownership' })
    await dialog.getByRole('checkbox').check()
    await dialog.getByRole('textbox', { name: /Reason/ }).fill('Double click')
    await expectExactlyOneWrite(page, memberRole(tenant.id), () => rapidClick(dialog.getByRole('button', { name: 'Transfer Ownership' })), () =>
      expect(toast(page, 'Ownership transferred successfully')).toBeVisible(),
    )
  })
})
