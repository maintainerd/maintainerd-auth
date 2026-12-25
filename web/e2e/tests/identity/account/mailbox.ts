import { expect } from '@playwright/test'
import { allMails, useMailSink } from '../../../lib/qa/mail'
import type { Operator } from '../../../lib/qa/operator'

// Reads the stack's shared mail sink (scripts/smtp-sink.mjs). The tenant's email
// config is one row for every parallel spec, so this lane must not point it at a
// sink of its own: other lanes' mail would land there.

export interface Mail {
  to: string
  subject: string
  body: string
}

export class Mailbox {
  /** Every message the shared sink holds, one entry per recipient, oldest first. */
  get mails(): Mail[] {
    return allMails().flatMap((m) => m.to.map((to) => ({ to, subject: m.subject, body: m.body })))
  }

  async start(): Promise<void> {}
  async stop(): Promise<void> {}

  /** Points the system tenant's email delivery at the shared sink (idempotent). */
  async configure(operator: Operator): Promise<void> {
    await useMailSink(operator)
  }

  /** How many mails have arrived so far: pass it to `waitFor` to ignore everything before. */
  mark(): number {
    return this.mails.length
  }

  /** The newest mail sent to `to` after `since` (a `mark()`), once it has arrived. */
  async waitFor(to: string, since = 0): Promise<Mail> {
    let found: Mail | undefined
    await expect
      .poll(() => (found = this.mails.slice(since).reverse().find((m) => m.to.toLowerCase() === to.toLowerCase())) !== undefined, {
        message: `no mail for ${to}`,
      })
      .toBe(true)
    return found!
  }

  /** How many mails after `since` went to `to`. */
  countFor(to: string, since = 0): number {
    return this.mails.slice(since).filter((m) => m.to.toLowerCase() === to.toLowerCase()).length
  }
}

/** The first run of exactly `digits` digits in the mail body. */
export function codeIn(mail: Mail, digits = 6): string {
  // MIME boundaries and part headers are random hex: look at the text of the parts only.
  const text = mail.body
    .split(/\r?\n/)
    .filter((line) => !line.startsWith('--') && !/^Content-/i.test(line))
    .join('\n')
    .replace(/<[^>]+>/g, ' ')
  const match = new RegExp(`(?<!\\d)\\d{${digits}}(?!\\d)`).exec(text)
  if (!match) throw new Error(`no ${digits}-digit code in: ${mail.body.slice(0, 300)}`)
  return match[0]
}
