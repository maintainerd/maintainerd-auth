import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { linkIn, mailsFor, nextMail, useMailSink } from '../../../lib/qa/inviteMail'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { HEADER_KBD, InviteForm, inviteEmail, invitesFor, SERVER_ERROR, SERVER_ERROR_TEXT, seedInvite } from './invites'

// Console › Invites › the Invite User form (docs/qa/README.md, console/invites C-INV-01…).

const SEND = { method: 'POST', path: '/api/v1/invite' } as const

test.describe.configure({ timeout: 90_000 })

test.describe('invite form', () => {
  test.beforeEach(async ({ page, admin, operator }) => {
    await useMailSink(operator)
    await signInToConsole(page, admin)
  })

  test('C-INV-01 happy path: send an invitation; toast, listed as pending, the mail carries the signed link', async ({ page, operator }) => {
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('qa-send')
    await form.email.fill(email)
    await form.send.click()
    await expect(toast(page, `Invitation sent to ${email}`)).toBeVisible()
    await expect(page).toHaveURL(/\/invites(\?|$)/)
    const [invite] = await invitesFor(operator, email)
    expect(invite).toMatchObject({ invited_email: email, status: 'pending' })
    expect(invite.registration_flow_id ?? null).toBeNull()
    expect(new Date(invite.expires_at).getTime()).toBeGreaterThan(Date.now())
    const link = new URL(linkIn(await nextMail(email), 'invite_token'))
    expect(link.pathname).toBe('/register/invite')
    expect(link.searchParams.get('email')).toBe(email)
    for (const k of ['invite_token', 'expires', 'sig', 'client_id']) expect(link.searchParams.get(k), k).toBeTruthy()
    await page.getByRole('textbox', { name: /Search invitations/ }).fill(email)
    await expect(page.getByRole('row').filter({ hasText: email })).toContainText('Pending')
  })

  test('C-INV-02 required: an empty email shows its own error and the summary, sends nothing', async ({ page }) => {
    const form = new InviteForm(page)
    await form.open()
    await expectNoWrite(page, SEND, () => form.send.click(), () => expect(form.summary).toBeVisible())
    await expect(form.emailError).toHaveText('Email is required')
    await expect(form.summary).toContainText(/1 field needs attention/)
    await expect(form.email).toHaveAttribute('aria-invalid', 'true')
    // Only blanks are as good as nothing.
    await form.email.fill('   ')
    await expectNoWrite(page, SEND, () => form.send.click(), () => expect(form.emailError).toHaveText('Email is required'))
  })

  test('C-INV-03 invalid formats: each malformed address is refused on the field, nothing is sent', async ({ page }) => {
    const form = new InviteForm(page)
    await form.open()
    for (const bad of ['plainaddress', 'no-at.example.com', '@e2e.test', 'a@', 'a b@e2e.test', 'a@@e2e.test', 'józef@e2e.test']) {
      await form.email.fill(bad)
      await expectNoWrite(page, SEND, () => form.send.click(), () => expect(form.emailError, bad).toHaveText('Enter a valid email address'))
      await expect(form.email).toHaveAttribute('aria-invalid', 'true')
    }
  })

  test('C-INV-04 boundaries: a 100 character address is sent and saved; 101 is refused; padding is trimmed', async ({ page, operator }) => {
    const form = new InviteForm(page)
    const local = (n: number) => `qa${'x'.repeat(n)}`
    const of100 = `${local(100 - '@e2e.test'.length - 2)}@e2e.test`
    expect(of100).toHaveLength(100)
    await form.open()
    await form.email.fill(of100)
    await expectExactlyOneWrite(page, SEND, () => form.send.click(), () => expect(toast(page, 'Invitation sent to')).toBeVisible())
    expect((await invitesFor(operator, of100)).map((i) => i.invited_email)).toEqual([of100])

    // 101 characters: the server refuses (Length 3–100); the user must see why on the field and keep the value.
    const of101 = `${local(100 - '@e2e.test'.length - 1)}@e2e.test`
    expect(of101).toHaveLength(101)
    await form.open()
    await form.email.fill(of101)
    await form.send.click()
    await expect(form.emailError).toBeVisible()
    await expect(form.email).toHaveValue(of101)
    await expect(form.send).toBeEnabled()
    expect(await invitesFor(operator, of101)).toHaveLength(0)

    // Leading and trailing blanks are trimmed before the address is sent.
    const padded = inviteEmail('qa-pad')
    await form.open()
    await form.email.fill(`  ${padded}  `)
    await form.send.click()
    await expect(toast(page, `Invitation sent to ${padded}`)).toBeVisible()
    expect((await invitesFor(operator, padded)).map((i) => i.invited_email)).toEqual([padded])
  })

  test('C-INV-05 the server enforces the same limits (crafted requests): length 2 and 101, no @, blank, a space, a non-ASCII local part', async ({ operator }) => {
    const long = `${'x'.repeat(95)}@e2e.test`
    for (const email of ['a@', 'ab', long, 'plainaddress', '   ', '', 'a b@e2e.test', 'józef@e2e.test']) {
      expect((await operator.raw('POST', '/api/v1/invite', { email })).status(), JSON.stringify(email)).toBe(400)
    }
    expect((await operator.raw('POST', '/api/v1/invite', {})).status()).toBe(400)
  })

  test('C-INV-06 double click Send Invite: one POST, one invitation, one mail', async ({ page, operator }) => {
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('qa-dbl')
    await form.email.fill(email)
    await expectExactlyOneWrite(page, SEND, () => rapidClick(form.send), () => expect(toast(page, `Invitation sent to ${email}`)).toBeVisible())
    expect(await invitesFor(operator, email)).toHaveLength(1)
    await nextMail(email)
    expect(mailsFor(email)).toHaveLength(1)
  })

  test('C-INV-07 server error: the toast says so, the form keeps the address and can be sent again', async ({ page, operator }) => {
    await page.route('**/api/v1/invite', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('qa-500')
    await form.email.fill(email)
    await form.send.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /Invitation sent/)).toHaveCount(0)
    await expect(page).toHaveURL(/\/invites\/create$/)
    await expect(form.email).toHaveValue(email)
    await expect(form.send).toBeEnabled()
    expect(await invitesFor(operator, email)).toHaveLength(0)
    await expectNoRawTranslationKeys(page, 'invite form after a 500')
  })

  test('C-INV-08 a real 4xx (101 characters) is shown to the user and nothing claims success', async ({ page }) => {
    const form = new InviteForm(page)
    await form.open()
    await form.email.fill(`${'y'.repeat(100)}@e2e.test`)
    const res = await expectExactlyOneWrite(page, SEND, () => form.send.click(), () => expect(toast(page, /between 3 and 100|Invalid|invalid/)).toBeVisible())
    expect(res.status()).toBe(400)
    await expect(toast(page, /Invitation sent/)).toHaveCount(0)
    await expectNoRawTranslationKeys(page, 'invite form after a 400')
  })

  test('C-INV-09 a delivery failure is reported and leaves no pending invitation behind', async ({ page, operator }) => {
    knownBug('IDP-038', 'POST /invite stores the invitation before the mail is sent, so a delivery failure answers 500 and leaves a pending invitation')
    // The mail sink refuses recipients starting with "reject-": the send fails after the invite was stored.
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('reject')
    await form.email.fill(email)
    await form.send.click()
    await expect(toast(page, /Failed to send invite|Internal server error|try again/i)).toBeVisible()
    await expect(toast(page, /Invitation sent/)).toHaveCount(0)
    await expect(form.email).toHaveValue(email)
    await expect.poll(async () => (await invitesFor(operator, email)).filter((i) => i.status === 'pending').length, { message: 'a pending invitation whose mail never went out' }).toBe(0)
  })

  test('C-INV-10 a failed Send Invite is sent once: the console does not replay a write after a 5xx', async ({ page }) => {
    knownBug('UIX-253', 'mutations are retried once on a 5xx, so a failed POST that is not idempotent leaves the browser twice')
    await page.route('**/api/v1/invite', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new InviteForm(page)
    await form.open()
    await form.email.fill(inviteEmail('qa-retry'))
    await expectExactlyOneWrite(page, SEND, () => form.send.click(), () => expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible())
  })

  test('C-INV-11 inviting an address that already has a pending invitation does not create a second live link', async ({ operator }) => {
    knownBug('IDP-039', 'a second invitation to the same address, in any letter case, is stored next to the pending one: two live links')
    const first = await seedInvite(operator)
    const res = await operator.raw('POST', '/api/v1/invite', { email: first.email })
    expect([200, 201, 400, 409], `second invite answered ${res.status()}`).toContain(res.status())
    const pending = (await invitesFor(operator, first.email)).filter((i) => i.status === 'pending')
    expect(pending.length, 'pending invitations for one address').toBeLessThanOrEqual(1)
  })

  test('C-INV-18 an address differing only by case is the same address', async ({ operator }) => {
    knownBug('IDP-039', 'a second invitation to the same address, in any letter case, is stored next to the pending one: two live links')
    const first = await seedInvite(operator)
    await operator.raw('POST', '/api/v1/invite', { email: first.email.toUpperCase() })
    const pending = (await invitesFor(operator, first.email)).filter((i) => i.status === 'pending')
    expect(pending.length, 'pending invitations for one address, any case').toBeLessThanOrEqual(1)
  })

  test('C-INV-19 inviting an address that already belongs to a user of the tenant is refused', async ({ operator, seedUser }) => {
    knownBug('IDP-040', 'POST /invite accepts the address of an existing user: a link is mailed that can never complete a registration')
    const user = await seedUser()
    const res = await operator.raw('POST', '/api/v1/invite', { email: user.email })
    expect([400, 409], `inviting an existing user answered ${res.status()}`).toContain(res.status())
    expect((await invitesFor(operator, user.email)).filter((i) => i.status === 'pending')).toHaveLength(0)
  })

  test('C-INV-12 refresh mid-form: the browser asks first and nothing is sent', async ({ page, operator }) => {
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('qa-reload')
    await form.email.fill(email)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.email).toHaveValue('')
    expect(await invitesFor(operator, email)).toHaveLength(0)
  })

  test('C-INV-13 back mid-form: "Discard changes?" keeps or drops the address; back after sending sends no second invitation', async ({ page, operator }) => {
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('qa-back')
    await form.email.fill(email)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.email).toHaveValue(email)
    await page.getByRole('button', { name: 'Back to Invitations' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/invites(\?|$)/)

    await form.open()
    await form.email.fill(email)
    await form.send.click()
    await expect(toast(page, `Invitation sent to ${email}`)).toBeVisible()
    await expectNoWrite(page, SEND, () => page.goBack(), () => expect(page).toHaveURL(/\/invites\/create$/))
    expect(await invitesFor(operator, email)).toHaveLength(1)
  })

  test('C-INV-14 keyboard only: type the address, Tab through the fields and press Enter on Send Invite', async ({ page, operator }) => {
    const form = new InviteForm(page)
    await form.open()
    const email = inviteEmail('qa-kbd')
    await form.email.focus()
    await page.keyboard.type(email)
    await page.keyboard.press('Tab')
    await expect(form.flow).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.cancel).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.send).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, `Invitation sent to ${email}`)).toBeVisible()
    expect(await invitesFor(operator, email)).toHaveLength(1)
  })

  test('C-INV-15 keyboard only: the registration flow select opens, moves and closes with the keys and keeps focus', async ({ page }) => {
    const form = new InviteForm(page)
    await form.open()
    await form.flow.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(form.flow).toBeFocused()
  })

  test('C-INV-16 axe scan and raw-key check: the empty form, with the error shown, and the email-not-configured alert', async ({ page }) => {
    const form = new InviteForm(page)
    await form.open()
    await expectAccessible(page, '/invites/create', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/invites/create')
    await form.send.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/invites/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/invites/create with errors')
    await form.email.fill('x@e2e.test')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })

  test('C-INV-17 without a mail provider the form warns and offers "Configure email delivery"', async ({ page }) => {
    // The stack's mail is configured by other cases; the status is what the page reads.
    await page.route('**/api/v1/email-config/status', (route) =>
      route.fulfill({ status: 200, json: { success: true, data: { configured: false }, message: 'ok' } }),
    )
    const form = new InviteForm(page)
    await form.open()
    const alert = page.getByRole('alert').filter({ hasText: 'Email delivery is not configured' })
    await expect(alert).toBeVisible()
    await expectAccessible(page, '/invites/create without mail', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/invites/create without mail')
    await alert.getByRole('button', { name: 'Configure email delivery' }).click()
    await expect(page).toHaveURL(/\/messaging\?tab=email/)
  })
})
