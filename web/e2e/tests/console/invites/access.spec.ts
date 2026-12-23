import { expect, knownBug, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { roleAuthor, seedFlow } from '../../../lib/qa/authSeed'
import { foreignResources } from '../../../lib/qa/tenantAdmin'
import { inviteEmail, invitesFor, openListingFor, seedInvite } from './invites'

// Console › Invites: permission denied for a lesser role and cross-tenant
// isolation (docs/qa/README.md, console/invites C-INV-80…).

test.describe.configure({ timeout: 120_000 })

test.describe('permission denied for a lesser role', () => {
  test('C-INV-80 an admin without user:invite is refused /invites, /invites/create and an invitation\'s page; the server answers 403 to every request', async ({
    page,
    operator,
    readyUser,
  }) => {
    const reader = await operator.role(['user:read'], 'qa-no-invite')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const invite = await seedInvite(operator)
    await signInToConsole(page, lesser)
    for (const path of ['/invites', '/invites/create', `/invites/${invite.invite_id}`]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { name: "You don't have access" }), path).toBeVisible()
    }
    const email = inviteEmail('qa-forbid')
    const attempts = [
      await pageFetch(page, 'GET', '/api/v1/invite'),
      await pageFetch(page, 'GET', `/api/v1/invite/${invite.invite_id}`),
      await pageFetch(page, 'POST', '/api/v1/invite', { email }),
      await pageFetch(page, 'POST', `/api/v1/invite/${invite.invite_id}/resend`, {}),
      await pageFetch(page, 'DELETE', `/api/v1/invite/${invite.invite_id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403, 403, 403])
    expect(await invitesFor(operator, email)).toHaveLength(0)
    expect((await invitesFor(operator, invite.email))[0].status).toBe('pending')
    await expectNoRawTranslationKeys(page, 'no access')
  })

  test('C-INV-81 the Invitations tab is not offered to an admin without user:invite', async ({ page, operator, readyUser }) => {
    knownBug('UIX-298', 'User Management offers the Invitations tab to an admin who lacks user:invite (same class as UIX-233)')
    const reader = await operator.role(['user:read', 'role:read'], 'qa-tabs')
    const lesser = await readyUser({ roleIds: [reader.id] })
    await signInToConsole(page, lesser)
    await page.goto('/user-management')
    await expect(page.getByRole('tab', { name: 'Users' })).toBeVisible()
    await expect(page.getByRole('tab', { name: 'Invitations' })).toHaveCount(0)
  })

  test('C-INV-82 an inviter cannot hand out roles they do not hold: a flow with a role the inviter lacks is refused', async ({ page, operator, readyUser }) => {
    const inviterRole = await operator.role(['user:invite'], 'qa-inviter')
    const inviter = await readyUser({ roleIds: [inviterRole.id] })
    const { author, role, dispose } = await roleAuthor(operator, 'qa-granted')
    try {
      const flow = await seedFlow(operator, { roleIds: [role.id], by: author })
      await signInToConsole(page, inviter)
      const email = inviteEmail('qa-escalate')
      const res = await pageFetch(page, 'POST', '/api/v1/invite', { email, registration_flow_id: flow.id })
      expect(res.status, JSON.stringify(res.body)).toBeGreaterThanOrEqual(400)
      expect(await invitesFor(operator, email)).toHaveLength(0)
    } finally {
      await dispose()
    }
  })
})

test.describe('cross-tenant isolation', () => {
  test('C-INV-90 another tenant\'s invitation is not found in this console: details, list, search; every request answers 404 and nothing changes', async ({
    page,
    admin,
    operator,
    otherTenant,
  }) => {
    const foreign = await foreignResources(operator, otherTenant.tenant)
    try {
      const ownMail = await seedInvite(operator)
      await signInToConsole(page, admin)
      await page.goto(`/invites/${foreign.inviteId}`)
      await expect(page.getByText('Invitation not found')).toBeVisible()
      const theirs = await foreign.admin.get<{ invited_email: string; status: string }[]>('/api/v1/invite')
      expect(theirs).toHaveLength(1)
      await openListingFor(page, ownMail.email)
      await page.goto(`/invites?search=${encodeURIComponent(theirs[0].invited_email)}`)
      await expect(page.getByRole('row').filter({ hasText: theirs[0].invited_email })).toHaveCount(0)
      const attempts = [
        await pageFetch(page, 'GET', `/api/v1/invite/${foreign.inviteId}`),
        await pageFetch(page, 'POST', `/api/v1/invite/${foreign.inviteId}/resend`, {}),
        await pageFetch(page, 'DELETE', `/api/v1/invite/${foreign.inviteId}`),
      ]
      expect(attempts.map((a) => a.status)).toEqual([404, 404, 404])
      const after = await foreign.admin.get<{ status: string }[]>('/api/v1/invite')
      expect(after[0].status, 'the other tenant\'s invitation is untouched').toBe(theirs[0].status)
      expect((await operator.api<{ invite_id: string }[]>('GET', '/api/v1/invite')).map((i) => i.invite_id)).not.toContain(foreign.inviteId)
    } finally {
      await foreign.admin.dispose()
    }
  })

  test('C-INV-91 an invitation cannot name another tenant\'s registration flow', async ({ operator, otherTenant }) => {
    const foreign = await foreignResources(operator, otherTenant.tenant)
    try {
      const email = inviteEmail('qa-xflow')
      const res = await operator.raw('POST', '/api/v1/invite', { email, registration_flow_id: foreign.registrationFlowId })
      expect([400, 404], `answered ${res.status()}`).toContain(res.status())
      expect(await invitesFor(operator, email)).toHaveLength(0)
    } finally {
      await foreign.admin.dispose()
    }
  })
})
