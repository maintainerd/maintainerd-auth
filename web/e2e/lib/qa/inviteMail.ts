import { expect } from '@playwright/test'
import { mailsFor, type Mail } from './mail'

// Invitation mail for the Invites lane, on the stack's test transport (lib/qa/mail.ts).

export { linkIn, mailsFor, useMailSink, type Mail } from './mail'

/** Waits for the `nth` (0-based) message the sink holds for `address` (a resend sends a second one). */
export async function nextMail(address: string, nth = 0): Promise<Mail> {
  await expect
    .poll(() => mailsFor(address).length, { message: `mail #${nth} for ${address} in the test mailbox`, timeout: 15_000 })
    .toBeGreaterThan(nth)
  return mailsFor(address)[nth]
}
