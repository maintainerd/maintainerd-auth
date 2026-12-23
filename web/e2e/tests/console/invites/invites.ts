import { randomBytes } from 'node:crypto'
import { expect, type Page } from '@playwright/test'
import { nextMail, useMailSink } from '../../../lib/qa/inviteMail'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers and seeding of the console Invites lane (docs/qa/README.md).

export { HEADER_KBD, SERVER_ERROR, SERVER_ERROR_TEXT } from '../../../lib/qa/authSeed'

export interface InviteApi {
  invite_id: string
  invited_email: string
  status: 'pending' | 'accepted' | 'expired' | 'revoked'
  registration_flow_id?: string
  registration_flow_name?: string
  expires_at: string
  used_at: string | null
  created_at: string
}

/** An address no other test uses (`<prefix>-<8 hex>@e2e.test`). */
export function inviteEmail(prefix = 'qa-inv'): string {
  return `${prefix}-${randomBytes(4).toString('hex')}@e2e.test`
}

export async function listInvites(operator: Operator): Promise<InviteApi[]> {
  return operator.api<InviteApi[]>('GET', '/api/v1/invite')
}

/** The invites sent to `email`, newest first. */
export async function invitesFor(operator: Operator, email: string): Promise<InviteApi[]> {
  return (await listInvites(operator))
    .filter((i) => i.invited_email.toLowerCase() === email.toLowerCase())
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
}

/** Points the tenant's mail at the sink, then sends an invitation the way the console's API does. */
export async function seedInvite(
  operator: Operator,
  opts: { email?: string; registrationFlowId?: string; callbackUrl?: string; by?: Operator } = {},
): Promise<InviteApi & { email: string }> {
  await useMailSink(operator)
  const email = opts.email ?? inviteEmail()
  await (opts.by ?? operator).api('POST', '/api/v1/invite', {
    email,
    ...(opts.registrationFlowId && { registration_flow_id: opts.registrationFlowId }),
    ...(opts.callbackUrl && { callback_url: opts.callbackUrl }),
  })
  await nextMail(email)
  const [invite] = await invitesFor(operator, email)
  return { ...invite, email }
}

/** The invite form at /invites/create. */
export class InviteForm {
  constructor(private readonly page: Page) {}

  get email() { return this.page.getByRole('textbox', { name: 'Email address' }) }
  get flow() { return this.page.getByRole('combobox', { name: 'Registration flow' }) }
  get callback() { return this.page.getByRole('combobox', { name: 'Post-registration callback URL' }) }
  get send() { return this.page.getByRole('button', { name: 'Send Invite' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }
  get emailError() {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: 'Email address' }) }).getByRole('alert')
  }

  async open(): Promise<void> {
    await this.page.goto('/invites/create')
    await expect(this.send).toBeEnabled()
  }

  async chooseFlow(name: string): Promise<void> {
    await this.flow.click()
    await this.page.getByRole('option', { name, exact: true }).click()
    await expect(this.flow).toHaveText(name)
  }
}

/** The Invitations tab narrowed to one address by search (the listing filters in the browser). */
export async function openListingFor(page: Page, email: string) {
  await page.goto(`/invites?search=${encodeURIComponent(email)}`)
  const row = page.getByRole('row').filter({ hasText: email })
  await expect(row).toHaveCount(1)
  return row
}

export async function openDetails(page: Page, invite: { invite_id: string; email?: string; invited_email?: string }): Promise<void> {
  await page.goto(`/invites/${invite.invite_id}`)
  await expect(page.getByRole('heading', { name: invite.email ?? invite.invited_email })).toBeVisible()
}
