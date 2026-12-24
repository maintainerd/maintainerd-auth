import { expect, knownBug, signInToConsole, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { linkIn, nextMail } from '../../../lib/qa/inviteMail'
import { flowRoleNames, roleAuthor, seedClient, seedFlow } from '../../../lib/qa/authSeed'
import { RP } from '../../../lib/seed'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { call, IDENTITY_API, NEXT_PASSWORD } from '../../../lib/stack'
import { invitesFor, openDetails, openListingFor, seedInvite } from './invites'

// Console › Invites › the invitation as the invitee lives it: the mailed link,
// the identity app's accept page, and what the console shows afterwards
// (docs/qa/README.md, console/invites C-INV-60…).

test.describe.configure({ timeout: 120_000 })

test.describe('accepting an invitation', () => {
  test('C-INV-60 accept in the identity app: the invitee sets a password, completes the profile step and is sent to the flow\'s callback', async ({ browser, operator }) => {
    const { author, role, dispose } = await roleAuthor(operator, 'qa-invrole')
    try {
      const client = await seedClient(operator, [`${RP}/callback`])
      const flow = await seedFlow(operator, { client, roleIds: [role.id], by: author })
      const invite = await seedInvite(operator, { by: author, registrationFlowId: flow.id, callbackUrl: `${RP}/callback` })
      const link = linkIn(await nextMail(invite.email), 'invite_token')
      const invitee = await browser.newContext({ ignoreHTTPSErrors: true })
      try {
        const tab = await invitee.newPage()
        await tab.goto(link)
        await expect(tab.getByText(invite.email)).toBeVisible()
        await tab.getByRole('textbox', { name: 'Password *', exact: true }).fill(NEXT_PASSWORD)
        await tab.getByRole('textbox', { name: 'Confirm password *' }).fill(NEXT_PASSWORD)
        await tab.getByRole('checkbox', { name: /I agree to the Terms/ }).check()
        await tab.getByRole('button', { name: 'Create account' }).click()
        // The invitee is signed in to the hosted login, and a new account has no profile yet: the
        // profile step comes first (identity/src/utils/postAuthRoute.ts). The callback is remembered
        // and resumed once the profile exists.
        await expect(tab.getByRole('heading', { name: 'Complete your profile' })).toBeVisible()
        await tab.getByRole('textbox', { name: /First Name/ }).fill('Ada')
        await tab.getByRole('textbox', { name: /Last Name/ }).fill('Lovelace')
        await tab.getByRole('combobox', { name: /Gender/ }).click()
        await tab.getByRole('option').first().click()
        await tab.getByRole('button', { name: /Create Profile|Creating/ }).click()
        // The callback is one of the flow client's redirect URIs: the invitee is sent there.
        await expect(tab).toHaveURL(new RegExp(`^${RP}/callback`))
        expect((await operator.findUsers(invite.email)).map((u) => u.email)).toEqual([invite.email])
      } finally {
        await invitee.close()
      }
    } finally {
      await dispose()
    }
  })

  test('C-INV-64 an accepted invitation: the user exists, verified, with the invited roles; the console shows it accepted; the link is spent', async ({
    browser,
    page,
    admin,
    operator,
  }) => {
    const { author, role, dispose } = await roleAuthor(operator, 'qa-invrole')
    try {
      const client = await seedClient(operator, [`${RP}/callback`])
      const flow = await seedFlow(operator, { client, roleIds: [role.id], by: author })
      const invite = await seedInvite(operator, { by: author, registrationFlowId: flow.id, callbackUrl: `${RP}/callback` })
      expect(invite.registration_flow_name).toBe(flow.name)
      const link = linkIn(await nextMail(invite.email), 'invite_token')

      // The invitee registers through the public endpoint with a valid username (C-INV-60 drives the same step in the browser).
      const url = new URL(link)
      const query = new URLSearchParams()
      for (const k of ['invite_token', 'expires', 'sig', 'email', 'client_id', 'callback_url']) query.set(k, url.searchParams.get(k) ?? '')
      const identityApi = await apiFromRandomIp(IDENTITY_API)
      try {
        await call(identityApi, 'POST', `/api/v1/register/invite?${query}`, { body: { username: uniqueName('qa-invitee'), password: NEXT_PASSWORD } })
      } finally {
        await identityApi.dispose()
      }

      const users = await operator.findUsers(invite.email)
      expect(users.map((u) => u.email)).toEqual([invite.email])
      expect(users[0].is_email_verified, 'an accepted invitation proves the mailbox').toBe(true)
      expect((await operator.userRoles(users[0].user_id)).map((r) => r.name).sort()).toEqual(['registered', role.name].sort())
      expect(await flowRoleNames(operator, flow.id)).toEqual([role.name])
      const [saved] = await invitesFor(operator, invite.email)
      expect(saved.status).toBe('accepted')
      expect(saved.used_at).not.toBeNull()

      // The console shows it accepted, with only View Details left.
      await signInToConsole(page, admin)
      const row = await openListingFor(page, invite.email)
      await expect(row).toContainText('Accepted')
      await expect(row).toContainText(flow.name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
      await page.keyboard.press('Escape')
      await openDetails(page, invite)
      await expect(page.getByRole('button', { name: 'Resend', exact: true })).toHaveCount(0)

      // A spent link cannot be used again.
      const again = await browser.newContext({ ignoreHTTPSErrors: true })
      try {
        const tab = await again.newPage()
        await tab.goto(link)
        await expect(tab.getByRole('heading', { name: "This invitation can't be used" })).toBeVisible()
      } finally {
        await again.close()
      }
    } finally {
      await dispose()
    }
  })

  test('C-INV-61 a revoked invitation\'s link stops working; a resent invitation\'s old link too', async ({ browser, operator }) => {
    const revoked = await seedInvite(operator)
    const revokedLink = linkIn(await nextMail(revoked.email), 'invite_token')
    await operator.api('DELETE', `/api/v1/invite/${revoked.invite_id}`)

    const resent = await seedInvite(operator)
    const oldLink = linkIn(await nextMail(resent.email, 0), 'invite_token')
    await operator.api('POST', `/api/v1/invite/${resent.invite_id}/resend`, {})
    const newLink = linkIn(await nextMail(resent.email, 1), 'invite_token')

    const ctx = await browser.newContext({ ignoreHTTPSErrors: true })
    try {
      const tab = await ctx.newPage()
      for (const dead of [revokedLink, oldLink]) {
        await tab.goto(dead)
        await expect(tab.getByRole('heading', { name: "This invitation can't be used" })).toBeVisible()
        await expectNoRawTranslationKeys(tab, 'invite accept page, unusable link')
      }
      await tab.goto(newLink)
      await expect(tab.getByText(resent.email)).toBeVisible()
      await expect(tab.getByRole('button', { name: 'Create account' })).toBeVisible()
    } finally {
      await ctx.close()
    }
  })

  test('C-INV-65 the details page of a flow invitation names the flow, as the listing does', async ({ page, admin, operator }) => {
    knownBug('IDP-041', 'GET /invite/{id} omits the registration flow the list returns, so the details page says "Default registration" for a flow invitation')
    const flow = await seedFlow(operator)
    const invite = await seedInvite(operator, { registrationFlowId: flow.id })
    const listed = (await invitesFor(operator, invite.email))[0]
    expect(listed.registration_flow_name).toBe(flow.name)
    const one = await operator.api<{ registration_flow_name?: string; registration_flow_id?: string }>('GET', `/api/v1/invite/${invite.invite_id}`)
    await signInToConsole(page, admin)
    await openDetails(page, invite)
    const main = page.getByRole('main').last()
    await expect(main, `GET /invite/{id} answered ${JSON.stringify(one)}`).toContainText(`Onboards via the "${flow.name}" registration flow`)
    await expect(main).toContainText(flow.name)
  })

  test('C-INV-62 the registration flow select lists only active flows and its client\'s redirect URIs; a callback of another client is refused', async ({ page, admin, operator }) => {
    const client = await seedClient(operator, ['https://app.example.com/one', 'https://app.example.com/two'])
    const active = await seedFlow(operator, { client })
    const inactive = await seedFlow(operator, { status: 'inactive' })
    const bare = await seedFlow(operator, { client: await seedClient(operator, []) })
    await signInToConsole(page, admin)
    await page.goto('/invites/create')
    const flow = page.getByRole('combobox', { name: 'Registration flow' })
    await flow.click()
    await expect(page.getByRole('option', { name: active.name, exact: true })).toBeVisible()
    await expect(page.getByRole('option', { name: inactive.name, exact: true })).toHaveCount(0)
    await page.getByRole('option', { name: active.name, exact: true }).click()
    const callback = page.getByRole('combobox', { name: 'Post-registration callback URL' })
    await callback.click()
    await expect(page.getByRole('option')).toHaveText(['https://app.example.com/one', 'https://app.example.com/two'])
    await page.getByRole('option', { name: 'https://app.example.com/two' }).click()
    await flow.click()
    await page.getByRole('option', { name: bare.name, exact: true }).click()
    await expect(callback).toBeDisabled()
    await expect(page.getByText('No redirect URIs registered on this client').first()).toBeVisible()
    // The server holds the same rules: a callback that is not the flow client's, and an inactive flow.
    const email = `qa-cb-${Date.now()}@e2e.test`
    expect((await operator.raw('POST', '/api/v1/invite', { email, registration_flow_id: active.id, callback_url: 'https://evil.example.com/cb' })).status()).toBe(400)
    expect((await operator.raw('POST', '/api/v1/invite', { email, registration_flow_id: inactive.id })).status()).toBe(400)
    expect(await invitesFor(operator, email)).toHaveLength(0)
  })

  test('C-INV-63 a flow invitation is sent from the form: the flow and the chosen callback are saved with it', async ({ page, admin, operator }) => {
    const client = await seedClient(operator, ['https://app.example.com/one', 'https://app.example.com/two'])
    const flow = await seedFlow(operator, { client })
    await signInToConsole(page, admin)
    await page.goto('/invites/create')
    const email = `qa-flowinv-${Date.now()}@e2e.test`
    await page.getByRole('textbox', { name: 'Email address' }).fill(email)
    await page.getByRole('combobox', { name: 'Registration flow' }).click()
    await page.getByRole('option', { name: flow.name, exact: true }).click()
    await page.getByRole('combobox', { name: 'Post-registration callback URL' }).click()
    await page.getByRole('option', { name: 'https://app.example.com/two' }).click()
    await page.getByRole('button', { name: 'Send Invite' }).click()
    await expect(toast(page, `Invitation sent to ${email}`)).toBeVisible()
    const [saved] = await invitesFor(operator, email)
    expect(saved.registration_flow_name).toBe(flow.name)
    const link = new URL(linkIn(await nextMail(email), 'invite_token'))
    expect(link.searchParams.get('callback_url')).toBe('https://app.example.com/two')
  })
})
