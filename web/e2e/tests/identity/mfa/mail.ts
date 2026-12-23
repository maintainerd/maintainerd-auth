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

export class MailSink {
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

  /** Waits for a mail to `to` after `since` mails and returns its 6-digit code. */
  async codeFor(to: string, since: number): Promise<string> {
    let code = ''
    await expect
      .poll(
        () => {
          const mail = this.mails.slice(since).find((m) => m.to.toLowerCase() === to.toLowerCase() && /\b\d{6}\b/.test(m.body))
          if (!mail) return false
          code = /(?<![#\w])(\d{6})(?!\w)/.exec(mail.body)?.[1] ?? ''
          return code !== ''
        },
        { message: `no code mailed to ${to}`, timeout: 15_000 },
      )
      .toBe(true)
    return code
  }
}

